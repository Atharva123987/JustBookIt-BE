package service

import (
	"testing"

	"ticketBookingSystem/repository"
)

func TestMergeState(t *testing.T) {
	show, movie, count := "s1", "m1", 2
	saved := repository.UserState{ShowID: &show, MovieID: &movie, SeatNumbers: []string{"A1", "E3"}}

	got := mergeState(saved, repository.UserState{NoOfSeats: &count}, []string{"seatNumbers"})
	if got.SeatNumbers != nil {
		t.Errorf("seatNumbers = %v, want cleared", got.SeatNumbers)
	}
	if got.NoOfSeats == nil || *got.NoOfSeats != 2 {
		t.Errorf("noOfSeats = %v, want 2", got.NoOfSeats)
	}
	if got.ShowID == nil || got.MovieID == nil {
		t.Error("fields that were left out must be kept")
	}
}
