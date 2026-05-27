package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"gorm.io/gorm"
)

type Store struct {
	db *gorm.DB
}

func (s *Store) MigrateDatabase() error {
	if err := s.db.AutoMigrate(Label{}); err != nil {
		return err
	}
	if err := s.db.AutoMigrate(Labeler{}); err != nil {
		return err
	}
	return nil
}

func (s *Store) UpsertLabels(ctx context.Context, labels []labeling.Label) ([]Label, error) {
	rows := make([]Label, len(labels))
	for i := range labels {
		b, err := json.Marshal(labels[i])
		if err != nil {
			return nil, err
		}

		var exp *time.Time
		if labels[i].ExpiresAt != nil {
			dt, err := syntax.ParseDatetime(*labels[i].ExpiresAt)
			if err != nil {
				return nil, err
			}
			ts := dt.Time()
			exp = &ts
		}
		neg := false
		if labels[i].Negated != nil && *labels[i].Negated == true {
			neg = true
		}

		rows[i] = Label{
			URI:       labels[i].URI,
			CID:       labels[i].CID,
			Val:       labels[i].Val,
			SourceDID: labels[i].SourceDID,
			ExpiresAt: exp,
			Negated:   neg,
			Data:      b,
		}
	}

	// first try simple create (fast path)
	err := s.db.Create(&rows).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		err = s.upsertRows(ctx, &rows)
	}
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) upsertRows(ctx context.Context, rows *[]Label) error {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for i, row := range *rows {
			// fetch existing (if any)
			var existing Label
			err := tx.Where("uri = ? AND src = ? AND val = ? AND cid = ?", row.URI, row.SourceDID, row.Val, row.CID).First(&existing).Error
			if err == gorm.ErrRecordNotFound {
				// if no existing, then simply insert
				if err := tx.Create(&(*rows)[i]).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			/* XXX: need to deserialize for this check?
			if existing.CreatedAt > row.CreatedAt {
				return fmt.Errorf("existing label is newer: %s",existing.CreatedAt)
			}
			*/
			// delete existing
			if err := tx.Delete(&Label{}, existing.ID).Error; err != nil {
				return err
			}
			// insert new
			if err := tx.Create(&(*rows)[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

func (s *Store) SaveLabels(ctx context.Context, labels []labeling.Label) error {
	_, err := s.UpsertLabels(ctx, labels)
	return err
}

func (s *Store) GetLabels(ctx context.Context, subjects []string) ([]labeling.Label, error) {

	if len(subjects) == 0 {
		return []labeling.Label{}, nil
	}

	var rows []Label
	if err := s.db.Where("uri IN ?", subjects).Where("neg = ?", false).Where(
		s.db.Where("exp IS NULL").Or("exp > ?", time.Now()),
	).Find(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]labeling.Label, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal(row.Data, &out[i]); err != nil {
			return nil, err
		}
	}

	return out, nil
}

func (s *Store) ScanLabelRows(ctx context.Context, cursor int64) ([]Label, error) {
	var rows []Label
	if err := s.db.Where("id >= ?", cursor).Order("id asc").Limit(200).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) LatestSeq(ctx context.Context) (int64, error) {
	var row Label
	// TODO: could return just the id
	if err := s.db.Order("id dsc").First(&row).Error; err != nil {
		return 0, err
	}
	return int64(row.ID), nil
}

func (s *Store) QueryLabels(ctx context.Context, subjectPatterns []string, sources []syntax.DID, cursor string, limit int) ([]labeling.Label, error) {

	var rows []Label

	q := s.db.Where("neg = ?", false).Where(
		s.db.Where("exp IS NULL").Or("exp > ?", time.Now()),
	).Order("id asc").Limit(limit)

	// XXX: "LIKE" globbing instead of exact matches
	q = q.Where("uri IN ?", subjectPatterns)

	if len(sources) > 0 {
		q = q.Where("src IN ?", sources)
	}

	if cursor != "" {
		seq, err := strconv.Atoi(cursor)
		if err != nil {
			return nil, err
		}
		q = q.Where("id > ?", seq)
	}

	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}

	out := make([]labeling.Label, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal(row.Data, &out[i]); err != nil {
			return nil, err
		}
	}

	return out, nil
}
