package db

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"live-poll/backend/internal/models"
)

const (
	pollsCollection   = "polls"
	pollsCreatorIndex = "polls_creator_created_at"
)

// PollRepository persists polls in MongoDB.
type PollRepository struct {
	collection *mongo.Collection

	indexMu      sync.Mutex
	indexesReady bool
}

// NewPollRepository creates a repository backed by the polls collection.
func NewPollRepository(client *mongo.Client, database string) *PollRepository {
	return &PollRepository{
		collection: client.Database(database).Collection(pollsCollection),
	}
}

// EnsureIndexes creates the creator listing index. It is also called before
// each insert so the index is installed even if MongoDB was unavailable at
// startup.
func (r *PollRepository) EnsureIndexes(ctx context.Context) error {
	r.indexMu.Lock()
	defer r.indexMu.Unlock()

	if r.indexesReady {
		return nil
	}

	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "creator_id", Value: 1},
			{Key: "created_at", Value: -1},
		},
		Options: options.Index().SetName(pollsCreatorIndex),
	})
	if err != nil {
		return fmt.Errorf("create polls creator index: %w", err)
	}

	r.indexesReady = true
	return nil
}

// Create inserts a poll.
func (r *PollRepository) Create(ctx context.Context, poll *models.Poll) error {
	if err := r.EnsureIndexes(ctx); err != nil {
		return err
	}

	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}

	if _, err := r.collection.InsertOne(ctx, poll); err != nil {
		return fmt.Errorf("insert poll: %w", err)
	}
	return nil
}

// FindByID returns a poll by ObjectID.
func (r *PollRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Poll, error) {
	var poll models.Poll
	if err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&poll); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, models.ErrPollNotFound
		}
		return nil, fmt.Errorf("find poll: %w", err)
	}
	return &poll, nil
}

// ListByCreator returns a creator's polls, newest first.
func (r *PollRepository) ListByCreator(ctx context.Context, creatorID bson.ObjectID) ([]*models.Poll, error) {
	cursor, err := r.collection.Find(
		ctx,
		bson.M{"creator_id": creatorID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list polls: %w", err)
	}
	defer func() {
		_ = cursor.Close(ctx)
	}()

	polls := make([]*models.Poll, 0)
	for cursor.Next(ctx) {
		var poll models.Poll
		if err := cursor.Decode(&poll); err != nil {
			return nil, fmt.Errorf("decode poll: %w", err)
		}
		polls = append(polls, &poll)
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("iterate polls: %w", err)
	}
	return polls, nil
}

// SetClosed marks a poll as closed.
func (r *PollRepository) SetClosed(ctx context.Context, id bson.ObjectID, closed bool) error {
	result, err := r.collection.UpdateByID(ctx, id, bson.M{"$set": bson.M{"is_closed": closed}})
	if err != nil {
		return fmt.Errorf("update poll: %w", err)
	}
	if result.MatchedCount == 0 {
		return models.ErrPollNotFound
	}
	return nil
}

// Delete removes a poll.
func (r *PollRepository) Delete(ctx context.Context, id bson.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return fmt.Errorf("delete poll: %w", err)
	}
	if result.DeletedCount == 0 {
		return models.ErrPollNotFound
	}
	return nil
}
