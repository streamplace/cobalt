package labelstore

import (
	"github.com/bluesky-social/indigo/atproto/labeling"
)

// Subset of a full label, including only fields relevant to a subject at this moment (eg, not negated, not expired).
//
// Includes CID to disambiguate if a specific record is labeled, and includes 'cts' because it is required by `com.atproto.label.defs#defs`.
type PartialLabel struct {
	SourceDID string  `json:"src" cborgen:"src"`
	URI       string  `json:"uri" cborgen:"uri"`
	CID       *string `json:"cid,omitempty" cborgen:"cid,omitempty"`
	Val       string  `json:"val" cborgen:"val"`
	CreatedAt string  `json:"cts" cborgen:"cts"`
}

func TruncateLabel(full labeling.Label) PartialLabel {
	return PartialLabel{
		SourceDID: full.SourceDID,
		URI:       full.URI,
		CID:       full.CID,
		Val:       full.Val,
		CreatedAt: full.CreatedAt,
	}
}

func TruncateLabels(full []labeling.Label) []PartialLabel {
	out := make([]PartialLabel, len(full))

	for i, _ := range full {
		out[i] = TruncateLabel(full[i])
	}
	return out
}
