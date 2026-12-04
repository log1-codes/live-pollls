package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/middleware"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

type pollTestStore struct {
	polls map[bson.ObjectID]*models.Poll
}

func newPollTestStore() *pollTestStore {
	return &pollTestStore{polls: make(map[bson.ObjectID]*models.Poll)}
}

func (p *pollTestStore) Create(_ context.Context, poll *models.Poll) error {
	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}
	p.polls[poll.ID] = poll
	return nil
}

func (p *pollTestStore) FindByID(_ context.Context, id bson.ObjectID) (*models.Poll, error) {
	poll, exists := p.polls[id]
	if !exists {
		return nil, models.ErrPollNotFound
	}
	return poll, nil
}

func (p *pollTestStore) ListByCreator(_ context.Context, creatorID bson.ObjectID) ([]*models.Poll, error) {
	polls := make([]*models.Poll, 0)
	for _, poll := range p.polls {
		if poll.CreatorID == creatorID {
			polls = append(polls, poll)
		}
	}
	return polls, nil
}

func (p *pollTestStore) SetClosed(_ context.Context, id bson.ObjectID, closed bool) error {
	poll, exists := p.polls[id]
	if !exists {
		return models.ErrPollNotFound
	}
	poll.IsClosed = closed
	return nil
}

func (p *pollTestStore) Delete(_ context.Context, id bson.ObjectID) error {
	if _, exists := p.polls[id]; !exists {
		return models.ErrPollNotFound
	}
	delete(p.polls, id)
	return nil
}

type pollTestCounts struct {
	counts  map[string]map[string]int64
	deleted map[string]bool
}

func newPollTestCounts() *pollTestCounts {
	return &pollTestCounts{
		counts:  make(map[string]map[string]int64),
		deleted: make(map[string]bool),
	}
}

func (p *pollTestCounts) Initialize(_ context.Context, pollID string, optionIDs []string) error {
	values := make(map[string]int64, len(optionIDs))
	for _, optionID := range optionIDs {
		values[optionID] = 0
	}
	p.counts[pollID] = values
	return nil
}

func (p *pollTestCounts) Counts(_ context.Context, pollID string) (map[string]int64, error) {
	values := make(map[string]int64, len(p.counts[pollID]))
	for optionID, count := range p.counts[pollID] {
		values[optionID] = count
	}
	return values, nil
}

func (p *pollTestCounts) Totals(_ context.Context, pollIDs []string) (map[string]int64, error) {
	totals := make(map[string]int64, len(pollIDs))
	for _, pollID := range pollIDs {
		for _, count := range p.counts[pollID] {
			totals[pollID] += count
		}
	}
	return totals, nil
}

func (p *pollTestCounts) Delete(_ context.Context, pollID string) error {
	p.deleted[pollID] = true
	delete(p.counts, pollID)
	return nil
}

func newPollTestRouter() (*gin.Engine, *services.TokenService) {
	polls := newPollTestStore()
	counts := newPollTestCounts()
	service := services.NewPollService(polls, counts)
	handler := NewPollHandler(service)

	tokens := services.NewTokenService("test-secret-at-least-32-characters")
	auth := middleware.AuthRequired(tokens)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api/polls")
	group.POST("", auth, handler.Create)
	group.GET("/mine", auth, handler.Mine)
	group.GET("/:id", handler.Get)
	group.PATCH("/:id/close", auth, handler.Close)
	group.DELETE("/:id", auth, handler.Delete)

	return router, tokens
}

