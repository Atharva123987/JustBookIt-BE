package repository

import (
	"testing"

	"ticketBookingSystem/models"
)

func TestSeatNumberToIndexSkipsAisle(t *testing.T) {
	rows := []models.SeatRow{
		{Row: "A", Seats: []models.Seat{{Type: "Regular"}, {Type: "Regular"}, {Type: "AISLE"}, {Type: "Regular"}, {Type: "Regular"}}},
	}
	cases := map[string]int{"A1": 0, "A2": 1, "A3": 3, "A4": 4}
	for num, wantCol := range cases {
		r, c, err := seatNumberToIndex(rows, num)
		if err != nil || r != 0 || c != wantCol {
			t.Errorf("%s -> (%d,%d,%v), want col %d", num, r, c, err, wantCol)
		}
	}
	if _, _, err := seatNumberToIndex(rows, "A5"); err == nil {
		t.Error("expected error for A5")
	}
	// agrees with findSeats
	found := findSeats(rows, []string{"A3"})
	if len(found) != 1 || found[0] != &rows[0].Seats[3] {
		t.Error("findSeats disagrees with seatNumberToIndex")
	}
}
