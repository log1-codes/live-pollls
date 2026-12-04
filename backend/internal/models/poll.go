// Package models defines the domain types shared by services and handlers.
package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// PollOption is a single answer choice in a poll.
type PollOption struct {
	ID   bson.ObjectID `bson:"id" json:"id"`
	Text string        `bson:"text" json:"text"`
}

// Poll is a live poll owned by a user.
type Poll struct {
	ID            bson.ObjectID `bson:"_id,omitempty" json:"id"`
	CreatorID     bson.ObjectID `bson:"creator_id" json:"creatorId"`
	Question      string        `bson:"question" json:"question"`
	Options       []PollOption  `bson:"options" json:"options"`
	AllowMultiple bool          `bson:"allow_multiple" json:"allowMultiple"`
	IsClosed      bool          `bson:"is_closed" json:"isClosed"`
	ExpiresAt     *time.Time    `bson:"expires_at,omitempty" json:"expiresAt,omitempty"`
	CreatedAt     time.Time     `bson:"created_at" json:"createdAt"`
}
