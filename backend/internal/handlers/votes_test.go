package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/middleware"
	"live-poll/backend/internal/models"
	"live-poll/backend/internal/services"
)

type fakeVoteService struct {
	result *services.VoteResult
	err    error
	inputs []services.VoteInput
}

func (f *fakeVoteService) Vote(_ context.Context, input services.VoteInput) (*services.VoteResult, error) {
	f.inputs = append(f.inputs, input)
	if f.err != nil {
		return nil, f.err
	}
	return f.result, nil
}

func newVoteTestRouter(votes *fakeVoteService) (*gin.Engine, *services.TokenService) {
	tokens := services.NewTokenService("test-secret-at-least-32-characters")
	handler := NewVoteHandler(votes)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/polls/:id/vote", middleware.OptionalAuth(tokens), handler.Vote)
	return router, tokens
}

func performVoteRequest(router *gin.Engine, pollID string, body any, token, voterID string) *httptest.ResponseRecorder {
	var requestBody bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&requestBody).Encode(body)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/polls/"+pollID+"/vote", &requestBody)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if voterID != "" {
		request.Header.Set("X-Voter-ID", voterID)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestVoteHandlerAnonymousMintsCookie(t *testing.T) {
	pollID := bson.NewObjectID().Hex()
	optionID := bson.NewObjectID().Hex()
	votes := &fakeVoteService{
		result: &services.VoteResult{
			PollID:     pollID,
			Counts:     map[string]int64{optionID: 2},
			TotalVotes: 2,
		},
	}
	router, _ := newVoteTestRouter(votes)

	recorder := performVoteRequest(router, pollID, map[string]any{
		"optionIds": []string{optionID},
	}, "", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var body voteResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.PollID != pollID || body.TotalVotes != 2 || body.Counts[optionID] != 2 {
		t.Errorf("response = %+v, want poll %s with 2 votes", body, pollID)
	}

	if len(votes.inputs) != 1 {
		t.Fatalf("service calls = %d, want 1", len(votes.inputs))
	}
	input := votes.inputs[0]
	if input.PollID != pollID || input.ClientIP == "" || input.VoterID == "" {
		t.Errorf("service input = %+v, want poll, client IP, and voter ID", input)
	}
	if input.UserID != "" {
		t.Errorf("UserID = %q, want empty for anonymous vote", input.UserID)
	}

	var voterCookie *http.Cookie
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == voterIDCookieName {
			voterCookie = cookie
		}
	}
	if voterCookie == nil || voterCookie.Value == "" {
		t.Fatal("voter_id cookie was not set")
	}
	if !voterCookie.HttpOnly {
		t.Error("voter_id cookie is not HttpOnly")
	}
}

func TestVoteHandlerReusesMintedCookie(t *testing.T) {
	pollID := bson.NewObjectID().Hex()
	optionID := bson.NewObjectID().Hex()
	votes := &fakeVoteService{result: &services.VoteResult{
		PollID: pollID, Counts: map[string]int64{optionID: 1}, TotalVotes: 1,
	}}
	router, _ := newVoteTestRouter(votes)

	first := performVoteRequest(router, pollID, map[string]any{
		"optionIds": []string{optionID},
	}, "", "")
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", first.Code, first.Body.String())
	}

	var voterCookie *http.Cookie
	for _, cookie := range first.Result().Cookies() {
		if cookie.Name == voterIDCookieName {
			voterCookie = cookie
		}
	}
	if voterCookie == nil {
		t.Fatal("voter_id cookie was not set")
	}

	var requestBody bytes.Buffer
	_ = json.NewEncoder(&requestBody).Encode(map[string]any{"optionIds": []string{optionID}})
	request := httptest.NewRequest(http.MethodPost, "/api/polls/"+pollID+"/vote", &requestBody)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(voterCookie)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if len(votes.inputs) != 2 {
		t.Fatalf("service calls = %d, want 2", len(votes.inputs))
	}
	if votes.inputs[1].VoterID != voterCookie.Value {
		t.Errorf("second VoterID = %q, want cookie value %q", votes.inputs[1].VoterID, voterCookie.Value)
	}
}

func TestVoteHandlerUsesSuppliedVoterID(t *testing.T) {
	pollID := bson.NewObjectID().Hex()
	optionID := bson.NewObjectID().Hex()
	votes := &fakeVoteService{result: &services.VoteResult{
		PollID: pollID, Counts: map[string]int64{optionID: 1}, TotalVotes: 1,
	}}
	router, _ := newVoteTestRouter(votes)

	recorder := performVoteRequest(router, pollID, map[string]any{
		"optionIds": []string{optionID},
	}, "", "my-stable-voter-id")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	if votes.inputs[0].VoterID != "my-stable-voter-id" {
		t.Errorf("VoterID = %q, want supplied header value", votes.inputs[0].VoterID)
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == voterIDCookieName {
			t.Error("voter_id cookie was set even though the client supplied a voter ID")
		}
	}
}

