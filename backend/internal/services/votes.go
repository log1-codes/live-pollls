package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/models"
)

const (
	// voteRateLimit is the number of vote requests allowed per client IP in a
	// fixed window.
	voteRateLimit  int64 = 20
	voteRateWindow       = time.Minute

	maxVoterIDLength = 128
)

var (
	// ErrPollClosed indicates that voting is disabled because the creator
	// closed the poll.
	ErrPollClosed = errors.New("poll is closed")

	// ErrPollExpired indicates that the poll's expiresAt has passed.
	ErrPollExpired = errors.New("poll has expired")

	// ErrAlreadyVoted indicates that this voter already voted in the poll.
	ErrAlreadyVoted = errors.New("already voted")

	// ErrVoteRateLimited indicates that the client exceeded the vote rate limit.
	ErrVoteRateLimited = errors.New("vote rate limit exceeded")

	// ErrInvalidVoterID indicates a missing or malformed anonymous voter ID.
	ErrInvalidVoterID = errors.New("invalid voter id")
)

// VoteStore persists votes.
type VoteStore interface {
	Create(ctx context.Context, vote *models.Vote) error
}

// VoteCountStore manages the Redis state involved in casting a vote.
type VoteCountStore interface {
	ClaimVoter(ctx context.Context, pollID, voterKey string) (bool, error)
	ReleaseVoter(ctx context.Context, pollID, voterKey string) error
	IncrementOptions(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error)
	RollbackVote(ctx context.Context, pollID, voterKey string, optionIDs []string) error
	Publish(ctx context.Context, pollID string, payload []byte) error
	ViewerCount(ctx context.Context, pollID string) (int64, error)
}

// VoteRateLimiter limits how many votes a client may attempt.
type VoteRateLimiter interface {
	Allow(ctx context.Context, key string, limit int64, window time.Duration) (bool, error)
}

// VoteService implements vote validation, deduplication, and persistence.
type VoteService struct {
	polls   PollStore
	counts  VoteCountStore
	votes   VoteStore
	limiter VoteRateLimiter
}

// NewVoteService creates a VoteService.
func NewVoteService(polls PollStore, counts VoteCountStore, votes VoteStore, limiter VoteRateLimiter) *VoteService {
	return &VoteService{
		polls:   polls,
		counts:  counts,
		votes:   votes,
		limiter: limiter,
	}
}

// VoteInput is one vote request. UserID is set only when a valid token was
// supplied; otherwise the anonymous identity is derived from ClientIP and
// VoterID.
type VoteInput struct {
	PollID    string
	OptionIDs []string
	UserID    string
	ClientIP  string
	VoterID   string
}

// VoteResult is the poll's updated state after a successful vote.
type VoteResult struct {
	PollID     string
	Counts     map[string]int64
	TotalVotes int64
}

// voteUpdate is the realtime payload published to poll:{id}.
type voteUpdate struct {
	Type       string           `json:"type"`
	PollID     string           `json:"pollId"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"totalVotes"`
	Viewers    int64            `json:"viewers"`
}

