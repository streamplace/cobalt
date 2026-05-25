package labelstore

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

// Ephemeral in-memory implementation of [LabelStore].
//
// Stores only a single label per source per URI. Eg, does not store separate labels for different record versions (CIDs).
type MemStore struct {
	mtx    sync.RWMutex
	Labels map[string][]labeling.Label
}

var _ LabelStore = (*MemStore)(nil)

func NewMemStore() *MemStore {
	ms := MemStore{
		Labels: map[string][]labeling.Label{},
	}
	return &ms
}

func (s *MemStore) GetLabels(ctx context.Context, subjects []string) ([]labeling.Label, error) {
	if len(subjects) == 0 {
		return []labeling.Label{}, nil
	}

	now := time.Now()
	s.mtx.RLock()
	defer s.mtx.RUnlock()

	out := []labeling.Label{}
	for _, uri := range subjects {
		batch, ok := s.Labels[uri]
		if !ok {
			continue
		}
		for _, l := range batch {
			if l.Negated != nil && *l.Negated == true {
				continue
			}
			cts, err := syntax.ParseDatetime(l.CreatedAt)
			if err != nil {
				// ignore labels with bad timestamp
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

func (s *MemStore) SaveLabels(ctx context.Context, labels []labeling.Label) error {
	s.mtx.Lock()
	defer s.mtx.Unlock()

	for _, l := range labels {
		_, err := syntax.ParseDID(l.SourceDID)
		if err != nil {
			return fmt.Errorf("invalid DID in label (%s): %w", l.SourceDID, err)
		}

		batch, ok := s.Labels[l.URI]
		if !ok {
			batch = []labeling.Label{}
		}
		existing := false

		for i, e := range batch {
			if !(e.SourceDID == l.SourceDID && e.URI == l.URI && e.CID == l.CID && e.Val == l.Val) {
				continue
			}
			batch[i] = l
			existing = true
		}

		if !existing {
			batch = append(batch, l)
		}
		s.Labels[l.URI] = batch
	}
	return nil
}
