package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"

	"live-poll/backend/internal/models"
)

const (
	minQuestionLength = 3
	maxQuestionLength = 200
	minOptions        = 2
	maxOptions        = 10
	minOptionLength   = 1
	maxOptionLength   = 100
)

var (
	// ErrInvalidPollID indicates a malformed MongoDB ObjectID.
	ErrInvalidPollID = errors.New("invalid poll id")

	// ErrInvalidUserID indicates a malformed authenticated user ID.
	ErrInvalidUserID = errors.New("invalid user id")

	// ErrNotPollOwner indicates that the authenticated user does not own the poll.
	ErrNotPollOwner = errors.New("not poll owner")
)

// PollStore is the persistence behavior required by PollService.
type PollStore interface {
	Create(ctx context.Context, poll *models.Poll) error
	FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error)
	ListByCreator(ctx context.Context, creatorID bson.ObjectID) ([]*models.Poll, error)
	SetClosed(ctx context.Context, id bson.ObjectID, closed bool) error
	Delete(ctx context.Context, id bson.ObjectID) error
}

// PollCountStore manages the live counts kept in Redis.
type PollCountStore interface {
	Initialize(ctx context.Context, pollID string, optionIDs []string) error
	Counts(ctx context.Context, pollID string) (map[string]int64, error)
	Totals(ctx context.Context, pollIDs []string) (map[string]int64, error)
	Delete(ctx context.Context, pollID string) error
}

// PollService implements poll lifecycle rules.
type PollService struct {
	polls  PollStore
	counts PollCountStore
}

// NewPollService creates a PollService.
func NewPollService(polls PollStore, counts PollCountStore) *PollService {
	return &PollService{polls: polls, counts: counts}
}

// CreatePollInput is the data required to create a poll.
type CreatePollInput struct {
	Question      string
	Options       []string
	AllowMultiple bool
	ExpiresAt     *time.Time
}

// PollWithVotes is a poll and its total vote count.
type PollWithVotes struct {
	Poll       *models.Poll
	TotalVotes int64
}

// PollWithCounts is a poll and its per-option counts.
type PollWithCounts struct {
	Poll   *models.Poll
	Counts map[string]int64
}

// Create validates and stores a poll, then initializes its Redis counts.
func (s *PollService) Create(ctx context.Context, creatorID string, input CreatePollInput) (*models.Poll, error) {
	creator, err := bson.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, ErrInvalidUserID
	}

	question := strings.TrimSpace(input.Question)
	fields := make(map[string]string)

	if length := utf8.RuneCountInString(question); length < minQuestionLength || length > maxQuestionLength {
		fields["question"] = "question must be between 3 and 200 characters"
	}

	options := make([]models.PollOption, 0, len(input.Options))
	if len(input.Options) < minOptions || len(input.Options) > maxOptions {
		fields["options"] = "must provide between 2 and 10 options"
	} else {
		seen := make(map[string]struct{}, len(input.Options))
		for _, rawOption := range input.Options {
			text := strings.TrimSpace(rawOption)

			if length := utf8.RuneCountInString(text); length < minOptionLength || length > maxOptionLength {
				fields["options"] = "each option must be between 1 and 100 characters"
				continue
			}
			if _, exists := seen[text]; exists {
				fields["options"] = "options must be unique"
				continue
			}

			seen[text] = struct{}{}
			options = append(options, models.PollOption{
				ID:   bson.NewObjectID(),
				Text: text,
			})
		}
	}

	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}

	expiresAt := input.ExpiresAt
	if expiresAt != nil {
		utc := expiresAt.UTC()
		expiresAt = &utc
	}

	poll := &models.Poll{
		ID:            bson.NewObjectID(),
		CreatorID:     creator,
		Question:      question,
		Options:       options,
		AllowMultiple: input.AllowMultiple,
		IsClosed:      false,
		ExpiresAt:     expiresAt,
		CreatedAt:     time.Now().UTC(),
	}

	if err := s.polls.Create(ctx, poll); err != nil {
		return nil, fmt.Errorf("create poll: %w", err)
	}

	optionIDs := make([]string, 0, len(poll.Options))
	for _, option := range poll.Options {
		optionIDs = append(optionIDs, option.ID.Hex())
	}
	if err := s.counts.Initialize(ctx, poll.ID.Hex(), optionIDs); err != nil {
		// Best effort cleanup so a poll is never persisted without its counts.
		if deleteErr := s.polls.Delete(ctx, poll.ID); deleteErr != nil {
			return nil, fmt.Errorf("initialize poll counts: %w (cleanup failed: %v)", err, deleteErr)
		}
		return nil, fmt.Errorf("initialize poll counts: %w", err)
	}

	return poll, nil
}

