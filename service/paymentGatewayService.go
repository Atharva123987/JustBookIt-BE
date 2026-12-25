package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"ticketBookingSystem/internal/config"
	"ticketBookingSystem/internal/constants"
	"ticketBookingSystem/models"
	"time"

	"github.com/stripe/stripe-go/v79"
	"github.com/stripe/stripe-go/v79/checkout/session"
)

type PaymentGatewayService interface {
	InitiatePayment(amountPaise int64, bookingId string) (*models.InitiatePaymentResponse, error)
	ClosePayment(sessionId string) (paid bool, err error)
}

type Stripe struct{}

// checkoutLifetime is how long an unpaid checkout holds its seats. Stripe's minimum is
// 30 minutes; the extra minute allows for clock differences.
const checkoutLifetime = 31 * time.Minute

var paymentGatewayMap = map[string]PaymentGatewayService{
	"stripe": &Stripe{},
}

func GetPaymentGatewayService(name string) PaymentGatewayService {
	return paymentGatewayMap[name]
}

func ExecuteApiRequest(req *http.Request) (map[string]any, error) {
	client := &http.Client{}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request %v", err)
	}
	if res.Body != nil {
		defer res.Body.Close()
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read body %v", err)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned non-ok status: %v, body: %v", res.StatusCode, string(body))
	}

	var apiResponse map[string]interface{}
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, fmt.Errorf("failed to parse response %v", err)
	}
	return apiResponse, nil
}

func (s *Stripe) InitiatePayment(amountPaise int64, bookingId string) (*models.InitiatePaymentResponse, error) {
	stripe.Key = config.AppConfig.StripeSecret // your real secret key here

	params := &stripe.CheckoutSessionParams{
		Mode: stripe.String("payment"),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency:   stripe.String("inr"),
					UnitAmount: stripe.Int64(amountPaise),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String("Movie Ticket"),
					},
				},
				Quantity: stripe.Int64(1),
			},
		},
		ClientReferenceID: stripe.String(bookingId),
		ExpiresAt:         stripe.Int64(time.Now().Add(checkoutLifetime).Unix()),
		SuccessURL:        stripe.String(config.PaymentURL("/payment/success?bookingId=" + bookingId)),
		CancelURL:         stripe.String(config.PaymentURL("/payment/cancel?bookingId=" + bookingId)),
	}

	// This will auto-create a Customer if you don't set params.Customer
	sess, err := session.New(params)
	if err != nil {
		return nil, fmt.Errorf("failed to create checkout session: %w", err)
	}
	return &models.InitiatePaymentResponse{
		PaymentLink: sess.URL,
		SessionId:   sess.ID,
		Booking: &models.Booking{
			PaymentInfo: models.PaymentInfo{
				PaymentAmount: float64(amountPaise) / 100,
				PaymentMethod: constants.Stripe,
			},
		},
	}, nil
}

func (s *Stripe) ClosePayment(sessionId string) (bool, error) {
	stripe.Key = config.AppConfig.StripeSecret

	_, expireErr := session.Expire(sessionId, nil)
	if expireErr == nil {
		return false, nil
	}
	// Only open sessions can be expired, so find out why this one could not be.
	sess, err := session.Get(sessionId, nil)
	if err != nil {
		return false, fmt.Errorf("failed to expire checkout session: %w", expireErr)
	}
	switch sess.Status {
	case stripe.CheckoutSessionStatusExpired:
		return false, nil
	case stripe.CheckoutSessionStatusComplete:
		if sess.PaymentStatus == stripe.CheckoutSessionPaymentStatusUnpaid {
			return false, errors.New("the payment is still being processed")
		}
		return true, nil
	}
	return false, fmt.Errorf("failed to expire checkout session: %w", expireErr)
}
