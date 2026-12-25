package repository

import (
	"testing"

	"ticketBookingSystem/models"

	"go.mongodb.org/mongo-driver/bson"
)

func TestHoldSeatsUpdateCoversEverySeat(t *testing.T) {
	rows := []models.SeatRow{{Row: "A", Seats: []models.Seat{{Type: "Regular"}, {Type: "AISLE"}, {Type: "Regular"}}}}
	filter, set, err := holdSeatsUpdate(rows, []string{"A1", "A2"}, "reserved", "BK1")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(filter["$and"].(bson.A)); n != 2 {
		t.Errorf("%d seat conditions, want 2", n)
	}
	// A2 is the third array element because of the aisle.
	if set["seat_rows.0.seats.2.status"] != "reserved" || set["seat_rows.0.seats.2.booking_id"] != "BK1" {
		t.Errorf("set = %v", set)
	}
	if _, _, err := holdSeatsUpdate(rows, []string{"A9"}, "reserved", "BK1"); err == nil {
		t.Error("expected an error for a seat that does not exist")
	}
}
