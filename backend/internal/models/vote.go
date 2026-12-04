package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Vote is a single voter's response to a poll. VoterKey is a privacy-preserving
// identity: the authenticated user's ID, or a hash of the client IP and an
// anonymous voter ID. The unique (poll_id, voter_key) index makes duplicate
// votes impossible even if Redis state is lost.
type Vote struct {
	ID        bson.ObjectID   `bson:"_id,omitempty" json:"id"`
	PollID    bson.ObjectID   `bson:"poll_id" json:"pollId"`
	VoterKey  string          `bson:"voter_key" json:"voterKey"`
	OptionIDs []bson.ObjectID `bson:"option_ids" json:"optionIds"`
	CreatedAt time.Time       `bson:"created_at" json:"createdAt"`
}