// ListMine returns a creator's polls with total vote counts.
func (s *PollService) ListMine(ctx context.Context, creatorID string) ([]PollWithVotes, error) {
	creator, err := bson.ObjectIDFromHex(creatorID)
	if err != nil {
		return nil, ErrInvalidUserID
	}

	polls, err := s.polls.ListByCreator(ctx, creator)
	if err != nil {
		return nil, err
	}

	pollIDs := make([]string, 0, len(polls))
	for _, poll := range polls {
		pollIDs = append(pollIDs, poll.ID.Hex())
	}

	totals, err := s.counts.Totals(ctx, pollIDs)
	if err != nil {
		return nil, err
	}

	results := make([]PollWithVotes, 0, len(polls))
	for _, poll := range polls {
		results = append(results, PollWithVotes{
			Poll:       poll,
			TotalVotes: totals[poll.ID.Hex()],
		})
	}
	return results, nil
}

// Get returns a poll and its current per-option counts.
func (s *PollService) Get(ctx context.Context, pollID string) (*PollWithCounts, error) {
	id, err := parsePollID(pollID)
	if err != nil {
		return nil, err
	}

	poll, err := s.polls.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	storedCounts, err := s.counts.Counts(ctx, poll.ID.Hex())
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int64, len(poll.Options))
	for _, option := range poll.Options {
		counts[option.ID.Hex()] = storedCounts[option.ID.Hex()]
	}

	return &PollWithCounts{Poll: poll, Counts: counts}, nil
}

// Close marks an owned poll as closed.
func (s *PollService) Close(ctx context.Context, userID, pollID string) (*models.Poll, error) {
	user, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}

	id, err := parsePollID(pollID)
	if err != nil {
		return nil, err
	}

	poll, err := s.polls.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if poll.CreatorID != user {
		return nil, ErrNotPollOwner
	}

	if !poll.IsClosed {
		if err := s.polls.SetClosed(ctx, id, true); err != nil {
			return nil, err
		}
		poll.IsClosed = true
	}

	return poll, nil
}

// Delete removes an owned poll and its Redis counts.
func (s *PollService) Delete(ctx context.Context, userID, pollID string) error {
	user, err := parseUserID(userID)
	if err != nil {
		return err
	}

	id, err := parsePollID(pollID)
	if err != nil {
		return err
	}

	poll, err := s.polls.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if poll.CreatorID != user {
		return ErrNotPollOwner
	}

	if err := s.polls.Delete(ctx, id); err != nil {
		return err
	}
	if err := s.counts.Delete(ctx, poll.ID.Hex()); err != nil {
		return fmt.Errorf("delete poll counts: %w", err)
	}
	return nil
}

func parsePollID(pollID string) (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(pollID)
	if err != nil {
		return bson.NilObjectID, ErrInvalidPollID
	}
	return id, nil
}

func parseUserID(userID string) (bson.ObjectID, error) {
	id, err := bson.ObjectIDFromHex(userID)
	if err != nil {
		return bson.NilObjectID, ErrInvalidUserID
	}
	return id, nil
}
