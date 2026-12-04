package models

import "errors"

// Domain errors returned by repositories and services.
var (
	// ErrUserNotFound indicates that no user matched the lookup.
	ErrUserNotFound = errors.New("user not found")

	// ErrEmailTaken indicates that the unique email index rejected a user.
	ErrEmailTaken = errors.New("email already registered")

	// ErrPollNotFound indicates that no poll matched the lookup.
	ErrPollNotFound = errors.New("poll not found")

	// ErrVoteExists indicates that the unique (poll, voter) index rejected a
	// second vote from the same voter.
	ErrVoteExists = errors.New("vote already exists")
)
