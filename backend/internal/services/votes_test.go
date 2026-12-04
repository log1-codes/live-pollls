package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/models"
)

type fakeVoteStore struct {
	votes []*models.Vote
	err   error
}

func (f *fakeVoteStore) Create(_ context.Context, vote *models.Vote) error {
	if f.err != nil {
		return f.err
	}
	if vote.ID.IsZero() {
		vote.ID = bson.NewObjectID()
	}
	f.votes = append(f.votes, vote)
	return nil
}

type fakeVoteCounts struct {
	voters map[string]map[string]bool
	counts map[string]map[string]int64
	// published stores the last payload per poll channel.
	published    map[string][]byte
	viewerCounts map[string]int64

	claimErr     error
	incrementErr error
	publishErr   error
}

func newFakeVoteCounts() *fakeVoteCounts {
	return &fakeVoteCounts{
		voters:       make(map[string]map[string]bool),
		counts:       make(map[string]map[string]int64),
		published:    make(map[string][]byte),
		viewerCounts: make(map[string]int64),
	}
}

func (f *fakeVoteCounts) ClaimVoter(_ context.Context, pollID, voterKey string) (bool, error) {
	if f.claimErr != nil {
		return false, f.claimErr
	}
	if f.voters[pollID] == nil {
		f.voters[pollID] = make(map[string]bool)
	}
	if f.voters[pollID][voterKey] {
		return false, nil
	}
	f.voters[pollID][voterKey] = true
	return true, nil
}

func (f *fakeVoteCounts) ReleaseVoter(_ context.Context, pollID, voterKey string) error {
	delete(f.voters[pollID], voterKey)
	return nil
}

func (f *fakeVoteCounts) IncrementOptions(_ context.Context, pollID string, optionIDs []string) (map[string]int64, error) {
	if f.incrementErr != nil {
		return nil, f.incrementErr
	}
	if f.counts[pollID] == nil {
		f.counts[pollID] = make(map[string]int64)
	}
	for _, optionID := range optionIDs {
		f.counts[pollID][optionID]++
	}

	updated := make(map[string]int64, len(f.counts[pollID]))
	for optionID, count := range f.counts[pollID] {
		updated[optionID] = count
	}
	return updated, nil
}

func (f *fakeVoteCounts) RollbackVote(_ context.Context, pollID, voterKey string, optionIDs []string) error {
	if !f.voters[pollID][voterKey] {
		return nil
	}
	delete(f.voters[pollID], voterKey)
	for _, optionID := range optionIDs {
		f.counts[pollID][optionID]--
	}
	return nil
}

func (f *fakeVoteCounts) Publish(_ context.Context, pollID string, payload []byte) error {
	if f.publishErr != nil {
		return f.publishErr
	}
	f.published[pollID] = append([]byte(nil), payload...)
	return nil
}

func (f *fakeVoteCounts) ViewerCount(_ context.Context, pollID string) (int64, error) {
	return f.viewerCounts[pollID], nil
}

type fakeVoteLimiter struct {
	allowed bool
	err     error
	keys    []string
}

func (f *fakeVoteLimiter) Allow(_ context.Context, key string, _ int64, _ time.Duration) (bool, error) {
	f.keys = append(f.keys, key)
	if f.err != nil {
		return false, f.err
	}
	return f.allowed, nil
}

func newVoteTestService() (*VoteService, *fakePollStore, *fakeVoteCounts, *fakeVoteStore, *fakeVoteLimiter) {
	polls := newFakePollStore()
	counts := newFakeVoteCounts()
	votes := &fakeVoteStore{}
	limiter := &fakeVoteLimiter{allowed: true}
	return NewVoteService(polls, counts, votes, limiter), polls, counts, votes, limiter
}

func seedVotePoll(polls *fakePollStore, allowMultiple bool, expiresAt *time.Time) *models.Poll {
	poll := &models.Poll{
		ID:        bson.NewObjectID(),
		CreatorID: bson.NewObjectID(),
		Question:  "Pick one",
		Options: []models.PollOption{
			{ID: bson.NewObjectID(), Text: "Go"},
			{ID: bson.NewObjectID(), Text: "Rust"},
			{ID: bson.NewObjectID(), Text: "TypeScript"},
		},
		AllowMultiple: allowMultiple,
		ExpiresAt:     expiresAt,
		CreatedAt:     time.Now().UTC(),
	}
	polls.polls[poll.ID] = poll
	return poll
}

