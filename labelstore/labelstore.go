package labelstore

import (
	"context"

	"github.com/bluesky-social/indigo/atproto/labeling"
)

// Minimal interface for label storage and hydration, as might be used in an application backend ("appview").
type LabelStore interface {
	// Returns all current/active labels for the given subjects. Does not return negated or expired labels. Subjects may be a mix of AT-URIs, DIDs, or other URI-like strings. Glob or wildcard syntax is not supported.
	// Note that the number of returned labels is (in theory) unbounded.
	GetLabels(ctx context.Context, subjects []string) ([]labeling.Label, error)

	// Persists a set of label objects in the store. Will update existing entries if appropriate.
	//
	// TODO: what if labels argument contains duplicate labels?
	// TODO: what if supplied labels have older "created at" timestamps compared to an existing label?
	SaveLabels(ctx context.Context, labels []labeling.Label) error
}
