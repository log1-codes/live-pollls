package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/models"
)

type fakePollStore struct {
	polls map[bson.ObjectID]*models.Poll
}

func newFakePollStore() *fakePollStore {
	return &fakePollStore{polls: make(map[bson.ObjectID]*models.Poll)}
}

func (f *fakePollStore) Create(_ context.Context, poll *models.Poll) error {
	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}
	f.polls[poll.ID] = poll
	return nil
}

func (f *fakePollStore) FindByID(_ context.Context, id bson.ObjectID) (*models.Poll, error) {
	poll, exists := f.polls[id]
	if !exists {
		return nil, models.ErrPollNotFound
	}
	return poll, nil
}

func (f *fakePollStore) ListByCreator(_ context.Context, creatorID bson.ObjectID) ([]*models.Poll, error) {
	polls := make([]*models.Poll, 0)
	for _, poll := range f.polls {
		if poll.CreatorID == creatorID {
			polls = append(polls, poll)
		}
	}
	return polls, nil
}

func (f *fakePollStore) SetClosed(_ context.Context, id bson.ObjectID, closed bool) error {
	poll, exists := f.polls[id]
	if !exists {
		return models.ErrPollNotFound
	}
	poll.IsClosed = closed
	return nil
}

func (f *fakePollStore) Delete(_ context.Context, id bson.ObjectID) error {
	if _, exists := f.polls[id]; !exists {
		return models.ErrPollNotFound
	}
	delete(f.polls, id)
	return nil
}

type fakePollCounts struct {
	initialized map[string][]string
	counts      map[string]map[string]int64
	deleted     map[string]bool

	initializeErr error
}

func newFakePollCounts() *fakePollCounts {
	return &fakePollCounts{
		initialized: make(map[string][]string),
		counts:      make(map[string]map[string]int64),
		deleted:     make(map[string]bool),
	}
}

func (f *fakePollCounts) Initialize(_ context.Context, pollID string, optionIDs []string) error {
	if f.initializeErr != nil {
		return f.initializeErr
	}

	values := make(map[string]int64, len(optionIDs))
	for _, optionID := range optionIDs {
		values[optionID] = 0
	}
	f.initialized[pollID] = append([]string(nil), optionIDs...)
	f.counts[pollID] = values
	return nil
}

func (f *fakePollCounts) Counts(_ context.Context, pollID string) (map[string]int64, error) {
	values := make(map[string]int64, len(f.counts[pollID]))
	for optionID, count := range f.counts[pollID] {
		values[optionID] = count
	}
	return values, nil
}

func (f *fakePollCounts) Totals(_ context.Context, pollIDs []string) (map[string]int64, error) {
	totals := make(map[string]int64, len(pollIDs))
	for _, pollID := range pollIDs {
		for _, count := range f.counts[pollID] {
			totals[pollID] += count
		}
	}
	return totals, nil
}

func (f *fakePollCounts) Delete(_ context.Context, pollID string) error {
	f.deleted[pollID] = true
	delete(f.counts, pollID)
	return nil
}

func newTestPollService() (*PollService, *fakePollStore, *fakePollCounts) {
	polls := newFakePollStore()
	counts := newFakePollCounts()
	return NewPollService(polls, counts), polls, counts
}

