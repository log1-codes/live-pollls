package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/redis/go-redis/v9"
)

const (
	pollCountsKeyFormat = "poll:%s:counts"
	pollVotersKeyFormat = "poll:%s:voters"
	pollChannelFormat   = "poll:%s"
	pollViewersKeyFmt   = "poll:%s:viewers"
)

// rollbackVoteScript removes a voter and undoes its option increments only when
// the voter was still claimed. The SREM guard makes rollback idempotent so a
// retried cleanup cannot decrement counts twice.
var rollbackVoteScript = redis.NewScript(`
local removed = redis.call('SREM', KEYS[1], ARGV[1])
if removed == 0 then
  return 0
end
for i = 2, #ARGV do
  redis.call('HINCRBY', KEYS[2], ARGV[i], -1)
end
return 1
`)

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

func pollVotersKey(pollID string) string {
	return fmt.Sprintf(pollVotersKeyFormat, pollID)
}

// PollChannel returns the Redis pub/sub channel for a poll.
func PollChannel(pollID string) string {
	return fmt.Sprintf(pollChannelFormat, pollID)
}

func pollChannel(pollID string) string {
	return PollChannel(pollID)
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

// ClaimVoter atomically records a voter in the poll's voters set. It returns
// false when the voter was already a member, which is how duplicate votes are
// rejected under concurrency.
func (s *PollCountStore) ClaimVoter(ctx context.Context, pollID, voterKey string) (bool, error) {
	added, err := s.client.SAdd(ctx, pollVotersKey(pollID), voterKey).Result()
	if err != nil {
		return false, fmt.Errorf("claim poll voter: %w", err)
	}
	return added == 1, nil
}

// ReleaseVoter removes a voter claim without touching counts. It is used when
// increments failed and may not have been applied.
func (s *PollCountStore) ReleaseVoter(ctx context.Context, pollID, voterKey string) error {
	if err := s.client.SRem(ctx, pollVotersKey(pollID), voterKey).Err(); err != nil {
		return fmt.Errorf("release poll voter: %w", err)
	}
	return nil
}

// IncrementOptions adds one to each option's count and returns the poll's full
// updated counts. The increments and the read share one MULTI/EXEC transaction,
// so the returned counts are never stale and a failure cannot leave the caller
// unsure whether the increments were applied.
func (s *PollCountStore) IncrementOptions(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error) {
	countsKey := pollCountsKey(pollID)

	var read *redis.MapStringStringCmd
	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, optionID := range optionIDs {
			pipe.HIncrBy(ctx, countsKey, optionID, 1)
		}
		read = pipe.HGetAll(ctx, countsKey)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("increment poll counts: %w", err)
	}

	values, err := read.Result()
	if err != nil {
		return nil, fmt.Errorf("read updated poll counts: %w", err)
	}
	return parseCounts(values)
}

// RollbackVote undoes a vote after it was counted but before it was durably
// persisted. It removes the voter claim and decrements each option.
func (s *PollCountStore) RollbackVote(ctx context.Context, pollID, voterKey string, optionIDs []string) error {
	args := make([]any, 0, len(optionIDs)+1)
	args = append(args, voterKey)
	for _, optionID := range optionIDs {
		args = append(args, optionID)
	}

	if _, err := rollbackVoteScript.Run(
		ctx,
		s.client,
		[]string{pollVotersKey(pollID), pollCountsKey(pollID)},
		args...,
	).Result(); err != nil {
		return fmt.Errorf("rollback poll vote: %w", err)
	}
	return nil
}

// Publish sends a vote update to the poll's pub/sub channel.
func (s *PollCountStore) Publish(ctx context.Context, pollID string, payload []byte) error {
	if err := s.client.Publish(ctx, pollChannel(pollID), payload).Err(); err != nil {
		return fmt.Errorf("publish poll update: %w", err)
	}
	return nil
}

// ViewerCount returns the current live viewer count for a poll.
func (s *PollCountStore) ViewerCount(ctx context.Context, pollID string) (int64, error) {
	count, err := s.client.Get(ctx, fmt.Sprintf(pollViewersKeyFmt, pollID)).Int64()
	if errors.Is(err, redis.Nil) {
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

// Delete removes a poll's Redis keys: counts, voters, and viewer counter.
func (s *PollCountStore) Delete(ctx context.Context, pollID string) error {
	if err := s.client.Del(
		ctx,
		pollCountsKey(pollID),
		pollVotersKey(pollID),
		fmt.Sprintf(pollViewersKeyFmt, pollID),
	).Err(); err != nil {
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
