package store

import (
	"encoding/json"
	"time"
)

type Label struct {
	ID  uint64 `gorm:"column:id;primarykey"`
	URI string `gorm:"column:uri;not null;index:idx_label_uniq,unique,priority:1"`
	// NOTE: CID column is not nullable, and instead uses empty string for unset. This is because SQL treats 'NULL' values as unique
	CID       string          `gorm:"column:cid;not null;index:idx_label_uniq,unique,priority:3"`
	Val       string          `gorm:"column:val;not null;index:idx_label_uniq,unique,priority:4"`
	SourceDID string          `gorm:"column:src;not null;index:idx_label_uniq,unique,priority:2"`
	ExpiresAt *time.Time      `gorm:"column:exp"`
	Negated   bool            `gorm:"column:neg"`
	Data      json.RawMessage `gorm:"column:data"`
}

type Labeler struct {
	ID uint64 `gorm:"column:id;primarykey"`
	// these fields are automatically managed by gorm (by convention)
	CreatedAt time.Time
	UpdatedAt time.Time

	// TODO: DID?
	Hostname string `gorm:"column:hostname;not null;unique"`
	Status   string `gorm:"column:status;default:active"`
	LastSeq  int64  `gorm:"column:last_seq;default:0"`
}