func TestPollLifecycle(t *testing.T) {
	router, tokens := newPollTestRouter()
	ownerID := bson.NewObjectID()
	ownerToken, err := tokens.Issue(ownerID.Hex())
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	created := performJSONRequest(router, http.MethodPost, "/api/polls", map[string]any{
		"question":      "Best language?",
		"options":       []string{"Go", "Rust"},
		"allowMultiple": true,
	}, ownerToken)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", created.Code, created.Body.String())
	}

	var createdBody struct {
		Poll struct {
			ID        string `json:"id"`
			CreatorID string `json:"creatorId"`
			Question  string `json:"question"`
			Options   []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options"`
			AllowMultiple bool `json:"allowMultiple"`
			IsClosed      bool `json:"isClosed"`
		} `json:"poll"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatalf("decode create body: %v", err)
	}
	if createdBody.Poll.ID == "" || createdBody.Poll.CreatorID != ownerID.Hex() {
		t.Fatalf("unexpected created poll: %+v", createdBody.Poll)
	}
	if len(createdBody.Poll.Options) != 2 || !createdBody.Poll.AllowMultiple || createdBody.Poll.IsClosed {
		t.Fatalf("unexpected created poll: %+v", createdBody.Poll)
	}

	public := performJSONRequest(router, http.MethodGet, "/api/polls/"+createdBody.Poll.ID, nil, "")
	if public.Code != http.StatusOK {
		t.Fatalf("get status = %d, body = %s", public.Code, public.Body.String())
	}
	var publicBody struct {
		Poll struct {
			ID string `json:"id"`
		} `json:"poll"`
		Counts     map[string]int64 `json:"counts"`
		TotalVotes int64            `json:"totalVotes"`
	}
	if err := json.Unmarshal(public.Body.Bytes(), &publicBody); err != nil {
		t.Fatalf("decode public body: %v", err)
	}
	if publicBody.Poll.ID != createdBody.Poll.ID {
		t.Errorf("public poll ID = %q, want %q", publicBody.Poll.ID, createdBody.Poll.ID)
	}
	if len(publicBody.Counts) != 2 || publicBody.TotalVotes != 0 {
		t.Errorf("public counts = %v, total = %d, want two zero counts", publicBody.Counts, publicBody.TotalVotes)
	}

	mine := performJSONRequest(router, http.MethodGet, "/api/polls/mine", nil, ownerToken)
	if mine.Code != http.StatusOK {
		t.Fatalf("mine status = %d, body = %s", mine.Code, mine.Body.String())
	}
	var mineBody struct {
		Polls []struct {
			ID         string `json:"id"`
			TotalVotes int64  `json:"totalVotes"`
		} `json:"polls"`
	}
	if err := json.Unmarshal(mine.Body.Bytes(), &mineBody); err != nil {
		t.Fatalf("decode mine body: %v", err)
	}
	if len(mineBody.Polls) != 1 || mineBody.Polls[0].ID != createdBody.Poll.ID {
		t.Fatalf("mine polls = %+v, want created poll", mineBody.Polls)
	}

	otherToken, err := tokens.Issue(bson.NewObjectID().Hex())
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	otherClose := performJSONRequest(router, http.MethodPatch, "/api/polls/"+createdBody.Poll.ID+"/close", nil, otherToken)
	assertErrorCode(t, otherClose, http.StatusForbidden, "forbidden")

	closed := performJSONRequest(router, http.MethodPatch, "/api/polls/"+createdBody.Poll.ID+"/close", nil, ownerToken)
	if closed.Code != http.StatusOK {
		t.Fatalf("close status = %d, body = %s", closed.Code, closed.Body.String())
	}
	var closedBody struct {
		Poll struct {
			IsClosed bool `json:"isClosed"`
		} `json:"poll"`
	}
	if err := json.Unmarshal(closed.Body.Bytes(), &closedBody); err != nil {
		t.Fatalf("decode close body: %v", err)
	}
	if !closedBody.Poll.IsClosed {
		t.Error("poll was not marked closed")
	}

	otherDelete := performJSONRequest(router, http.MethodDelete, "/api/polls/"+createdBody.Poll.ID, nil, otherToken)
	assertErrorCode(t, otherDelete, http.StatusForbidden, "forbidden")

	deleted := performJSONRequest(router, http.MethodDelete, "/api/polls/"+createdBody.Poll.ID, nil, ownerToken)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", deleted.Code, deleted.Body.String())
	}

	missing := performJSONRequest(router, http.MethodGet, "/api/polls/"+createdBody.Poll.ID, nil, "")
	assertErrorCode(t, missing, http.StatusNotFound, "poll_not_found")
}

func TestPollValidationAndErrors(t *testing.T) {
	router, tokens := newPollTestRouter()
	token, err := tokens.Issue(bson.NewObjectID().Hex())
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	invalid := performJSONRequest(router, http.MethodPost, "/api/polls", map[string]any{
		"question": "ab",
		"options":  []string{"Go", " Go "},
	}, token)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, body = %s", invalid.Code, invalid.Body.String())
	}

	invalidID := performJSONRequest(router, http.MethodGet, "/api/polls/not-an-object-id", nil, "")
	assertErrorCode(t, invalidID, http.StatusBadRequest, "invalid_poll_id")

	unauthorized := performJSONRequest(router, http.MethodPost, "/api/polls", map[string]any{
		"question": "Best language?",
		"options":  []string{"Go", "Rust"},
	}, "")
	assertErrorCode(t, unauthorized, http.StatusUnauthorized, "unauthorized")

	var body httpx.ErrorResponse
	if err := json.Unmarshal(invalid.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode validation body: %v", err)
	}
	if body.Error.Code != "validation_error" || body.Error.Fields["question"] == "" || body.Error.Fields["options"] == "" {
		t.Errorf("unexpected validation error: %+v", body.Error)
	}
}
