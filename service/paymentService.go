package service

import (
	"math"
	"ticketBookingSystem/models"
)

type PaymentService interface {
	InitiatePayment(amount float64, customerID string, bookingId string) (*models.InitiatePaymentResponse, error)
	// ClosePayment stops a checkout session from being paid. paid is true if the
	// customer had already paid, in which case the session can't be closed.
	ClosePayment(sessionId string) (paid bool, err error)
}

type paymentService struct{}

func NewPaymentService() PaymentService {
	return &paymentService{}
}

func (ps *paymentService) InitiatePayment(amount float64, customerID string, bookingId string) (*models.InitiatePaymentResponse, error) {
	gateway := GetPaymentGatewayService("stripe") // Replace with actual payment gateway implementation
	res, err := gateway.InitiatePayment(toPaise(amount), bookingId)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (ps *paymentService) ClosePayment(sessionId string) (bool, error) {
	return GetPaymentGatewayService("stripe").ClosePayment(sessionId)
}

// toPaise converts rupees to whole paise, the unit Stripe charges INR in.
func toPaise(amount float64) int64 {
	return int64(math.Round(amount * 100))
}
