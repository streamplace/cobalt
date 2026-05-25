package labelstore

import (
	"context"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

// Interface with additional methods on top of [LabelStore], which could form the basis of a labeling service.
type LabelIndex interface {
	LabelStore

	// Equivalent of the 'com.atproto.label.queryLabels' API endpoint.
	//
	// TODO: should this return negated/expired labels?
	QueryLabels(ctx context.Context, subjectPatterns []string, sources []syntax.DID, cursor string, limit uint) ([]labeling.Label, error)

	// Scans over all indexed labels, as might be used as part of 'com.atproto.label.subscribeLabels' event stream implementation.
	//
	// TODO: should this return negated/expired labels?
	// TODO: what order should labels be returned in?
	ListLabels(ctx context.Context, cursor int64) ([]labeling.Label, error)
}
