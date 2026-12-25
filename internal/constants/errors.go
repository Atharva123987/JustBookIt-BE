package constants

import "errors"

var (
	ErrSeatNotFound    = errors.New("seat not found")
	ErrSeatReserved    = errors.New("seat already reserved")
	ErrInvalidSeatNum  = errors.New("invalid seat number")
	ErrSeatsTaken      = errors.New("some seats are already booked")
	ErrBookingNotFound = errors.New("booking not found")
)

var DomainErrorsMapped = map[error]string{
	ErrSeatNotFound:    "Seat not found",
	ErrSeatReserved:    "Seat already reserved",
	ErrInvalidSeatNum:  "Invalid seat number",
	ErrSeatsTaken:      "Some seats are already booked",
	ErrBookingNotFound: "Booking not found",
}
