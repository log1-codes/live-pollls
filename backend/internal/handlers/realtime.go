package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/middleware"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/realtime"
	"live-poll/backend/internal/services"
)

const realtimeRequestTimeout = 10 * time.Second

// PollLookup is the poll lookup behavior needed by the realtime handler.
type PollLookup interface {
	Get(ctx context.Context, pollID string) (*services.PollWithCounts, error)
}

// RealtimeHandler upgrades poll watchers to WebSockets.
type RealtimeHandler struct {
	hub        *realtime.Hub
	polls      PollLookup
	corsOrigin string
	upgrader   websocket.Upgrader
}

// NewRealtimeHandler creates a RealtimeHandler.
func NewRealtimeHandler(hub *realtime.Hub, polls PollLookup, corsOrigin string) *RealtimeHandler {
	h := &RealtimeHandler{
		hub:        hub,
		polls:      polls,
		corsOrigin: corsOrigin,
	}
	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return middleware.AllowedOrigin(h.corsOrigin, r.Header.Get("Origin"))
		},
	}
	return h
}

// Watch streams live poll updates to a WebSocket client.
func (h *RealtimeHandler) Watch(c *gin.Context) {
	pollID := c.Param("id")

	ctx, cancel := context.WithTimeout(c.Request.Context(), realtimeRequestTimeout)
	poll, err := h.polls.Get(ctx, pollID)
	cancel()
	if err != nil {
		switch {
		case errors.Is(err, services.ErrInvalidPollID):
			httpx.RespondError(c, http.StatusBadRequest, "invalid_poll_id", "poll id must be a valid ObjectID")
		case errors.Is(err, models.ErrPollNotFound):
			httpx.RespondError(c, http.StatusNotFound, "poll_not_found", "poll not found")
		default:
			log.Printf("realtime: get poll %s: %v", pollID, err)
			httpx.RespondError(c, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
		}
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		// Upgrade already wrote the HTTP error response.
		log.Printf("realtime: upgrade poll %s: %v", pollID, err)
		return
	}

	// Use a background context for the long-lived connection; request context is
	// canceled after the handler returns in some server configurations.
	if err := h.hub.Serve(context.Background(), poll.Poll.ID.Hex(), conn); err != nil {
		log.Printf("realtime: serve poll %s: %v", pollID, err)
		_ = conn.Close()
	}
}
