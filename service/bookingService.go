package service

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"math/big"
	"ticketBookingSystem/internal/constants"
	"ticketBookingSystem/models"
	"ticketBookingSystem/repository"

	"go.mongodb.org/mongo-driver/bson"
)

type BookingService interface {
	ReserveMovieSeat(ctx context.Context, showId string, noOfSeats int, seatNumbers []string, userId string) (*models.InitiatePaymentResponse, error)
	GetBookings(ctx context.Context, userId string) ([]*models.Booking, error)
	ConfirmBooking(ctx context.Context, userId string, bookingId string) error
	GetBookingByBookingId(ctx context.Context, bookingId string) (*models.Booking, error)
	CancelBooking(ctx context.Context, bookingId string) (*models.Booking, error)
	ExpireBooking(ctx context.Context, bookingId string) error
}

type bookingService struct {
	bookingRepository repository.BookingRepository
	paymentService    PaymentService
	movieRepository   repository.MovieRepository
}

func NewBookingService(bookingRepository repository.BookingRepository, paymentService PaymentService, movieRepository repository.MovieRepository) BookingService {
	return &bookingService{bookingRepository, paymentService, movieRepository}
}

const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func generateBookingId() string {
	result := make([]byte, 12)
	for i := range result {
		num, _ := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		result[i] = letters[num.Int64()]
	}
	return string(result)
}

const convenienceFeePercent = 5

// ticketPricing returns the ticket total and the convenience fee, in rupees, for seats
// at the show's listed price (the price the app shows on the showtime and seat map).
func ticketPricing(show *models.Show, noOfSeats int) (tickets float64, fee float64) {
	show.ApplyDefaultPrice()
	total := show.PriceLabel * int64(noOfSeats)
	// Rupees times a whole percentage is an exact number of paise.
	return float64(total), float64(total*convenienceFeePercent) / 100
}

func (bs *bookingService) createBookingRecord(ctx context.Context, showId string, seatNumbers []string, bookingId string, userId string) (*models.Booking, error) {

	show, err := bs.movieRepository.GetShowById(ctx, showId)
	if err != nil {
		return nil, err
	}

	movieId := show.MovieID

	movie, err := bs.movieRepository.GetMovieById(ctx, movieId)
	if err != nil {
		return nil, err
	}

	booking := &models.Booking{
		ShowId:          showId,
		SeatNumbers:     seatNumbers,
		BookingId:       bookingId,
		UserId:          userId,
		MovieName:       movie.Title,
		ShowTimingEpoch: show.ShowTimingEpoch,
		MoviePoster:     movie.PosterURL,
		ScreenNumber:    show.ScreenNumber,
		Status:          constants.BookingStatusPending,
		PaymentInfo: models.PaymentInfo{
			PaymentStatus: constants.PaymentStatusPending,
			PaymentMethod: constants.Stripe,
		},
	}
	booking.PaymentInfo.PaymentAmount, booking.PaymentInfo.ConvenienceFees = ticketPricing(show, len(seatNumbers))
	// The theatre is only for display, so a missing one must not block the booking.
	if location, err := bs.movieRepository.GetLocationById(ctx, show.LocationID); err == nil {
		booking.TheatreName = location.Name
	} else {
		log.Printf("booking %s: theatre %q not found: %v", bookingId, show.LocationID, err)
	}
	id, err := bs.bookingRepository.CreateBooking(ctx, booking)
	if err != nil {
		return nil, err
	}
	booking.ID = id
	return booking, nil
}

func (bs *bookingService) ReserveMovieSeat(ctx context.Context, showId string, noOfSeats int, seatNumbers []string, userId string) (*models.InitiatePaymentResponse, error) {
	bookingId := generateBookingId()

	seats, seatNumbers, err := bs.bookingRepository.GetSeats(ctx, showId, noOfSeats, seatNumbers)
	if err != nil {
		return nil, err
	}
	if len(seats) == 0 {
		return nil, constants.ErrSeatNotFound
	}

	for _, seat := range seats {
		if seat.Status != constants.SeatStatusAvailable {
			return nil, constants.ErrSeatReserved
		}
	}

	err = bs.bookingRepository.HoldSeats(ctx, showId, seatNumbers, constants.SeatStatusReserved, bookingId)
	if err != nil {
		return nil, err
	}
	// create booking record
	booking, err := bs.createBookingRecord(ctx, showId, seatNumbers, bookingId, userId)
	if err != nil {
		bs.releaseSeats(ctx, showId, bookingId)
		return nil, err
	}
	paymentToBeDeducted := booking.PaymentInfo.PaymentAmount + booking.PaymentInfo.ConvenienceFees
	res, err := bs.paymentService.InitiatePayment(paymentToBeDeducted, userId, bookingId)
	if err != nil {
		bs.abandonBooking(ctx, bookingId)
		return nil, err
	}
	// Without the session id the payment link could not be closed on cancel.
	err = bs.bookingRepository.UpdateBooking(ctx,
		bson.M{"payment_info.checkout_session_id": res.SessionId}, bson.M{"booking_id": bookingId})
	if err != nil {
		if _, closeErr := bs.paymentService.ClosePayment(res.SessionId); closeErr != nil {
			log.Printf("booking %s: could not close its checkout session: %v", bookingId, closeErr)
		}
		bs.abandonBooking(ctx, bookingId)
		return nil, err
	}
	res.Booking = booking
	res.SeatNumbers = seatNumbers
	return res, nil
}

