package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

type fakePollLookup struct {
	poll *services.PollWithCounts
	err  error
}

func (f *fakePollLookup) Get(_ context.Context, _ string) (*services.PollWithCounts, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.poll, nil
}

func TestRealtimeWatchRejectsInvalidPollID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewRealtimeHandler(nil, &fakePollLookup{err: services.ErrInvalidPollID}, "http://localhost:5173")
	router.GET("/ws/polls/:id", handler.Watch)

	request := httptest.NewRequest(http.MethodGet, "/ws/polls/not-an-id", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	assertErrorCode(t, recorder, http.StatusBadRequest, "invalid_poll_id")
}

func TestRealtimeWatchRejectsMissingPoll(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := NewRealtimeHandler(nil, &fakePollLookup{err: models.ErrPollNotFound}, "http://localhost:5173")
	router.GET("/ws/polls/:id", handler.Watch)

	request := httptest.NewRequest(http.MethodGet, "/ws/polls/"+bson.NewObjectID().Hex(), nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	assertErrorCode(t, recorder, http.StatusNotFound, "poll_not_found")
}
