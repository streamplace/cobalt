package labeling

import (
	"context"
	"fmt"
	"time"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

// Ephemeral in-memory implementation of [LabelStore].
//
// Stores only a single label per source per URI. Eg, does not store separate labels for different record versions (CIDs).
type MemStore struct {
	Labels map[string]map[syntax.DID]labeling.Label
}

func NewMemStore() *MemStore {
	ms := MemStore{
		Labels: map[string]map[syntax.DID]labeling.Label{},
	}
	return &ms
}

func (s *MemStore) GetLabels(ctx context.Context, uris []string, srcs []syntax.DID) ([]labeling.Label, error) {
	if len(uris) == 0 || len(srcs) == 0 {
		return []labeling.Label{}, nil
	}

	now := time.Now()

	out := []labeling.Label{}
	for _, uri := range uris {
		m, ok := s.Labels[uri]
		if !ok {
			continue
		}
		for _, src := range srcs {
			l, ok := m[syntax.DID(src)]
			if !ok {
				continue
			}
			if l.Negated != nil && *l.Negated == true {
				continue
			}
			cts, err := syntax.ParseDatetime(l.CreatedAt)
			if err != nil {
				// ignore bad timestamp
				continue
			}
			// one minute of fuzzy time
			if cts.Time().After(now.Add(time.Minute)) {
				// ignore future labels
				continue
			}
			if l.ExpiresAt != nil {
				exp, err := syntax.ParseDatetime(*l.ExpiresAt)
				if err != nil {
					continue
				}
				if now.After(exp.Time()) {
					continue
				}
			}
			out = append(out, l)
		}
	}
	return out, nil
}

func (s *MemStore) GetShortLabels(ctx context.Context, uris []string, srcs []syntax.DID) ([]ShortLabel, error) {
	labels, err := s.GetLabels(ctx, uris, srcs)
	if err != nil {
		return nil, err
	}
	out := make([]ShortLabel, len(labels))
	for i, l := range labels {
		out[i] = ShortLabel{
			SourceDID: l.SourceDID,
			URI:       l.URI,
			CID:       l.CID,
			Val:       l.Val,
			CreatedAt: l.CreatedAt,
		}
	}
	return out, nil
}

func (s *MemStore) PutLabels(ctx context.Context, labels []labeling.Label) error {
	for _, l := range labels {
		src, err := syntax.ParseDID(l.SourceDID)
		if err != nil {
			return fmt.Errorf("invalid DID in label (%s): %w", l.SourceDID, err)
		}

		_, ok := s.Labels[l.URI]
		if !ok {
			s.Labels[l.URI] = map[syntax.DID]labeling.Label{}
		}

		s.Labels[l.URI][src] = l
	}
	return nil
}
