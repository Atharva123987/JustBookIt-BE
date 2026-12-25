package repository

import (
	"context"
	"errors"
	"time"

	"ticketBookingSystem/internal/config"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// ---- Model ----

type UserState struct {
	// UserID      string    `bson:"user_id" json:"user_id"`
	DeviceID    string    `bson:"device_id" json:"device_id"`
	Movie       *string   `bson:"movie,omitempty" json:"movie"`
	NoOfSeats   *int      `bson:"no_of_seats,omitempty" json:"noOfSeats"`
	SeatNumbers []string  `bson:"seat_numbers,omitempty" json:"seatNumbers"`
	MovieID     *string   `bson:"movie_id,omitempty" json:"movieId"`
	Intent      *string   `bson:"intent,omitempty" json:"intent"`
	ShowID      *string   `bson:"show_id,omitempty" json:"showId"`
	BookingID   *string   `bson:"booking_id,omitempty" json:"booking_id"`
	UpdatedAt   time.Time `bson:"updated_at" json:"updated_at"`
}

// ---- Interface ----

// ErrStateNotFound means the device has no saved state yet.
var ErrStateNotFound = errors.New("state not found")

type UserStateRepository interface {
	GetState(ctx context.Context, deviceId string) (*UserState, error)
	UpdateState(ctx context.Context, deviceId string, state UserState) error
	ClearState(ctx context.Context, deviceId string) error
}

// ---- Implementation ----

type userStateRepository struct {
	db *mongo.Database
}

// Constructor (same pattern as MovieRepository)
func NewUserStateRepository(client *mongo.Client) UserStateRepository {
	return &userStateRepository{
		db: client.Database(config.DBName()),
	}
}

// ---- Methods ----

// Get state by device_id
func (r *userStateRepository) GetState(ctx context.Context, deviceId string) (*UserState, error) {
	var state UserState

	err := r.db.Collection("user_state").
		FindOne(ctx, bson.M{"device_id": deviceId}).
		Decode(&state)

	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrStateNotFound
		}
		return nil, err
	}

	return &state, nil
}

// Upsert state. The saved state becomes exactly the given one: fields left nil are
// removed from the document.
func (r *userStateRepository) UpdateState(ctx context.Context, deviceId string, state UserState) error {
	state.DeviceID = deviceId
	state.UpdatedAt = time.Now()

	update := bson.M{
		"$set": state,
	}
	if unset := emptyStateFields(state); len(unset) > 0 {
		update["$unset"] = unset
	}

	opts := options.Update().SetUpsert(true)

	_, err := r.db.Collection("user_state").UpdateOne(
		ctx,
		bson.M{"device_id": deviceId},
		update,
		opts,
	)

	return err
}

// emptyStateFields lists the document fields that "omitempty" leaves out of $set,
// so an upsert can remove their old values.
func emptyStateFields(state UserState) bson.M {
	unset := bson.M{}
	for field, empty := range map[string]bool{
		"movie":        state.Movie == nil,
		"no_of_seats":  state.NoOfSeats == nil,
		"seat_numbers": len(state.SeatNumbers) == 0,
		"movie_id":     state.MovieID == nil,
		"intent":       state.Intent == nil,
		"show_id":      state.ShowID == nil,
		"booking_id":   state.BookingID == nil,
	} {
		if empty {
			unset[field] = ""
		}
	}
	return unset
}

// Clear state (and keep booking_id & updated_at)
func (r *userStateRepository) ClearState(ctx context.Context, deviceId string) error {
	update := bson.M{
		"$unset": bson.M{
			"movie":        "",
			"no_of_seats":  "",
			"seat_numbers": "",
			"movie_id":     "",
			"intent":       "",
			"show_id":      "",
			// DO NOT unset:
			// "booking_id"
			// "updated_at"
		},
		"$set": bson.M{
			"updated_at": time.Now(),
		},
	}

	result, err := r.db.Collection("user_state").UpdateOne(
		ctx,
		bson.M{"device_id": deviceId},
		update,
	)

	if err != nil {
		return err
	}

	if result.MatchedCount == 0 {
		return ErrStateNotFound
	}

	return nil
}
