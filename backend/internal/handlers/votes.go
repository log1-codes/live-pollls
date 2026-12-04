package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

const (
	voteRequestTimeout = 10 * time.Second

	voterIDCookieName = "voterId"
	// legacyVoterIDCookieName keeps anonymous voters stable for clients that
	// already received the earlier snake_case cookie.
	legacyVoterIDCookieName = "voter_id"
	voterIDHeaderName       = "X-Voter-ID"
	voterIDHeaderAlias      = "X-VoterId"
	voterIDMaxAge           = 365 * 24 * 60 * 60 // one year, in seconds
	voterIDMaxLength        = 128
)

// voteService is the behavior VoteHandler needs. It is an interface so HTTP
// behavior can be tested without Redis or MongoDB.
type voteService interface {
	Vote(ctx context.Context, input services.VoteInput) (*services.VoteResult, error)
}

// VoteHandler exposes the public voting endpoint.
type VoteHandler struct {
	votes voteService
}

// NewVoteHandler creates a VoteHandler.
func NewVoteHandler(votes voteService) *VoteHandler {
	return &VoteHandler{votes: votes}
}

type voteRequest struct {
	OptionIDs []string `json:"optionIds"`
}

type voteResponse struct {
	PollID     string           `json:"pollId"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"totalVotes"`
}

// Vote casts a vote. Authentication is optional: a valid token makes the vote
// attributable to the user, while anonymous voters are identified by a hashed
// IP and voter ID.
func (h *VoteHandler) Vote(c *gin.Context) {
	var request voteRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		httpx.RespondError(c, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	userID, _ := authenticatedUserID(c)

	voterID := ""
	if userID == "" {
		var err error
		voterID, err = resolveVoterID(c)
		if err != nil {
			httpx.RespondError(c, http.StatusBadRequest, "invalid_voter_id", "voter id must be at most 128 characters")
			return
		}
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), voteRequestTimeout)
	defer cancel()

	result, err := h.votes.Vote(ctx, services.VoteInput{
		PollID:    c.Param("id"),
		OptionIDs: request.OptionIDs,
		UserID:    userID,
		ClientIP:  c.ClientIP(),
		VoterID:   voterID,
	})
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, voteResponse{
		PollID:     result.PollID,
		Counts:     result.Counts,
		TotalVotes: result.TotalVotes,
	})
}

// resolveVoterID returns the client-supplied voter ID, or mints one and stores
// it in an HttpOnly cookie so repeat votes from the same browser are deduped.
func resolveVoterID(c *gin.Context) (string, error) {
	voterID := strings.TrimSpace(firstHeader(c, voterIDHeaderName, voterIDHeaderAlias))
	if voterID == "" {
		for _, name := range []string{voterIDCookieName, legacyVoterIDCookieName} {
			if cookie, err := c.Cookie(name); err == nil {
				voterID = strings.TrimSpace(cookie)
				if voterID != "" {
					break
				}
			}
		}
	}

	if voterID != "" {
		if len(voterID) > voterIDMaxLength {
			return "", services.ErrInvalidVoterID
		}
		return voterID, nil
	}

	generated, err := newVoterID()
	if err != nil {
		return "", err
	}

	secure := c.Request.TLS != nil ||
		strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(voterIDCookieName, generated, voterIDMaxAge, "/", "", secure, true)
	return generated, nil
}

func firstHeader(c *gin.Context, names ...string) string {
	for _, name := range names {
		if value := c.GetHeader(name); value != "" {
			return value
		}
	}
	return ""
}

func newVoterID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// handleError maps vote service errors to consistent HTTP responses.
func (h *VoteHandler) handleError(c *gin.Context, err error) {
	var validationError *services.ValidationError
	switch {
	case errors.As(err, &validationError):
		httpx.RespondValidationError(c, validationError.Fields)
	case errors.Is(err, services.ErrInvalidPollID):
		httpx.RespondError(c, http.StatusBadRequest, "invalid_poll_id", "poll id must be a valid ObjectID")
	case errors.Is(err, models.ErrPollNotFound):
		httpx.RespondError(c, http.StatusNotFound, "poll_not_found", "poll not found")
	case errors.Is(err, services.ErrPollClosed):
		httpx.RespondError(c, http.StatusConflict, "poll_closed", "this poll is closed")
	case errors.Is(err, services.ErrPollExpired):
		httpx.RespondError(c, http.StatusConflict, "poll_expired", "this poll has expired")
	case errors.Is(err, services.ErrAlreadyVoted):
		httpx.RespondError(c, http.StatusConflict, "already_voted", "you have already voted in this poll")
	case errors.Is(err, services.ErrVoteRateLimited):
		c.Header("Retry-After", "60")
		httpx.RespondError(c, http.StatusTooManyRequests, "rate_limited", "too many votes, try again shortly")
	case errors.Is(err, services.ErrInvalidVoterID):
		httpx.RespondError(c, http.StatusBadRequest, "invalid_voter_id", "voter id must be at most 128 characters")
	case errors.Is(err, services.ErrInvalidUserID):
		httpx.RespondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
	default:
		log.Printf("votes: %v", err)
		httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	}
}