// Vote validates a vote, claims the voter in Redis, increments the counts,
// persists the vote, and publishes the updated totals.
func (s *VoteService) Vote(ctx context.Context, input VoteInput) (*VoteResult, error) {
	clientIP := strings.TrimSpace(input.ClientIP)
	if clientIP == "" {
		clientIP = "unknown"
	}

	allowed, err := s.limiter.Allow(ctx, "vote:"+clientIP, voteRateLimit, voteRateWindow)
	if err != nil {
		return nil, fmt.Errorf("rate limit vote: %w", err)
	}
	if !allowed {
		return nil, ErrVoteRateLimited
	}

	voterKey, err := buildVoterKey(input.UserID, clientIP, input.VoterID)
	if err != nil {
		return nil, err
	}

	id, err := parsePollID(input.PollID)
	if err != nil {
		return nil, err
	}

	poll, err := s.polls.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if poll.IsClosed {
		return nil, ErrPollClosed
	}
	if poll.ExpiresAt != nil && !time.Now().UTC().Before(*poll.ExpiresAt) {
		return nil, ErrPollExpired
	}

	optionIDs, err := validateVoteOptions(poll, input.OptionIDs)
	if err != nil {
		return nil, err
	}

	claimed, err := s.counts.ClaimVoter(ctx, poll.ID.Hex(), voterKey)
	if err != nil {
		return nil, fmt.Errorf("claim voter: %w", err)
	}
	if !claimed {
		return nil, ErrAlreadyVoted
	}

	updatedCounts, err := s.counts.IncrementOptions(ctx, poll.ID.Hex(), optionIDs)
	if err != nil {
		// The increments may not have been applied, so only release the claim.
		if releaseErr := s.counts.ReleaseVoter(ctx, poll.ID.Hex(), voterKey); releaseErr != nil {
			log.Printf("votes: release voter after count failure: %v", releaseErr)
		}
		return nil, fmt.Errorf("increment vote counts: %w", err)
	}

	objectIDs := make([]bson.ObjectID, 0, len(optionIDs))
	for _, optionID := range optionIDs {
		objectID, parseErr := bson.ObjectIDFromHex(optionID)
		if parseErr != nil {
			// Unreachable after validateVoteOptions, but keep the invariant
			// explicit rather than silently dropping an option.
			if rollbackErr := s.counts.RollbackVote(ctx, poll.ID.Hex(), voterKey, optionIDs); rollbackErr != nil {
				log.Printf("votes: rollback after option parse failure: %v", rollbackErr)
			}
			return nil, fmt.Errorf("parse option id: %w", parseErr)
		}
		objectIDs = append(objectIDs, objectID)
	}

	vote := &models.Vote{
		ID:        bson.NewObjectID(),
		PollID:    poll.ID,
		VoterKey:  voterKey,
		OptionIDs: objectIDs,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.votes.Create(ctx, vote); err != nil {
		// The vote was counted in Redis, so undo both the counts and the claim.
		if rollbackErr := s.counts.RollbackVote(ctx, poll.ID.Hex(), voterKey, optionIDs); rollbackErr != nil {
			log.Printf("votes: rollback after persist failure: %v", rollbackErr)
		}
		if errors.Is(err, models.ErrVoteExists) {
			return nil, ErrAlreadyVoted
		}
		return nil, fmt.Errorf("persist vote: %w", err)
	}

	counts := make(map[string]int64, len(poll.Options))
	var totalVotes int64
	for _, option := range poll.Options {
		count := updatedCounts[option.ID.Hex()]
		counts[option.ID.Hex()] = count
		totalVotes += count
	}

	result := &VoteResult{
		PollID:     poll.ID.Hex(),
		Counts:     counts,
		TotalVotes: totalVotes,
	}

	// Realtime delivery is best effort: the vote is already durable, so a
	// publish failure must not make the client retry and hit "already voted".
	viewers, err := s.counts.ViewerCount(ctx, result.PollID)
	if err != nil {
		log.Printf("votes: read viewer count: %v", err)
		viewers = 0
	}
	payload, err := json.Marshal(voteUpdate{
		Type:       "counts",
		PollID:     result.PollID,
		Counts:     result.Counts,
		TotalVotes: result.TotalVotes,
		Viewers:    viewers,
	})
	if err != nil {
		log.Printf("votes: encode realtime update: %v", err)
		return result, nil
	}
	if err := s.counts.Publish(ctx, result.PollID, payload); err != nil {
		log.Printf("votes: publish realtime update: %v", err)
	}

	return result, nil
}

// buildVoterKey returns the durable identity used for duplicate-vote
// prevention. Authenticated users use their user ID; anonymous voters use a
// one-way hash of client IP and voter ID so raw IPs are never stored.
func buildVoterKey(userID, clientIP, voterID string) (string, error) {
	userID = strings.TrimSpace(userID)
	if userID != "" {
		if _, err := bson.ObjectIDFromHex(userID); err != nil {
			return "", ErrInvalidUserID
		}
		return "user:" + userID, nil
	}

	voterID = strings.TrimSpace(voterID)
	if voterID == "" || len(voterID) > maxVoterIDLength {
		return "", ErrInvalidVoterID
	}

	sum := sha256.Sum256([]byte(clientIP + "|" + voterID))
	return "anon:" + hex.EncodeToString(sum[:]), nil
}

// validateVoteOptions returns the selected option IDs after checking that they
// exist on the poll, are unique, and match the poll's multiple-choice setting.
func validateVoteOptions(poll *models.Poll, rawOptionIDs []string) ([]string, error) {
	fields := make(map[string]string)

	if len(rawOptionIDs) == 0 {
		fields["optionIds"] = "select at least one option"
		return nil, &ValidationError{Fields: fields}
	}
	if !poll.AllowMultiple && len(rawOptionIDs) != 1 {
		fields["optionIds"] = "only one option may be selected"
		return nil, &ValidationError{Fields: fields}
	}
	if len(rawOptionIDs) > len(poll.Options) {
		fields["optionIds"] = "selected too many options"
		return nil, &ValidationError{Fields: fields}
	}

	valid := make(map[string]struct{}, len(poll.Options))
	for _, option := range poll.Options {
		valid[option.ID.Hex()] = struct{}{}
	}

	seen := make(map[string]struct{}, len(rawOptionIDs))
	selected := make([]string, 0, len(rawOptionIDs))
	for _, rawOptionID := range rawOptionIDs {
		optionID := strings.TrimSpace(rawOptionID)
		if _, exists := valid[optionID]; !exists {
			fields["optionIds"] = "options must belong to the poll"
			return nil, &ValidationError{Fields: fields}
		}
		if _, duplicate := seen[optionID]; duplicate {
			fields["optionIds"] = "options must be unique"
			return nil, &ValidationError{Fields: fields}
		}
		seen[optionID] = struct{}{}
		selected = append(selected, optionID)
	}

	return selected, nil
}