func (bs *bookingService) releaseSeats(ctx context.Context, showId, bookingId string) {
	if err := bs.bookingRepository.ReleaseSeats(ctx, showId, bookingId); err != nil {
		log.Printf("booking %s: could not release its seats: %v", bookingId, err)
	}
}

// abandonBooking cancels a booking whose checkout never started.
func (bs *bookingService) abandonBooking(ctx context.Context, bookingId string) {
	if err := bs.ExpireBooking(ctx, bookingId); err != nil {
		log.Printf("booking %s: could not cancel after a failed checkout: %v", bookingId, err)
	}
}

func (bs *bookingService) GetBookings(ctx context.Context, userId string) ([]*models.Booking, error) {
	bookings, err := bs.bookingRepository.GetBookingByUserId(ctx, userId)
	if err != nil {
		return nil, err
	}
	return bookings, nil
}
func (bs *bookingService) GetBookingByBookingId(ctx context.Context, bookingId string) (*models.Booking, error) {
	booking, err := bs.bookingRepository.GetBookingByBookingId(ctx, bookingId)
	if err != nil {
		return nil, err
	}
	return booking, nil
}

// ConfirmBooking marks a paid booking confirmed and its seats booked. It is safe to call
// more than once for the same payment.
func (bs *bookingService) ConfirmBooking(ctx context.Context, userId string, bookingId string) error {
	booking, err := bs.requireBooking(ctx, bookingId)
	if err != nil {
		return err
	}
	// Seats first: a cancel that runs at the same time only frees "reserved" seats, so once
	// they are booked this paid booking can't lose them.
	err = bs.bookingRepository.HoldSeats(ctx, booking.ShowId, booking.SeatNumbers, constants.SeatStatusBooked, bookingId)
	if errors.Is(err, constants.ErrSeatsTaken) {
		// Only possible if the booking was released before the payment arrived and
		// someone else took the seats. It needs a manual refund.
		log.Printf("ERROR booking %s was paid after its seats were released and taken; refund needed", bookingId)
		return nil
	}
	if err != nil {
		return err
	}
	return bs.bookingRepository.UpdateBooking(ctx, bson.M{
		"status":                      constants.BookingStatusConfirmed,
		"payment_info.payment_status": "success",
	}, bson.M{"booking_id": bookingId})
}

// CancelBooking cancels an unpaid booking at the customer's request and frees its seats.
// The checkout session is closed first, so the booking can't be paid afterwards. It
// returns the booking as it ends up: a paid booking stays confirmed.
func (bs *bookingService) CancelBooking(ctx context.Context, bookingId string) (*models.Booking, error) {
	booking, err := bs.requireBooking(ctx, bookingId)
	if err != nil {
		return nil, err
	}
	if booking.Status == constants.BookingStatusPending {
		if booking.PaymentInfo.CheckoutSessionId == "" {
			// Booked before session ids were stored: its link may still be paid, so leave
			// it to Stripe's expiry event.
			return nil, errors.New("booking has no checkout session to close")
		}
		paid, err := bs.paymentService.ClosePayment(booking.PaymentInfo.CheckoutSessionId)
		if err != nil {
			return nil, err
		}
		if paid {
			err = bs.ConfirmBooking(ctx, booking.UserId, bookingId)
		} else {
			err = bs.ExpireBooking(ctx, bookingId)
		}
		if err != nil {
			return nil, err
		}
	}
	return bs.requireBooking(ctx, bookingId)
}

// ExpireBooking cancels a pending booking whose checkout can no longer be paid and frees
// its seats. Confirmed bookings are left alone.
func (bs *bookingService) ExpireBooking(ctx context.Context, bookingId string) error {
	err := bs.bookingRepository.UpdateBooking(ctx, bson.M{
		"status":                      constants.BookingStatusCancelled,
		"payment_info.payment_status": constants.PaymentStatusFailed,
	}, bson.M{"booking_id": bookingId, "status": constants.BookingStatusPending})
	if err != nil && !errors.Is(err, constants.ErrBookingNotFound) {
		return err
	}
	// Not pending any more, or unknown. A cancelled booking still releases below, in case
	// an earlier attempt stopped halfway.
	booking, err := bs.requireBooking(ctx, bookingId)
	if err != nil {
		return err
	}
	if booking.Status != constants.BookingStatusCancelled {
		return nil
	}
	return bs.bookingRepository.ReleaseSeats(ctx, booking.ShowId, bookingId)
}

func (bs *bookingService) requireBooking(ctx context.Context, bookingId string) (*models.Booking, error) {
	booking, err := bs.bookingRepository.GetBookingByBookingId(ctx, bookingId)
	if err != nil {
		return nil, err
	}
	if booking == nil {
		return nil, constants.ErrBookingNotFound
	}
	return booking, nil
}