func TestCreatePollTrimsAndInitializesCounts(t *testing.T) {
	service, polls, counts := newTestPollService()
	creator := bson.NewObjectID()

	expiresAt := time.Date(2026, 6, 1, 12, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	poll, err := service.Create(context.Background(), creator.Hex(), CreatePollInput{
		Question:      "  Best language?  ",
		Options:       []string{" Go ", " Rust ", " TypeScript "},
		AllowMultiple: true,
		ExpiresAt:     &expiresAt,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if poll.Question != "Best language?" {
		t.Errorf("Question = %q, want trimmed question", poll.Question)
	}
	if poll.CreatorID != creator {
		t.Errorf("CreatorID = %v, want %v", poll.CreatorID, creator)
	}
	if !poll.AllowMultiple || poll.IsClosed {
		t.Errorf("AllowMultiple = %v, IsClosed = %v, want true/false", poll.AllowMultiple, poll.IsClosed)
	}
	if poll.ExpiresAt == nil || poll.ExpiresAt.Location() != time.UTC {
		t.Errorf("ExpiresAt = %v, want UTC", poll.ExpiresAt)
	}

	wantTexts := []string{"Go", "Rust", "TypeScript"}
	if len(poll.Options) != len(wantTexts) {
		t.Fatalf("Options length = %d, want %d", len(poll.Options), len(wantTexts))
	}
	for i, want := range wantTexts {
		if poll.Options[i].Text != want {
			t.Errorf("Options[%d].Text = %q, want %q", i, poll.Options[i].Text, want)
		}
		if poll.Options[i].ID.IsZero() {
			t.Errorf("Options[%d].ID is zero", i)
		}
	}

	if _, exists := polls.polls[poll.ID]; !exists {
		t.Error("poll was not persisted")
	}
	optionIDs := counts.initialized[poll.ID.Hex()]
	if len(optionIDs) != len(wantTexts) {
		t.Fatalf("initialized option IDs = %d, want %d", len(optionIDs), len(wantTexts))
	}
	for _, count := range counts.counts[poll.ID.Hex()] {
		if count != 0 {
			t.Errorf("initial count = %d, want 0", count)
		}
	}
}

func TestCreatePollValidation(t *testing.T) {
	creator := bson.NewObjectID().Hex()

	tests := []struct {
		name  string
		input CreatePollInput
		field string
	}{
		{
			name:  "question too short",
			input: CreatePollInput{Question: "  ab  ", Options: []string{"Go", "Rust"}},
			field: "question",
		},
		{
			name:  "question too long",
			input: CreatePollInput{Question: strings.Repeat("q", 201), Options: []string{"Go", "Rust"}},
			field: "question",
		},
		{
			name:  "too few options",
			input: CreatePollInput{Question: "Pick one", Options: []string{"Go"}},
			field: "options",
		},
		{
			name:  "too many options",
			input: CreatePollInput{Question: "Pick one", Options: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}},
			field: "options",
		},
		{
			name:  "empty option",
			input: CreatePollInput{Question: "Pick one", Options: []string{"Go", "   "}},
			field: "options",
		},
		{
			name:  "option too long",
			input: CreatePollInput{Question: "Pick one", Options: []string{"Go", strings.Repeat("x", 101)}},
			field: "options",
		},
		{
			name:  "duplicate option after trimming",
			input: CreatePollInput{Question: "Pick one", Options: []string{"Go", " Go "}},
			field: "options",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, _, _ := newTestPollService()
			_, err := service.Create(context.Background(), creator, test.input)

			var validationError *ValidationError
			if !errors.As(err, &validationError) {
				t.Fatalf("Create() error = %v, want *ValidationError", err)
			}
			if validationError.Fields[test.field] == "" {
				t.Errorf("missing validation message for %q: %v", test.field, validationError.Fields)
			}
		})
	}
}

func TestCreatePollRollsBackWhenCountsFail(t *testing.T) {
	service, polls, counts := newTestPollService()
	counts.initializeErr = errors.New("redis unavailable")

	_, err := service.Create(context.Background(), bson.NewObjectID().Hex(), CreatePollInput{
		Question: "Pick one",
		Options:  []string{"Go", "Rust"},
	})
	if err == nil {
		t.Fatal("Create() error = nil, want counts failure")
	}
	if len(polls.polls) != 0 {
		t.Errorf("persisted %d polls after failed count initialization, want 0", len(polls.polls))
	}
}

func TestGetPollFillsMissingCounts(t *testing.T) {
	service, polls, counts := newTestPollService()
	creator := bson.NewObjectID()
	poll := &models.Poll{
		ID:        bson.NewObjectID(),
		CreatorID: creator,
		Question:  "Pick one",
		Options: []models.PollOption{
			{ID: bson.NewObjectID(), Text: "Go"},
			{ID: bson.NewObjectID(), Text: "Rust"},
		},
	}
	polls.polls[poll.ID] = poll
	counts.counts[poll.ID.Hex()] = map[string]int64{poll.Options[0].ID.Hex(): 5}

	result, err := service.Get(context.Background(), poll.ID.Hex())
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if result.Counts[poll.Options[0].ID.Hex()] != 5 {
		t.Errorf("first count = %d, want 5", result.Counts[poll.Options[0].ID.Hex()])
	}
	if count, exists := result.Counts[poll.Options[1].ID.Hex()]; !exists || count != 0 {
		t.Errorf("second count = %d, exists = %v, want 0/true", count, exists)
	}

	if _, err := service.Get(context.Background(), "not-an-object-id"); !errors.Is(err, ErrInvalidPollID) {
		t.Errorf("Get() error = %v, want ErrInvalidPollID", err)
	}
}

func TestClosePollOwnerOnly(t *testing.T) {
	service, _, _ := newTestPollService()
	owner := bson.NewObjectID()
	other := bson.NewObjectID()

	poll, err := service.Create(context.Background(), owner.Hex(), CreatePollInput{
		Question: "Pick one",
		Options:  []string{"Go", "Rust"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if _, err := service.Close(context.Background(), other.Hex(), poll.ID.Hex()); !errors.Is(err, ErrNotPollOwner) {
		t.Errorf("Close() error = %v, want ErrNotPollOwner", err)
	}

	closed, err := service.Close(context.Background(), owner.Hex(), poll.ID.Hex())
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !closed.IsClosed {
		t.Error("poll was not closed")
	}

	if _, err := service.Close(context.Background(), owner.Hex(), "invalid"); !errors.Is(err, ErrInvalidPollID) {
		t.Errorf("Close() error = %v, want ErrInvalidPollID", err)
	}
}

func TestDeletePollOwnerOnlyAndDeletesCounts(t *testing.T) {
	service, polls, counts := newTestPollService()
	owner := bson.NewObjectID()
	other := bson.NewObjectID()

	poll, err := service.Create(context.Background(), owner.Hex(), CreatePollInput{
		Question: "Pick one",
		Options:  []string{"Go", "Rust"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := service.Delete(context.Background(), other.Hex(), poll.ID.Hex()); !errors.Is(err, ErrNotPollOwner) {
		t.Errorf("Delete() error = %v, want ErrNotPollOwner", err)
	}
	if _, exists := polls.polls[poll.ID]; !exists {
		t.Fatal("poll was deleted by a non-owner")
	}

	if err := service.Delete(context.Background(), owner.Hex(), poll.ID.Hex()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, exists := polls.polls[poll.ID]; exists {
		t.Error("poll was not deleted")
	}
	if !counts.deleted[poll.ID.Hex()] {
		t.Error("poll counts were not deleted")
	}
}

func TestListMineIncludesTotalVotes(t *testing.T) {
	service, _, counts := newTestPollService()
	owner := bson.NewObjectID()

	poll, err := service.Create(context.Background(), owner.Hex(), CreatePollInput{
		Question: "Pick one",
		Options:  []string{"Go", "Rust"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	counts.counts[poll.ID.Hex()][poll.Options[0].ID.Hex()] = 3
	counts.counts[poll.ID.Hex()][poll.Options[1].ID.Hex()] = 4

	results, err := service.ListMine(context.Background(), owner.Hex())
	if err != nil {
		t.Fatalf("ListMine() error = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("ListMine() returned %d polls, want 1", len(results))
	}
	if results[0].TotalVotes != 7 {
		t.Errorf("TotalVotes = %d, want 7", results[0].TotalVotes)
	}
}
