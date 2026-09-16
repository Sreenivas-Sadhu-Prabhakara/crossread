package domain

import "context"

// Store is everything this app needs from persistence, declared here and
// implemented in backend/store. The dependency points inward: this package
// never sees the implementation, so the calculation above can be tested with no
// database at all.
//
// Every method takes a context and a profile id first. The profile id is always
// passed, even though a shop runs one, because every query filters on it and
// every foreign key is composite on it -- a single-column reference to a parent
// row does not enforce tenancy, and a schema that can be wrong about which
// shop's data it returned is a schema worth not having.
//
// A row belonging to another profile comes back as ErrNotFound, never as a
// permission error: the caller must not be able to tell the two apart.
//
// Any write through this interface sets the row's source to 'user' and leaves
// it there. There is no method that sets a row back to 'seed'.
type Store interface {
	// ListRates returns the rate card, ordered by code. Retired rows are
	// included only when includeInactive is true.
	ListRates(ctx context.Context, profileID int64, includeInactive bool) ([]Rate, error)

	// GetRate returns one rate by its code, retired or not.
	GetRate(ctx context.Context, profileID int64, code string) (Rate, error)

	// UpdateRate replaces the editable fields of one rate and marks the row as
	// the user's.
	UpdateRate(ctx context.Context, profileID int64, code string, in RateUpdate) (Rate, error)

	// SetRateActive retires or restores one rate and marks the row as the
	// user's. Retiring is how a reference row is removed from use: deleting it
	// would only invite the next reference seed to put it back.
	SetRateActive(ctx context.Context, profileID int64, code string, active bool) (Rate, error)

	// ListSettings returns the pricing settings, ordered by key.
	ListSettings(ctx context.Context, profileID int64) ([]Setting, error)

	// UpdateSetting replaces one setting's value and marks the row as the
	// user's.
	UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (Setting, error)

	// ListJobs returns saved jobs, newest first, without their lines.
	ListJobs(ctx context.Context, profileID int64, limit int) ([]Job, error)

	// GetJob returns one saved job with its lines.
	GetJob(ctx context.Context, profileID int64, id int64) (Job, error)

	// CreateJob saves a job together with the quote it was priced at. The quote
	// is passed in rather than recomputed here: the figures a customer was given
	// are a snapshot, and recomputing them on read would let an edit to the rate
	// card silently change a price that has already been quoted.
	CreateJob(ctx context.Context, profileID int64, in JobInput, quote Quote) (Job, error)
}

// DefaultProfileID is the profile a single-shop install uses. Migration 0001
// creates it.
const DefaultProfileID int64 = 1
