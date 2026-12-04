package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

const pollCountsKeyFormat = "poll:%s:counts"

// PollCountStore reads and writes live poll counts in Redis.
type PollCountStore struct {
	client *redis.Client
}

// NewPollCountStore creates a store backed by the given Redis client.
func NewPollCountStore(client *redis.Client) *PollCountStore {
	return &PollCountStore{client: client}
}

func pollCountsKey(pollID string) string {
	return fmt.Sprintf(pollCountsKeyFormat, pollID)
}

// Initialize creates the counts hash with a zero for every option.
func (s *PollCountStore) Initialize(ctx context.Context, pollID string, optionIDs []string) error {
	if len(optionIDs) == 0 {
		return nil
	}

	values := make(map[string]any, len(optionIDs))
	for _, optionID := range optionIDs {
		values[optionID] = 0
	}

	if err := s.client.HSet(ctx, pollCountsKey(pollID), values).Err(); err != nil {
		return fmt.Errorf("initialize poll counts: %w", err)
	}
	return nil
}

// Counts returns the stored counts for a poll.
func (s *PollCountStore) Counts(ctx context.Context, pollID string) (map[string]int64, error) {
	values, err := s.client.HGetAll(ctx, pollCountsKey(pollID)).Result()
	if err != nil {
		return nil, fmt.Errorf("read poll counts: %w", err)
	}
	return parseCounts(values)
}

// Totals returns the total vote count for each poll ID.
func (s *PollCountStore) Totals(ctx context.Context, pollIDs []string) (map[string]int64, error) {
	totals := make(map[string]int64, len(pollIDs))
	if len(pollIDs) == 0 {
		return totals, nil
	}

	pipeline := s.client.Pipeline()
	commands := make(map[string]*redis.MapStringStringCmd, len(pollIDs))
	for _, pollID := range pollIDs {
		commands[pollID] = pipeline.HGetAll(ctx, pollCountsKey(pollID))
	}

	if _, err := pipeline.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("read poll totals: %w", err)
	}

	for pollID, command := range commands {
		values, err := command.Result()
		if err != nil {
			return nil, fmt.Errorf("read counts for poll %s: %w", pollID, err)
		}
		counts, err := parseCounts(values)
		if err != nil {
			return nil, fmt.Errorf("parse counts for poll %s: %w", pollID, err)
		}

		var total int64
		for _, count := range counts {
			total += count
		}
		totals[pollID] = total
	}

	return totals, nil
}

// Delete removes a poll's Redis keys.
func (s *PollCountStore) Delete(ctx context.Context, pollID string) error {
	if err := s.client.Del(ctx, pollCountsKey(pollID)).Err(); err != nil {
		return fmt.Errorf("delete poll counts: %w", err)
	}
	return nil
}

func parseCounts(values map[string]string) (map[string]int64, error) {
	counts := make(map[string]int64, len(values))
	for optionID, value := range values {
		count, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse count for option %s: %w", optionID, err)
		}
		counts[optionID] = count
	}
	return counts, nil
}
