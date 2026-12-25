package service

import (
	"context"
	"errors"
	"ticketBookingSystem/repository"
)

// ---- Interface ----

type UserStateService interface {
	GetState(ctx context.Context, deviceID string) (*repository.UserState, error)
	UpdateState(ctx context.Context, deviceID string, newState repository.UserState, cleared []string) error
	ClearState(ctx context.Context, deviceID string) error
}

// ---- Implementation ----

type userStateService struct {
	repo repository.UserStateRepository
}

// Constructor
func NewUserStateService(repo repository.UserStateRepository) UserStateService {
	return &userStateService{
		repo: repo,
	}
}

// ---- Methods ----

// Get full state
func (s *userStateService) GetState(ctx context.Context, deviceID string) (*repository.UserState, error) {
	if deviceID == "" {
		return nil, errors.New("device id is empty")
	}
	state, err := s.repo.GetState(ctx, deviceID)
	if err != nil {
		if !errors.Is(err, repository.ErrStateNotFound) {
			return nil, err
		}
		// If not found, just create
		err := s.repo.UpdateState(ctx, deviceID, repository.UserState{})
		if err != nil {
			return nil, err
		}
	}
	return state, nil
}

// UpdateState merges newState into the saved state. A nil field in newState is left
// unchanged unless its JSON name is in cleared, which removes the saved value.
func (s *userStateService) UpdateState(ctx context.Context, deviceID string, newState repository.UserState, cleared []string) error {
	if deviceID == "" {
		return errors.New("device id is empty")
	}
	current, err := s.repo.GetState(ctx, deviceID)
	if errors.Is(err, repository.ErrStateNotFound) {
		return s.repo.UpdateState(ctx, deviceID, newState)
	}
	if err != nil {
		return err
	}

	return s.repo.UpdateState(ctx, deviceID, mergeState(*current, newState, cleared))
}

func mergeState(current, newState repository.UserState, cleared []string) repository.UserState {
	for _, field := range cleared {
		switch field {
		case "movie":
			current.Movie = nil
		case "noOfSeats":
			current.NoOfSeats = nil
		case "seatNumbers":
			current.SeatNumbers = nil
		case "movieId":
			current.MovieID = nil
		case "intent":
			current.Intent = nil
		case "showId":
			current.ShowID = nil
		case "booking_id":
			current.BookingID = nil
		}
	}

	if newState.Movie != nil {
		current.Movie = newState.Movie
	}
	if newState.NoOfSeats != nil {
		current.NoOfSeats = newState.NoOfSeats
	}
	if newState.SeatNumbers != nil {
		current.SeatNumbers = newState.SeatNumbers
	}
	if newState.MovieID != nil {
		current.MovieID = newState.MovieID
	}
	if newState.Intent != nil {
		current.Intent = newState.Intent
	}
	if newState.ShowID != nil {
		current.ShowID = newState.ShowID
	}
	if newState.BookingID != nil {
		current.BookingID = newState.BookingID
	}
	return current
}

// Clear intent
func (s *userStateService) ClearState(ctx context.Context, deviceID string) error {
	if deviceID == "" {
		return errors.New("device id is empty")
	}
	return s.repo.ClearState(ctx, deviceID)
}