func TestVoteHandlerAuthenticatedIdentity(t *testing.T) {
	pollID := bson.NewObjectID().Hex()
	optionID := bson.NewObjectID().Hex()
	votes := &fakeVoteService{result: &services.VoteResult{
		PollID: pollID, Counts: map[string]int64{optionID: 1}, TotalVotes: 1,
	}}
	router, tokens := newVoteTestRouter(votes)
	userID := bson.NewObjectID()
	token, err := tokens.Issue(userID.Hex())
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	recorder := performVoteRequest(router, pollID, map[string]any{
		"optionIds": []string{optionID},
	}, token, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if votes.inputs[0].UserID != userID.Hex() {
		t.Errorf("UserID = %q, want %q", votes.inputs[0].UserID, userID.Hex())
	}
}

func TestVoteHandlerRejectsInvalidToken(t *testing.T) {
	votes := &fakeVoteService{}
	router, _ := newVoteTestRouter(votes)

	recorder := performVoteRequest(router, bson.NewObjectID().Hex(), map[string]any{
		"optionIds": []string{bson.NewObjectID().Hex()},
	}, "not-a-token", "")
	assertErrorCode(t, recorder, http.StatusUnauthorized, "unauthorized")
	if len(votes.inputs) != 0 {
		t.Error("service was called with an invalid token")
	}
}

func TestVoteHandlerRejectsInvalidBodyAndVoterID(t *testing.T) {
	votes := &fakeVoteService{}
	router, _ := newVoteTestRouter(votes)
	pollID := bson.NewObjectID().Hex()

	invalidBody := httptest.NewRequest(http.MethodPost, "/api/polls/"+pollID+"/vote", strings.NewReader("{"))
	invalidBody.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, invalidBody)
	assertErrorCode(t, recorder, http.StatusBadRequest, "invalid_body")

	longVoterID := strings.Repeat("x", voterIDMaxLength+1)
	recorder = performVoteRequest(router, pollID, map[string]any{
		"optionIds": []string{bson.NewObjectID().Hex()},
	}, "", longVoterID)
	assertErrorCode(t, recorder, http.StatusBadRequest, "invalid_voter_id")

	if len(votes.inputs) != 0 {
		t.Error("service was called for an invalid request")
	}
}

func TestVoteHandlerErrorMapping(t *testing.T) {
	pollID := bson.NewObjectID().Hex()
	optionID := bson.NewObjectID().Hex()
	body := map[string]any{"optionIds": []string{optionID}}

	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{name: "already voted", err: services.ErrAlreadyVoted, status: http.StatusConflict, code: "already_voted"},
		{name: "closed", err: services.ErrPollClosed, status: http.StatusConflict, code: "poll_closed"},
		{name: "expired", err: services.ErrPollExpired, status: http.StatusConflict, code: "poll_expired"},
		{name: "rate limited", err: services.ErrVoteRateLimited, status: http.StatusTooManyRequests, code: "rate_limited"},
		{name: "invalid poll id", err: services.ErrInvalidPollID, status: http.StatusBadRequest, code: "invalid_poll_id"},
		{name: "missing poll", err: models.ErrPollNotFound, status: http.StatusNotFound, code: "poll_not_found"},
		{name: "invalid voter id", err: services.ErrInvalidVoterID, status: http.StatusBadRequest, code: "invalid_voter_id"},
		{name: "unexpected", err: errors.New("boom"), status: http.StatusInternalServerError, code: "internal_error"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			votes := &fakeVoteService{err: test.err}
			router, _ := newVoteTestRouter(votes)

			recorder := performVoteRequest(router, pollID, body, "", "voter")
			assertErrorCode(t, recorder, test.status, test.code)
		})
	}
}

func TestVoteHandlerValidationError(t *testing.T) {
	votes := &fakeVoteService{err: &services.ValidationError{Fields: map[string]string{
		"optionIds": "select at least one option",
	}}}
	router, _ := newVoteTestRouter(votes)

	recorder := performVoteRequest(router, bson.NewObjectID().Hex(), map[string]any{
		"optionIds": []string{},
	}, "", "voter")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "validation_error" || body.Error.Fields["optionIds"] == "" {
		t.Errorf("error = %+v, want optionIds validation error", body.Error)
	}
}

func TestVoteRateLimitedSetsRetryAfter(t *testing.T) {
	votes := &fakeVoteService{err: services.ErrVoteRateLimited}
	router, _ := newVoteTestRouter(votes)

	recorder := performVoteRequest(router, bson.NewObjectID().Hex(), map[string]any{
		"optionIds": []string{bson.NewObjectID().Hex()},
	}, "", "voter")
	assertErrorCode(t, recorder, http.StatusTooManyRequests, "rate_limited")
	if recorder.Header().Get("Retry-After") != "60" {
		t.Errorf("Retry-After = %q, want 60", recorder.Header().Get("Retry-After"))
	}
}
