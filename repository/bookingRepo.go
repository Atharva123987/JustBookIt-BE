package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"ticketBookingSystem/internal/config"
	"ticketBookingSystem/internal/constants"
	"ticketBookingSystem/models"
	"ticketBookingSystem/tools"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type BookingRepository interface {
	GetSeats(ctx context.Context, showId string, noOfSeats int, seatNumbers []string) ([]*models.Seat, []string, error)
	HoldSeats(ctx context.Context, showId string, seatNumbers []string, newStatus string, bookingId string) error
	ReleaseSeats(ctx context.Context, showId string, bookingId string) error
	CreateBooking(
		ctx context.Context,
		booking *models.Booking,
	) (primitive.ObjectID, error)
	GetBookingByUserId(ctx context.Context, userId string) ([]*models.Booking, error)
	GetBookingByBookingId(ctx context.Context, bookingId string) (*models.Booking, error)
	UpdateBooking(ctx context.Context, update bson.M, filter bson.M) error
}

type bookingRepository struct {
	db        *mongo.Database
	movieRepo MovieRepository
}

func NewBookingRepository(client *mongo.Client, movieRepo MovieRepository) BookingRepository {
	return &bookingRepository{db: client.Database(config.DBName()), movieRepo: movieRepo}
}

func findSeats(rows []models.SeatRow, seatNumbers []string) []*models.Seat {
	var result []*models.Seat

	// Lookup map
	lookup := make(map[string]bool, len(seatNumbers))
	for _, num := range seatNumbers {
		lookup[num] = true
	}

	for i := range rows {
		row := &rows[i]
		seatIndex := 1 // numbering inside row (skip AISLE)

		for j := range row.Seats {
			seat := &row.Seats[j]

			// Skip AISLE completely
			if seat.Type == "AISLE" {
				continue
			}

			seatNum := seat.SeatNumber

			// 🔥 Generate if missing
			if seatNum == "" {
				seatNum = row.Row + strconv.Itoa(seatIndex)
			}

			if lookup[seatNum] {
				result = append(result, seat)
			}

			seatIndex++
		}
	}

	return result
}

func (mr *bookingRepository) GetSeats(ctx context.Context, showId string, noOfSeats int, seatNumbers []string) ([]*models.Seat, []string, error) {
	show, err := mr.movieRepo.GetShowById(ctx, showId)
	if err != nil {
		return nil, seatNumbers, err
	}
	if noOfSeats != 0 && len(seatNumbers) == 0 {
		// Select seats according to algorithm
		seatNumbers, err = tools.FindBestSeats(show, noOfSeats)
		if err != nil {
			return nil, seatNumbers, err
		}
		if len(seatNumbers) != noOfSeats {
			return nil, seatNumbers, constants.ErrInvalidSeatNum
		}
	}
	seats := findSeats(show.SeatRows, seatNumbers)
	if seats == nil {
		return nil, seatNumbers, errors.New("seat not found")
	}

	return seats, seatNumbers, nil // return all shows that match the filter criteria
}

// seatNumberToIndex maps a seat number like "A5" to its (row, seat) array
// indexes in rows. Seat N is the Nth non-AISLE seat of the row, matching findSeats.
func seatNumberToIndex(rows []models.SeatRow, seatNumber string) (int, int, error) {
	if len(seatNumber) < 2 {
		return -1, -1, fmt.Errorf("invalid seat number")
	}

	// Row index
	rowIndex := int(seatNumber[0] - 'A')

	// Column index
	colNum, err := strconv.Atoi(seatNumber[1:])
	if err != nil {
		return -1, -1, err
	}
	if rowIndex < 0 || rowIndex >= len(rows) || colNum < 1 {
		return -1, -1, fmt.Errorf("invalid seat number")
	}

	count := 0
	for j, seat := range rows[rowIndex].Seats {
		if seat.Type == "AISLE" {
			continue
		}
		count++
		if count == colNum {
			return rowIndex, j, nil
		}
	}
	return -1, -1, fmt.Errorf("invalid seat number")
}