func TestVoteCountsPersistsAndPublishes(t *testing.T) {
	service, polls, counts, votes, limiter := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	optionID := poll.Options[1].ID.Hex()

	result, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{optionID},
		ClientIP:  "203.0.113.9",
		VoterID:   "browser-1",
	})
	if err != nil {
		t.Fatalf("Vote() error = %v", err)
	}

	if result.PollID != poll.ID.Hex() {
		t.Errorf("PollID = %q, want %q", result.PollID, poll.ID.Hex())
	}
	if result.TotalVotes != 1 {
		t.Errorf("TotalVotes = %d, want 1", result.TotalVotes)
	}
	if result.Counts[optionID] != 1 {
		t.Errorf("selected count = %d, want 1", result.Counts[optionID])
	}
	if len(result.Counts) != len(poll.Options) {
		t.Errorf("counts length = %d, want %d", len(result.Counts), len(poll.Options))
	}

	if len(votes.votes) != 1 {
		t.Fatalf("persisted votes = %d, want 1", len(votes.votes))
	}
	persisted := votes.votes[0]
	if persisted.PollID != poll.ID {
		t.Errorf("persisted poll ID = %v, want %v", persisted.PollID, poll.ID)
	}
	if !strings.HasPrefix(persisted.VoterKey, "anon:") {
		t.Errorf("VoterKey = %q, want anon: prefix", persisted.VoterKey)
	}
	if strings.Contains(persisted.VoterKey, "203.0.113.9") {
		t.Error("VoterKey contains the raw IP")
	}
	if len(persisted.OptionIDs) != 1 || persisted.OptionIDs[0].Hex() != optionID {
		t.Errorf("persisted option IDs = %v, want [%s]", persisted.OptionIDs, optionID)
	}

	if len(limiter.keys) != 1 || limiter.keys[0] != "vote:203.0.113.9" {
		t.Errorf("rate limit keys = %v, want [vote:203.0.113.9]", limiter.keys)
	}

	payload, exists := counts.published[poll.ID.Hex()]
	if !exists {
		t.Fatal("no realtime update was published")
	}
	var update struct {
		PollID     string           `json:"pollId"`
		Counts     map[string]int64 `json:"counts"`
		TotalVotes int64            `json:"totalVotes"`
	}
	if err := json.Unmarshal(payload, &update); err != nil {
		t.Fatalf("decode published update: %v", err)
	}
	if update.PollID != poll.ID.Hex() || update.TotalVotes != 1 || update.Counts[optionID] != 1 {
		t.Errorf("published update = %+v, want poll %s with 1 vote for %s", update, poll.ID.Hex(), optionID)
	}
}

func TestVoteAuthenticatedUsesUserKey(t *testing.T) {
	service, polls, _, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	userID := bson.NewObjectID()

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{poll.Options[0].ID.Hex()},
		UserID:    userID.Hex(),
		ClientIP:  "198.51.100.4",
	})
	if err != nil {
		t.Fatalf("Vote() error = %v", err)
	}

	if len(votes.votes) != 1 {
		t.Fatalf("persisted votes = %d, want 1", len(votes.votes))
	}
	if votes.votes[0].VoterKey != "user:"+userID.Hex() {
		t.Errorf("VoterKey = %q, want user:%s", votes.votes[0].VoterKey, userID.Hex())
	}
}

func TestVoteRejectsDuplicateVoter(t *testing.T) {
	service, polls, counts, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	input := VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{poll.Options[0].ID.Hex()},
		ClientIP:  "203.0.113.10",
		VoterID:   "same-browser",
	}

	if _, err := service.Vote(context.Background(), input); err != nil {
		t.Fatalf("first Vote() error = %v", err)
	}
	if _, err := service.Vote(context.Background(), input); !errors.Is(err, ErrAlreadyVoted) {
		t.Fatalf("second Vote() error = %v, want ErrAlreadyVoted", err)
	}

	if len(votes.votes) != 1 {
		t.Errorf("persisted votes = %d, want 1", len(votes.votes))
	}
	if counts.counts[poll.ID.Hex()][poll.Options[0].ID.Hex()] != 1 {
		t.Errorf("count = %d, want 1", counts.counts[poll.ID.Hex()][poll.Options[0].ID.Hex()])
	}
}

