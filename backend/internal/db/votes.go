package db

import (
	"context"
	"fmt"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"live-poll/backend/internal/models"
)

const (
	votesCollection     = "votes"
	votesPollVoterIndex = "votes_poll_voter_unique"
)

// VoteRepository persists votes in MongoDB.
type VoteRepository struct {
	collection *mongo.Collection

	indexMu      sync.Mutex
	indexesReady bool
}

// NewVoteRepository creates a repository backed by the votes collection.
func NewVoteRepository(client *mongo.Client, database string) *VoteRepository {
	return &VoteRepository{
		collection: client.Database(database).Collection(votesCollection),
	}
}

// EnsureIndexes creates the unique (poll_id, voter_key) index. It runs at
// startup and again before each insert so duplicate votes are still rejected
// when MongoDB was unavailable during startup.
func (r *VoteRepository) EnsureIndexes(ctx context.Context) error {
	r.indexMu.Lock()
	defer r.indexMu.Unlock()

	if r.indexesReady {
		return nil
	}

	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "poll_id", Value: 1},
			{Key: "voter_key", Value: 1},
		},
		Options: options.Index().SetName(votesPollVoterIndex).SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("create votes poll voter index: %w", err)
	}

	r.indexesReady = true
	return nil
}

// Create inserts a vote. A duplicate key error is mapped to ErrVoteExists so
// callers can distinguish a concurrent duplicate from an infrastructure error.
func (r *VoteRepository) Create(ctx context.Context, vote *models.Vote) error {
	if err := r.EnsureIndexes(ctx); err != nil {
		return err
	}

	if vote.ID.IsZero() {
		vote.ID = bson.NewObjectID()
	}

	if _, err := r.collection.InsertOne(ctx, vote); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return models.ErrVoteExists
		}
		return fmt.Errorf("insert vote: %w", err)
	}
	return nil
}
