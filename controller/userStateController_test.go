package controller

import "testing"

func TestParseStateUpdateSeparatesNullFromMissing(t *testing.T) {
	state, cleared, err := parseStateUpdate([]byte(`{"seatNumbers":null,"noOfSeats":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cleared) != 1 || cleared[0] != "seatNumbers" {
		t.Fatalf("cleared = %v, want only seatNumbers", cleared)
	}
	if state.NoOfSeats == nil || *state.NoOfSeats != 2 {
		t.Fatalf("noOfSeats = %v", state.NoOfSeats)
	}
	if _, _, err := parseStateUpdate([]byte(`{`)); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
}
