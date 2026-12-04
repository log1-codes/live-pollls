// Package models defines the domain types shared by services and handlers.
package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// User is a registered account. PasswordHash is never serialized to clients.
type User struct {
	ID           bson.ObjectID `bson:"_id,omitempty" json:"-"`
	Name         string        `bson:"name" json:"name"`
	Email        string        `bson:"email" json:"email"`
	PasswordHash string        `bson:"password_hash" json:"-"`
	CreatedAt    time.Time     `bson:"created_at" json:"createdAt"`
}