// HoldSeats moves every given seat to newStatus for bookingId in one atomic update.
// It changes nothing and returns ErrSeatsTaken unless each seat is available or
// already held by the same booking.
func (mr *bookingRepository) HoldSeats(
	ctx context.Context,
	showId string,
	seatNumbers []string,
	newStatus string,
	bookingId string,
) error {
	if len(seatNumbers) == 0 {
		return constants.ErrSeatNotFound
	}
	objID, err := primitive.ObjectIDFromHex(showId)
	if err != nil {
		return err
	}

	show, err := mr.movieRepo.GetShowById(ctx, showId)
	if err != nil {
		return err
	}

	filter, set, err := holdSeatsUpdate(show.SeatRows, seatNumbers, newStatus, bookingId)
	if err != nil {
		return err
	}
	filter["_id"] = objID

	res, err := mr.db.Collection("show").UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return constants.ErrSeatsTaken
	}
	return nil
}

// holdSeatsUpdate builds the filter and $set used by HoldSeats.
func holdSeatsUpdate(rows []models.SeatRow, seatNumbers []string, newStatus, bookingId string) (bson.M, bson.M, error) {
	conditions := bson.A{}
	set := bson.M{}
	for _, seatNum := range seatNumbers {
		rowIndex, colIndex, err := seatNumberToIndex(rows, seatNum)
		if err != nil {
			return nil, nil, err
		}
		seat := fmt.Sprintf("seat_rows.%d.seats.%d", rowIndex, colIndex)
		conditions = append(conditions, bson.M{"$or": bson.A{
			bson.M{seat + ".status": constants.SeatStatusAvailable},
			bson.M{seat + ".booking_id": bookingId},
		}})
		set[seat+".status"] = newStatus
		set[seat+".booking_id"] = bookingId
	}
	return bson.M{"$and": conditions}, set, nil
}

// ReleaseSeats frees the seats of a show that are reserved by bookingId. Seats held by
// other bookings, and seats already paid for ("booked"), are not touched.
func (mr *bookingRepository) ReleaseSeats(ctx context.Context, showId string, bookingId string) error {
	if bookingId == "" {
		return constants.ErrBookingNotFound
	}
	objID, err := primitive.ObjectIDFromHex(showId)
	if err != nil {
		return err
	}
	_, err = mr.db.Collection("show").UpdateOne(ctx,
		bson.M{"_id": objID},
		bson.M{
			"$set":   bson.M{"seat_rows.$[].seats.$[seat].status": constants.SeatStatusAvailable},
			"$unset": bson.M{"seat_rows.$[].seats.$[seat].booking_id": ""},
		},
		options.Update().SetArrayFilters(options.ArrayFilters{Filters: []interface{}{
			bson.M{"seat.booking_id": bookingId, "seat.status": constants.SeatStatusReserved},
		}}),
	)
	return err
}

func (mr *bookingRepository) CreateBooking(
	ctx context.Context,
	booking *models.Booking,
) (primitive.ObjectID, error) {

	res, err := mr.db.Collection("booking").InsertOne(ctx, booking)
	if err != nil {
		return primitive.NilObjectID, err
	}

	// ✅ Type assertion
	id, ok := res.InsertedID.(primitive.ObjectID)
	if !ok {
		return primitive.NilObjectID, fmt.Errorf("failed to convert inserted ID to ObjectID")
	}

	return id, nil
}

func (mr *bookingRepository) GetBookingByUserId(ctx context.Context, userId string) ([]*models.Booking, error) {
	filter := bson.M{"user_id": userId}
	bookings, err := mr.db.Collection("booking").Find(ctx, filter)
	if err != nil {
		return nil, err
	}

	var result []*models.Booking
	err = bookings.All(ctx, &result)
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return []*models.Booking{}, nil
	}
	return result, nil
}
func (mr *bookingRepository) GetBookingByBookingId(ctx context.Context, bookingId string) (*models.Booking, error) {
	filter := bson.M{"booking_id": bookingId}
	booking, err := mr.db.Collection("booking").Find(ctx, filter)
	if err != nil {
		return nil, err
	}

	var result []*models.Booking
	err = booking.All(ctx, &result)
	if err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result[0], nil
}
func (mr *bookingRepository) UpdateBooking(
	ctx context.Context,
	update bson.M,
	filter bson.M,
) error {
	updateM := bson.M{
		"$set": update,
	}
	res, err := mr.db.Collection("booking").UpdateOne(ctx, filter, updateM)
	if err != nil {
		return err
	}

	if res.MatchedCount == 0 {
		return constants.ErrBookingNotFound
	}

	return nil
}
