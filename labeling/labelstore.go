package labeling

import (
	"context"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

// Subset of a full label, including only fields relevant to a subject at this moment (eg, not negated, not expired).
//
// Includes CID to disambiguate if a specific record is labeled, and includes 'cts' because it is required by `com.atproto.label.defs#defs`.
type ShortLabel struct {
	SourceDID string  `json:"src" cborgen:"src"`
	URI       string  `json:"uri" cborgen:"uri"`
	CID       *string `json:"cid,omitempty" cborgen:"cid,omitempty"`
	Val       string  `json:"val" cborgen:"val"`
	CreatedAt string  `json:"cts" cborgen:"cts"`
}

type LabelStore interface {
	// TODO: should this automatically parse URIs and extract DIDs?
	// fetches complete signed label objects from database. Must not return expired, negated, or future labels ('cts' in the future beyond a fuzzy window).
	GetLabels(ctx context.Context, subjects []string, labelers []syntax.DID) ([]labeling.Label, error)
	// Returns the same labels as [GetLabels], but only a subset of fields.
	GetShortLabels(ctx context.Context, subjects []string, labelers []syntax.DID) ([]ShortLabel, error)
}