func TestVoteValidation(t *testing.T) {
	closedPollSetup := func(polls *fakePollStore) *models.Poll {
		poll := seedVotePoll(polls, false, nil)
		poll.IsClosed = true
		return poll
	}
	expired := time.Now().UTC().Add(-time.Minute)
	expiredPollSetup := func(polls *fakePollStore) *models.Poll {
		return seedVotePoll(polls, false, &expired)
	}

	tests := []struct {
		name    string
		setup   func(*fakePollStore) *models.Poll
		options func(*models.Poll) []string
		wantErr error
		field   string
	}{
		{
			name:    "closed poll",
			setup:   closedPollSetup,
			options: func(p *models.Poll) []string { return []string{p.Options[0].ID.Hex()} },
			wantErr: ErrPollClosed,
		},
		{
			name:    "expired poll",
			setup:   expiredPollSetup,
			options: func(p *models.Poll) []string { return []string{p.Options[0].ID.Hex()} },
			wantErr: ErrPollExpired,
		},
		{
			name:    "no options",
			setup:   func(p *fakePollStore) *models.Poll { return seedVotePoll(p, false, nil) },
			options: func(*models.Poll) []string { return nil },
			field:   "optionIds",
		},
		{
			name:    "multiple options not allowed",
			setup:   func(p *fakePollStore) *models.Poll { return seedVotePoll(p, false, nil) },
			options: func(p *models.Poll) []string { return []string{p.Options[0].ID.Hex(), p.Options[1].ID.Hex()} },
			field:   "optionIds",
		},
		{
			name:    "option not on poll",
			setup:   func(p *fakePollStore) *models.Poll { return seedVotePoll(p, false, nil) },
			options: func(*models.Poll) []string { return []string{bson.NewObjectID().Hex()} },
			field:   "optionIds",
		},
		{
			name:    "duplicate option",
			setup:   func(p *fakePollStore) *models.Poll { return seedVotePoll(p, true, nil) },
			options: func(p *models.Poll) []string { return []string{p.Options[0].ID.Hex(), p.Options[0].ID.Hex()} },
			field:   "optionIds",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, polls, counts, votes, _ := newVoteTestService()
			poll := test.setup(polls)

			_, err := service.Vote(context.Background(), VoteInput{
				PollID:    poll.ID.Hex(),
				OptionIDs: test.options(poll),
				ClientIP:  "203.0.113.11",
				VoterID:   "browser",
			})

			if test.field != "" {
				var validationError *ValidationError
				if !errors.As(err, &validationError) {
					t.Fatalf("Vote() error = %v, want *ValidationError", err)
				}
				if validationError.Fields[test.field] == "" {
					t.Errorf("missing validation message for %q: %v", test.field, validationError.Fields)
				}
				return
			}

			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Vote() error = %v, want %v", err, test.wantErr)
			}
			if len(votes.votes) != 0 || len(counts.voters[poll.ID.Hex()]) != 0 {
				t.Error("invalid vote changed persisted state")
			}
		})
	}
}

func TestVoteMissingPollAndBadIDs(t *testing.T) {
	service, _, _, _, _ := newVoteTestService()

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    bson.NewObjectID().Hex(),
		OptionIDs: []string{bson.NewObjectID().Hex()},
		ClientIP:  "203.0.113.12",
		VoterID:   "browser",
	})
	if !errors.Is(err, models.ErrPollNotFound) {
		t.Errorf("missing poll error = %v, want ErrPollNotFound", err)
	}

	_, err = service.Vote(context.Background(), VoteInput{
		PollID:    "not-an-object-id",
		OptionIDs: []string{"whatever"},
		ClientIP:  "203.0.113.12",
		VoterID:   "browser",
	})
	if !errors.Is(err, ErrInvalidPollID) {
		t.Errorf("bad poll ID error = %v, want ErrInvalidPollID", err)
	}
}

func TestVoteRateLimited(t *testing.T) {
	service, polls, counts, votes, limiter := newVoteTestService()
	limiter.allowed = false
	poll := seedVotePoll(polls, false, nil)

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{poll.Options[0].ID.Hex()},
		ClientIP:  "203.0.113.13",
		VoterID:   "browser",
	})
	if !errors.Is(err, ErrVoteRateLimited) {
		t.Fatalf("Vote() error = %v, want ErrVoteRateLimited", err)
	}
	if len(votes.votes) != 0 || len(counts.voters) != 0 {
		t.Error("rate-limited vote changed state")
	}
}

