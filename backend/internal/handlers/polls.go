package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

const pollRequestTimeout = 10 * time.Second

// PollHandler exposes poll lifecycle endpoints.
type PollHandler struct {
	polls *services.PollService
}

// NewPollHandler creates a PollHandler.
func NewPollHandler(polls *services.PollService) *PollHandler {
	return &PollHandler{polls: polls}
}

type createPollRequest struct {
	Question      string     `json:"question"`
	Options       []string   `json:"options"`
	AllowMultiple bool       `json:"allowMultiple"`
	ExpiresAt     *time.Time `json:"expiresAt"`
}

// PollResponse is the public JSON representation of a poll.
type PollResponse struct {
	ID            string               `json:"id"`
	CreatorID     string               `json:"creatorId"`
	Question      string               `json:"question"`
	Options       []pollOptionResponse `json:"options"`
	AllowMultiple bool                 `json:"allowMultiple"`
	IsClosed      bool                 `json:"isClosed"`
	ExpiresAt     *time.Time           `json:"expiresAt,omitempty"`
	CreatedAt     time.Time            `json:"createdAt"`
}

type pollOptionResponse struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type pollWithVotesResponse struct {
	PollResponse
	TotalVotes int64 `json:"totalVotes"`
}

type pollWithCountsResponse struct {
	Poll       PollResponse     `json:"poll"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"totalVotes"`
}

// Create creates a poll for the authenticated user.
func (h *PollHandler) Create(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var request createPollRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.RespondError(c, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), pollRequestTimeout)
	defer cancel()

	poll, err := h.polls.Create(ctx, userID, services.CreatePollInput{
		Question:      request.Question,
		Options:       request.Options,
		AllowMultiple: request.AllowMultiple,
		ExpiresAt:     request.ExpiresAt,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"poll": toPollResponse(poll)})
}

// Mine lists the authenticated user's polls with total votes.
func (h *PollHandler) Mine(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), pollRequestTimeout)
	defer cancel()

	polls, err := h.polls.ListMine(ctx, userID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	response := make([]pollWithVotesResponse, 0, len(polls))
	for _, item := range polls {
		response = append(response, pollWithVotesResponse{
			PollResponse: toPollResponse(item.Poll),
			TotalVotes:   item.TotalVotes,
		})
	}

	c.JSON(http.StatusOK, gin.H{"polls": response})
}

// Get returns a poll and its current counts. It is public.
func (h *PollHandler) Get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), pollRequestTimeout)
	defer cancel()

	result, err := h.polls.Get(ctx, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	var totalVotes int64
	for _, count := range result.Counts {
		totalVotes += count
	}

	c.JSON(http.StatusOK, pollWithCountsResponse{
		Poll:       toPollResponse(result.Poll),
		Counts:     result.Counts,
		TotalVotes: totalVotes,
	})
}

// Close marks an owned poll as closed.
func (h *PollHandler) Close(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), pollRequestTimeout)
	defer cancel()

	poll, err := h.polls.Close(ctx, userID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": toPollResponse(poll)})
}

// Delete removes an owned poll and its Redis counts.
func (h *PollHandler) Delete(c *gin.Context) {
	userID, ok := authenticatedUserID(c)
	if !ok {
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), pollRequestTimeout)
	defer cancel()

	if err := h.polls.Delete(ctx, userID, c.Param("id")); err != nil {
		h.handleError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// handleError maps poll service errors to consistent HTTP responses.
func (h *PollHandler) handleError(c *gin.Context, err error) {
	var validationError *services.ValidationError
	switch {
	case errors.As(err, &validationError):
		httpx.RespondValidationError(c, validationError.Fields)
	case errors.Is(err, services.ErrInvalidPollID):
		httpx.RespondError(c, http.StatusBadRequest, "invalid_poll_id", "poll id must be a valid ObjectID")
	case errors.Is(err, models.ErrPollNotFound):
		httpx.RespondError(c, http.StatusNotFound, "poll_not_found", "poll not found")
	case errors.Is(err, services.ErrNotPollOwner):
		httpx.RespondError(c, http.StatusForbidden, "forbidden", "you do not own this poll")
	case errors.Is(err, services.ErrInvalidUserID):
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
	default:
		log.Printf("polls: %v", err)
		httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	}
}

func toPollResponse(poll *models.Poll) PollResponse {
	options := make([]pollOptionResponse, 0, len(poll.Options))
	for _, option := range poll.Options {
		options = append(options, pollOptionResponse{
			ID:   option.ID.Hex(),
			Text: option.Text,
		})
	}

	return PollResponse{
		ID:            poll.ID.Hex(),
		CreatorID:     poll.CreatorID.Hex(),
		Question:      poll.Question,
		Options:       options,
		AllowMultiple: poll.AllowMultiple,
		IsClosed:      poll.IsClosed,
		ExpiresAt:     poll.ExpiresAt,
		CreatedAt:     poll.CreatedAt,
	}
}
