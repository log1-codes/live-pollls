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
	usersCollection = "users"
	usersEmailIndex = "uniq_users_email"
)

// UserRepository persists users in MongoDB.
type UserRepository struct {
	collection *mongo.Collection

	indexMu      sync.Mutex
	indexesReady bool
}

// NewUserRepository creates a repository backed by the users collection.
func NewUserRepository(client *mongo.Client, database string) *UserRepository {
	return &UserRepository{
		collection: client.Database(database).Collection(usersCollection),
	}
}

// EnsureIndexes creates the unique email index. It is also called before each
// insert so the constraint is installed even if MongoDB was unavailable at
// startup.
func (r *UserRepository) EnsureIndexes(ctx context.Context) error {
	r.indexMu.Lock()
	defer r.indexMu.Unlock()

	if r.indexesReady {
		return nil
	}

	_, err := r.collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true).SetName(usersEmailIndex),
	})
	if err != nil {
		return fmt.Errorf("create users email index: %w", err)
	}

	r.indexesReady = true
	return nil
}

// Create inserts a user. A duplicate email returns models.ErrEmailTaken.
func (r *UserRepository) Create(ctx context.Context, user *models.User) error {
	if err := r.EnsureIndexes(ctx); err != nil {
		return err
	}

	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}

	if _, err := r.collection.InsertOne(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return models.ErrEmailTaken
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// FindByEmail returns the user with the given normalized email address.
func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	if err := r.collection.FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, models.ErrUserNotFound
		}
		return nil, fmt.Errorf("find user by email: %w", err)
	}
	return &user, nil
}

// FindByID returns the user with the given ObjectID hex string.
func (r *UserRepository) FindByID(ctx context.Context, id string) (*models.User, error) {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, models.ErrUserNotFound
	}

	var user models.User
	if err := r.collection.FindOne(ctx, bson.M{"_id": objectID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, models.ErrUserNotFound
		}
		return nil, fmt.Errorf("find user by id: %w", err)
	}
	return &user, nil
}
