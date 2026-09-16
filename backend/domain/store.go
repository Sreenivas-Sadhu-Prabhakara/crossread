package domain

import "context"

// Store is everything this app needs from persistence, declared here and
// implemented in backend/store. The dependency points inward: this package
// never sees the implementation, so the reader and the whole of the comparison
// engine can be tested with no database at all.
//
// Every method takes a context and a profile id first. The profile id is always
// passed, even though one person runs this on one machine, because every query
// filters on it and every foreign key is composite on it -- a single-column
// reference to a parent row does not enforce tenancy, and a schema that can be
// wrong about whose data it returned is a schema worth not having.
//
// A row belonging to another profile comes back as ErrNotFound, never as a
// permission error: the caller must not be able to tell the two apart.
//
// Any write through this interface sets the row's source to 'user' and leaves
// it there. There is no method that sets a row back to 'seed'.
type Store interface {
	// ListConsumers returns the consumer corpus, ordered by code. Retired rows
	// are included only when includeRetired is true.
	ListConsumers(ctx context.Context, profileID int64, includeRetired bool) ([]Consumer, error)

	// GetConsumer returns one consumer by its code, retired or not.
	GetConsumer(ctx context.Context, profileID int64, code string) (Consumer, error)

	// UpdateConsumer replaces the editable fields of one consumer and marks the
	// row as the user's, permanently.
	UpdateConsumer(ctx context.Context, profileID int64, code string, in ConsumerUpdate) (Consumer, error)

	// SetConsumerActive retires or restores one consumer and marks the row as
	// the user's. Retiring is how a corpus row is taken out of use: deleting it
	// would only invite the next reference seed to put it back.
	SetConsumerActive(ctx context.Context, profileID int64, code string, active bool) (Consumer, error)

	// ListRules returns the divergence corpus, ordered by code. Retired rules
	// are included only when includeRetired is true.
	ListRules(ctx context.Context, profileID int64, includeRetired bool) ([]Rule, error)

	// GetRule returns one rule by its code, retired or not.
	GetRule(ctx context.Context, profileID int64, code string) (Rule, error)

	// UpdateRule replaces the editable fields of one rule and marks the row as
	// the user's, permanently.
	UpdateRule(ctx context.Context, profileID int64, code string, in RuleUpdate) (Rule, error)

	// SetRuleActive retires or restores one rule and marks the row as the
	// user's.
	SetRuleActive(ctx context.Context, profileID int64, code string, active bool) (Rule, error)

	// ListSettings returns the operational settings, ordered by key.
	ListSettings(ctx context.Context, profileID int64) ([]Setting, error)

	// UpdateSetting replaces one setting's value and marks the row as the
	// user's.
	UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (Setting, error)

	// ListRuns returns saved runs, newest first, without their findings.
	ListRuns(ctx context.Context, profileID int64, limit int) ([]Run, error)

	// GetRun returns one saved run with its findings.
	GetRun(ctx context.Context, profileID int64, id int64) (Run, error)

	// CreateRun saves a run together with the findings it produced. The
	// findings are passed in rather than recomputed here: a saved run is a
	// snapshot of what the corpus said on the day, and recomputing it on read
	// would let an edit to a consumer silently rewrite a report somebody has
	// already acted on.
	CreateRun(ctx context.Context, profileID int64, in RunInput, report Report) (Run, error)
}

// DefaultProfileID is the profile a single-machine install uses. Migration 0001
// creates it.
const DefaultProfileID int64 = 1
