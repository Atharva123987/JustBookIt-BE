package controller

import (
	"encoding/json"
	"errors"
	"net/http"
	apiresponse "ticketBookingSystem/internal/apiResponse"
	"ticketBookingSystem/repository"
	"ticketBookingSystem/service"

	"github.com/gin-gonic/gin"
)

type userStateController struct {
	service service.UserStateService
}

type UserStateController interface {
	GetState(ctx *gin.Context)
	UpdateState(ctx *gin.Context)
	ClearIntent(ctx *gin.Context)
}

// Constructor
func NewUserStateController(s service.UserStateService) *userStateController {
	return &userStateController{
		service: s,
	}
}

// GET /user-state/:userId
func (c *userStateController) GetState(ctx *gin.Context) {
	deviceID := ctx.GetString("device_id")
	if deviceID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("user id is required"), http.StatusBadRequest)
		return
	}

	state, err := c.service.GetState(ctx, deviceID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"data": state,
	})
}

// parseStateUpdate reads a state update. A field sent as JSON null is an explicit
// clear and is listed in cleared; a field left out of the body is not touched.
func parseStateUpdate(body []byte) (state repository.UserState, cleared []string, err error) {
	if err = json.Unmarshal(body, &state); err != nil {
		return state, nil, err
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(body, &raw); err != nil {
		return state, nil, err
	}
	for field, value := range raw {
		if string(value) == "null" {
			cleared = append(cleared, field)
		}
	}
	return state, cleared, nil
}

// POST /user-state/:userId
func (c *userStateController) UpdateState(ctx *gin.Context) {
	deviceID := ctx.GetString("device_id")
	if deviceID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("user id is required"), http.StatusBadRequest)
		return
	}

	body, err := ctx.GetRawData()
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	state, cleared, err := parseStateUpdate(body)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	err = c.service.UpdateState(ctx, deviceID, state, cleared)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "state updated successfully",
	})
}

// DELETE /user-state/:userId/intent
func (c *userStateController) ClearState(ctx *gin.Context) {
	deviceID := ctx.GetString("device_id")
	if deviceID == "" {
		apiresponse.NewErrorResponse(ctx, errors.New("user id is required"), http.StatusBadRequest)
		return
	}

	err := c.service.ClearState(ctx, deviceID)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"message": "state cleared",
	})
}
