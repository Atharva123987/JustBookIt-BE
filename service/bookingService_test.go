package service

import (
	"context"
	"errors"
	"testing"

	"ticketBookingSystem/internal/constants"
	"ticketBookingSystem/models"
	"ticketBookingSystem/repository"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// fakeBookings keeps one show's seats and its bookings in memory.
type fakeBookings struct {
	repository.BookingRepository
	bookings map[string]*models.Booking
	seats    map[string]*models.Seat
}

func (f *fakeBookings) GetSeats(_ context.Context, _ string, _ int, nums []string) ([]*models.Seat, []string, error) {
	var out []*models.Seat
	for _, n := range nums {
		out = append(out, f.seats[n])
	}
	return out, nums, nil
}

func (f *fakeBookings) HoldSeats(_ context.Context, _ string, nums []string, status, id string) error {
	for _, n := range nums {
		if s := f.seats[n]; s.Status != constants.SeatStatusAvailable && s.BookingID != id {
			return constants.ErrSeatsTaken
		}
	}
	for _, n := range nums {
		f.seats[n].Status, f.seats[n].BookingID = status, id
	}
	return nil
}

func (f *fakeBookings) ReleaseSeats(_ context.Context, _ string, id string) error {
	for _, s := range f.seats {
		if s.BookingID == id && s.Status == constants.SeatStatusReserved {
			s.Status, s.BookingID = constants.SeatStatusAvailable, ""
		}
	}
	return nil
}

func (f *fakeBookings) CreateBooking(_ context.Context, b *models.Booking) (primitive.ObjectID, error) {
	stored := *b
	f.bookings[b.BookingId] = &stored
	return primitive.NewObjectID(), nil
}

func (f *fakeBookings) GetBookingByBookingId(_ context.Context, id string) (*models.Booking, error) {
	return f.bookings[id], nil
}

func (f *fakeBookings) UpdateBooking(_ context.Context, update, filter bson.M) error {
	b := f.bookings[filter["booking_id"].(string)]
	if b == nil || (filter["status"] != nil && filter["status"] != b.Status) {
		return constants.ErrBookingNotFound
	}
	if v, ok := update["status"].(string); ok {
		b.Status = v
	}
	if v, ok := update["payment_info.checkout_session_id"].(string); ok {
		b.PaymentInfo.CheckoutSessionId = v
	}
	return nil
}

type fakeMovies struct {
	repository.MovieRepository
	show models.Show
}

func (f *fakeMovies) GetShowById(context.Context, string) (*models.Show, error) { return &f.show, nil }
func (f *fakeMovies) GetMovieById(context.Context, string) (*models.Movie, error) {
	return &models.Movie{Title: "Dune"}, nil
}
func (f *fakeMovies) GetLocationById(_ context.Context, id string) (*models.Location, error) {
	if id == "" {
		return nil, errors.New("no location")
	}
	return &models.Location{Name: "Test Cinema"}, nil
}

type fakePayments struct {
	charged            float64
	startErr, closeErr error
	paid               bool
}

func (f *fakePayments) InitiatePayment(amount float64, _, _ string) (*models.InitiatePaymentResponse, error) {
	f.charged = amount
	return &models.InitiatePaymentResponse{SessionId: "cs_1"}, f.startErr
}
func (f *fakePayments) ClosePayment(string) (bool, error) { return f.paid, f.closeErr }

func setup() (*fakeBookings, *fakePayments, BookingService) {
	repo := &fakeBookings{bookings: map[string]*models.Booking{}, seats: map[string]*models.Seat{
		"A1": {Status: "available"}, "A2": {Status: "available"}, "A3": {Status: "reserved", BookingID: "OTHER"},
	}}
	pay := &fakePayments{}
	return repo, pay, NewBookingService(repo, pay, &fakeMovies{show: models.Show{PriceLabel: 120, LocationID: "l1", ScreenNumber: 4}})
}

func book(t *testing.T, svc BookingService) *models.Booking {
	t.Helper()
	res, err := svc.ReserveMovieSeat(context.Background(), "s1", 0, []string{"A1", "A2"}, "u1")
	if err != nil {
		t.Fatal(err)
	}
	return res.Booking
}

func TestTicketPricing(t *testing.T) {
	cases := []struct {
		label        int64
		seats        int
		tickets, fee float64
		paise        int64
	}{
		{120, 3, 360, 18, 37800},
		{130, 1, 130, 6.5, 13650},
		{0, 2, 200, 10, 21000}, // no price_label: 100 per seat
	}
	for _, c := range cases {
		tickets, fee := ticketPricing(&models.Show{PriceLabel: c.label}, c.seats)
		if tickets != c.tickets || fee != c.fee || toPaise(tickets+fee) != c.paise {
			t.Errorf("label %d x%d: got %v + %v = %d paise", c.label, c.seats, tickets, fee, toPaise(tickets+fee))
		}
	}
}

func TestReserveUsesShowPriceAndTheatre(t *testing.T) {
	_, pay, svc := setup()
	b := book(t, svc)
	if pay.charged != 252 || b.PaymentInfo.PaymentAmount != 240 || b.PaymentInfo.ConvenienceFees != 12 {
		t.Errorf("charged %v, booking %+v", pay.charged, b.PaymentInfo)
	}
	if b.TheatreName != "Test Cinema" || b.ScreenNumber != 4 {
		t.Errorf("theatre %q screen %d", b.TheatreName, b.ScreenNumber)
	}
}

func TestReserveReleasesSeatsWhenCheckoutFails(t *testing.T) {
	repo, pay, svc := setup()
	pay.startErr = errors.New("stripe down")
	if _, err := svc.ReserveMovieSeat(context.Background(), "s1", 0, []string{"A1"}, "u1"); err == nil {
		t.Fatal("expected an error")
	}
	if repo.seats["A1"].Status != "available" {
		t.Errorf("A1 is %s", repo.seats["A1"].Status)
	}
}

func TestCancelBooking(t *testing.T) {
	ctx := context.Background()

	t.Run("unpaid", func(t *testing.T) {
		repo, _, svc := setup()
		id := book(t, svc).BookingId
		for i := 0; i < 2; i++ { // the second cancel is a no-op
			b, err := svc.CancelBooking(ctx, id)
			if err != nil || b.Status != "cancelled" {
				t.Fatalf("got %+v, %v", b, err)
			}
		}
		if repo.seats["A1"].Status != "available" || repo.seats["A3"].BookingID != "OTHER" {
			t.Errorf("seats A1 %+v, A3 %+v", repo.seats["A1"], repo.seats["A3"])
		}
	})
	t.Run("paid while cancelling", func(t *testing.T) {
		repo, pay, svc := setup()
		id := book(t, svc).BookingId
		pay.paid = true
		b, err := svc.CancelBooking(ctx, id)
		if err != nil || b.Status != "confirmed" || repo.seats["A1"].Status != "booked" {
			t.Fatalf("got %+v, %v, seat %+v", b, err, repo.seats["A1"])
		}
	})
	t.Run("Stripe unreachable keeps the seats", func(t *testing.T) {
		repo, pay, svc := setup()
		id := book(t, svc).BookingId
		pay.closeErr = errors.New("timeout")
		if _, err := svc.CancelBooking(ctx, id); err == nil {
			t.Fatal("expected an error")
		}
		if repo.bookings[id].Status != "pending" || repo.seats["A1"].Status != "reserved" {
			t.Error("a booking that may still be paid lost its seats")
		}
	})
	t.Run("unknown", func(t *testing.T) {
		_, _, svc := setup()
		if _, err := svc.CancelBooking(ctx, "nope"); !errors.Is(err, constants.ErrBookingNotFound) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestConfirmThenExpireKeepsSeats(t *testing.T) {
	ctx := context.Background()
	repo, _, svc := setup()
	id := book(t, svc).BookingId
	for i := 0; i < 2; i++ { // Stripe can send the same event twice
		if err := svc.ConfirmBooking(ctx, "", id); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.ExpireBooking(ctx, id); err != nil {
		t.Fatal(err)
	}
	if repo.bookings[id].Status != "confirmed" || repo.seats["A1"].Status != "booked" {
		t.Errorf("booking %s, seat %s", repo.bookings[id].Status, repo.seats["A1"].Status)
	}
}

func TestPaymentAfterReleaseNeverTakesAnothersSeats(t *testing.T) {
	ctx := context.Background()
	repo, _, svc := setup()
	id := book(t, svc).BookingId
	if err := svc.ExpireBooking(ctx, id); err != nil {
		t.Fatal(err)
	}
	*repo.seats["A1"] = models.Seat{Status: "reserved", BookingID: "OTHER"}
	if err := svc.ConfirmBooking(ctx, "", id); err != nil {
		t.Fatal(err)
	}
	if repo.bookings[id].Status != "cancelled" || repo.seats["A1"].BookingID != "OTHER" {
		t.Errorf("booking %s, seat %+v", repo.bookings[id].Status, repo.seats["A1"])
	}
}
