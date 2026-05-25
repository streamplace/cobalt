package labelstore

import (
	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

type LabelSigner struct {
	DID        syntax.DID
	SigningKey atcrypto.PrivateKey
}

// CID is optional, use empty string if not known.
func (ls *LabelSigner) CreateLabel(uri string, cid string, val string) (*labeling.Label, error) {
	return ls.CreateExpiringLabel(uri, cid, val, "")
}

// CID is optional, use empty string if not known.
func (ls *LabelSigner) CreateExpiringLabel(uri string, cid string, val string, exp syntax.Datetime) (*labeling.Label, error) {
	// TODO: validate 'val'?
	l := labeling.Label{
		CreatedAt: syntax.DatetimeNow().String(),
		SourceDID: ls.DID.String(),
		URI:       uri,
		Val:       val,
		Version:   labeling.ATPROTO_LABEL_VERSION,
	}
	if cid != "" {
		// TODO: copy string?
		l.CID = &cid
	}
	if exp != "" {
		expStr := exp.String()
		l.ExpiresAt = &expStr
	}

	if err := l.Sign(ls.SigningKey); err != nil {
		return nil, err
	}
	return &l, nil
}

// CID is optional, use empty string if not known.
func (ls *LabelSigner) NegateLabel(uri string, cid string, val string) (*labeling.Label, error) {
	yes := true
	l := labeling.Label{
		CreatedAt: syntax.DatetimeNow().String(),
		SourceDID: ls.DID.String(),
		URI:       uri,
		Val:       val,
		Negated:   &yes,
		Version:   labeling.ATPROTO_LABEL_VERSION,
	}

	if err := l.Sign(ls.SigningKey); err != nil {
		return nil, err
	}
	return &l, nil
}
