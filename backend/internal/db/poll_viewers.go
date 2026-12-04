package db

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const pollViewersKeyFormat = "poll:%s:viewers"

// PollViewerStore tracks live viewer counts in Redis. Counts are shared across
// instances, so every server sees the same "N watching" value.
type PollViewerStore struct {
	client *redis.Client
}

func NewPollViewerStore(client *redis.Client) *PollViewerStore {
	return &PollViewerStore{client: client}
}

func pollViewersKey(pollID string) string {
	return fmt.Sprintf(pollViewersKeyFormat, pollID)
}

// Join increments the viewer count and returns the new total.
func (s *PollViewerStore) Join(ctx context.Context, pollID string) (int64, error) {
	count, err := s.client.Incr(ctx, pollViewersKey(pollID)).Result()
	if err != nil {
		return 0, fmt.Errorf("increment poll viewers: %w", err)
	}
	if count < 0 {
		// Defensive: a previous negative value should not poison the counter.
		_ = s.client.Set(ctx, pollViewersKey(pollID), 0, 0).Err()
		return 0, nil
	}
	return count, nil
}

// Leave decrements the viewer count and returns the new total. The count is
// clamped at zero to tolerate missed joins after a restart.
func (s *PollViewerStore) Leave(ctx context.Context, pollID string) (int64, error) {
	count, err := s.client.Decr(ctx, pollViewersKey(pollID)).Result()
	if err != nil {
		return 0, fmt.Errorf("decrement poll viewers: %w", err)
	}
	if count < 0 {
		if err := s.client.Set(ctx, pollViewersKey(pollID), 0, 0).Err(); err != nil {
			return 0, fmt.Errorf("clamp poll viewers: %w", err)
		}
		return 0, nil
	}
	return count, nil
}

// Count returns the current viewer count.
func (s *PollViewerStore) Count(ctx context.Context, pollID string) (int64, error) {
	count, err := s.client.Get(ctx, pollViewersKey(pollID)).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read poll viewers: %w", err)
	}
	if count < 0 {
		return 0, nil
	}
	return count, nil
}