func TestVoteRollsBackWhenPersistFails(t *testing.T) {
	service, polls, counts, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	votes.err = errors.New("mongo unavailable")
	optionID := poll.Options[0].ID.Hex()

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{optionID},
		ClientIP:  "203.0.113.14",
		VoterID:   "browser",
	})
	if err == nil {
		t.Fatal("Vote() error = nil, want persistence failure")
	}

	if len(counts.voters[poll.ID.Hex()]) != 0 {
		t.Errorf("voter claim remains after rollback: %v", counts.voters[poll.ID.Hex()])
	}
	if count := counts.counts[poll.ID.Hex()][optionID]; count != 0 {
		t.Errorf("count = %d after rollback, want 0", count)
	}
	if len(counts.published) != 0 {
		t.Error("failed vote published a realtime update")
	}
}

func TestVoteRollbackOnDuplicatePersistedVote(t *testing.T) {
	service, polls, counts, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	votes.err = models.ErrVoteExists
	optionID := poll.Options[0].ID.Hex()

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{optionID},
		ClientIP:  "203.0.113.15",
		VoterID:   "browser",
	})
	if !errors.Is(err, ErrAlreadyVoted) {
		t.Fatalf("Vote() error = %v, want ErrAlreadyVoted", err)
	}
	if len(counts.voters[poll.ID.Hex()]) != 0 {
		t.Error("voter claim remains after duplicate rollback")
	}
	if count := counts.counts[poll.ID.Hex()][optionID]; count != 0 {
		t.Errorf("count = %d after duplicate rollback, want 0", count)
	}
}

func TestVoteReleasesClaimWhenIncrementFails(t *testing.T) {
	service, polls, counts, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, false, nil)
	counts.incrementErr = errors.New("redis unavailable")

	_, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: []string{poll.Options[0].ID.Hex()},
		ClientIP:  "203.0.113.16",
		VoterID:   "browser",
	})
	if err == nil {
		t.Fatal("Vote() error = nil, want increment failure")
	}
	if len(counts.voters[poll.ID.Hex()]) != 0 {
		t.Error("voter claim remains after increment failure")
	}
	if len(votes.votes) != 0 {
		t.Error("vote was persisted despite increment failure")
	}
}

func TestBuildVoterKeyHashesIPAndVoterID(t *testing.T) {
	first, err := buildVoterKey("", "203.0.113.20", "browser")
	if err != nil {
		t.Fatalf("buildVoterKey() error = %v", err)
	}
	if !strings.HasPrefix(first, "anon:") {
		t.Errorf("key = %q, want anon: prefix", first)
	}
	if strings.Contains(first, "203.0.113.20") || strings.Contains(first, "browser") {
		t.Error("key contains raw identity inputs")
	}

	otherVoter, _ := buildVoterKey("", "203.0.113.20", "another-browser")
	otherIP, _ := buildVoterKey("", "203.0.113.21", "browser")
	if first == otherVoter || first == otherIP {
		t.Error("voter key did not change with voter ID or IP")
	}

	userID := bson.NewObjectID()
	authenticated, err := buildVoterKey(userID.Hex(), "203.0.113.20", "browser")
	if err != nil {
		t.Fatalf("buildVoterKey() error = %v", err)
	}
	if authenticated != "user:"+userID.Hex() {
		t.Errorf("authenticated key = %q, want user:%s", authenticated, userID.Hex())
	}

	if _, err := buildVoterKey("not-an-object-id", "203.0.113.20", "browser"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("invalid user ID error = %v, want ErrInvalidUserID", err)
	}
	if _, err := buildVoterKey("", "203.0.113.20", ""); !errors.Is(err, ErrInvalidVoterID) {
		t.Errorf("missing voter ID error = %v, want ErrInvalidVoterID", err)
	}
}

func TestVoteAllowMultiple(t *testing.T) {
	service, polls, _, votes, _ := newVoteTestService()
	poll := seedVotePoll(polls, true, nil)
	options := []string{poll.Options[0].ID.Hex(), poll.Options[2].ID.Hex()}

	result, err := service.Vote(context.Background(), VoteInput{
		PollID:    poll.ID.Hex(),
		OptionIDs: options,
		ClientIP:  "203.0.113.17",
		VoterID:   "browser",
	})
	if err != nil {
		t.Fatalf("Vote() error = %v", err)
	}
	if result.TotalVotes != 2 {
		t.Errorf("TotalVotes = %d, want 2", result.TotalVotes)
	}
	if result.Counts[options[0]] != 1 || result.Counts[options[1]] != 1 {
		t.Errorf("counts = %v, want one vote per selected option", result.Counts)
	}
	if len(votes.votes[0].OptionIDs) != 2 {
		t.Errorf("persisted option count = %d, want 2", len(votes.votes[0].OptionIDs))
	}
}
