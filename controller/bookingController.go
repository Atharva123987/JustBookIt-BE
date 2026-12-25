package controller

import (
	"errors"
	"net/http"
	apiresponse "ticketBookingSystem/internal/apiResponse"
	"ticketBookingSystem/internal/constants"
	"ticketBookingSystem/service"

	"github.com/gin-gonic/gin"
)

type BookingController interface {
	GetBookings(ctx *gin.Context)
	GetBookingByBookingId(ctx *gin.Context)
	ReserveMovieSeat(ctx *gin.Context)
	CancelBooking(ctx *gin.Context)
}

type bookingController struct {
	bookingService service.BookingService
}

func (mc *bookingController) GetBookings(ctx *gin.Context) {
	userID := ctx.GetString("user_id")
	if userID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("user id is required"), http.StatusBadRequest)
		return
	}
	bookings, err := mc.bookingService.GetBookings(ctx, userID)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, bookings, http.StatusOK)
}
func (mc *bookingController) GetBookingByBookingId(ctx *gin.Context) {
	bookingId := ctx.Param("bookingId")
	if bookingId == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("bookingId is required"), http.StatusBadRequest)
		return
	}
	booking, err := mc.bookingService.GetBookingByBookingId(ctx, bookingId)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	if booking == nil {
		apiresponse.NewErrorResponse(ctx, errors.New("no booking found"), http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, booking, http.StatusOK)
}

type BookSeatRequest struct {
	ShowID      string   `json:"showId" binding:"required"`
	SeatNumbers []string `json:"seatNumbers"`
	NoOfSeats   int      `json:"noOfSeats"`
}

func (mc *bookingController) ReserveMovieSeat(ctx *gin.Context) {
	var req BookSeatRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	userID := ctx.GetString("user_id")
	if userID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("user id is required"), http.StatusBadRequest)
		return
	}
	res, err := mc.bookingService.ReserveMovieSeat(ctx, req.ShowID, req.NoOfSeats, req.SeatNumbers, userID)
	if err != nil {
		apiresponse.NewErrorResponse(ctx, err, http.StatusBadRequest)
		return
	}
	apiresponse.NewSuccessResponse(ctx, res, http.StatusOK)
}

// CancelBooking releases an unpaid booking and returns it with its resulting status.
func (mc *bookingController) CancelBooking(ctx *gin.Context) {
	booking, err := mc.bookingService.CancelBooking(ctx, ctx.Param("bookingId"))
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, constants.ErrBookingNotFound) {
			status = http.StatusNotFound
		}
		apiresponse.NewErrorResponse(ctx, err, status)
		return
	}
	apiresponse.NewSuccessResponse(ctx, booking, http.StatusOK)
}

func NewBookingController(bookingService service.BookingService) BookingController {
	return &bookingController{bookingService}
}
