package store

import (
	"testing"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestStore(t *testing.T) Store {
	t.Helper()

	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fail()
	}

	s := Store{db: db}
	if err := s.MigrateDatabase(); err != nil {
		t.Fail()
	}
	return s
}

func TestStore(t *testing.T) {
	assert := assert.New(t)
	require := require.New(t)
	ctx := t.Context()

	s := newTestStore(t)

	did1 := syntax.DID("did:web:labeler1.example")
	did2 := syntax.DID("did:web:labeler2.example")
	l1 := labeling.Label{
		SourceDID: did1.String(),
		URI:       "at://did:web:alice.example/app.bsky.feed.post/aaa",
		Val:       "green",
		CID:       nil,
		CreatedAt: "2025-01-01T02:03:04.567Z",
	}
	l2 := l1
	l2.URI = "at://did:web:alice.example/app.bsky.feed.post/bbb"
	l3 := l2
	l3.Val = "blue"
	l1neg := l1
	l1neg.Negated = new(true)
	l1old := l1
	l1old.CreatedAt = "2024-01-02T02:03:04.567Z"
	l1exp := l1
	l1exp.ExpiresAt = new("2025-01-02T02:03:04.567Z")

	seq, err := s.LatestSeq(ctx)
	require.NoError(err)
	assert.Equal(int64(0), seq)

	batch, err := s.GetLabels(ctx, []string{l1.URI}, []syntax.DID{})
	require.NoError(err)
	assert.Equal(0, len(batch))

	require.NoError(s.SaveLabels(ctx, []labeling.Label{l1}))
	require.NoError(s.SaveLabels(ctx, []labeling.Label{l2}))
	require.NoError(s.SaveLabels(ctx, []labeling.Label{l3}))

	batch, err = s.GetLabels(ctx, []string{l1.URI}, []syntax.DID{})
	require.NoError(err)
	assert.Equal(1, len(batch))

	batch, err = s.GetLabels(ctx, []string{l2.URI}, []syntax.DID{})
	require.NoError(err)
	assert.Equal(2, len(batch))

	batch, err = s.GetLabels(ctx, []string{l2.URI}, []syntax.DID{did1})
	require.NoError(err)
	assert.Equal(2, len(batch))

	batch, err = s.GetLabels(ctx, []string{l2.URI}, []syntax.DID{did2})
	require.NoError(err)
	assert.Equal(0, len(batch))

	seq, err = s.LatestSeq(ctx)
	require.NoError(err)
	assert.Equal(int64(3), seq)

	batch, _, err = s.QueryLabels(ctx, nil, nil, "", 50)
	require.NoError(err)
	assert.Equal(3, len(batch))

	batch, _, err = s.QueryLabels(ctx, nil, nil, "999", 50)
	require.NoError(err)
	assert.Equal(0, len(batch))

	batch, _, err = s.QueryLabels(ctx, nil, []syntax.DID{did1, did2}, "", 50)
	require.NoError(err)
	assert.Equal(3, len(batch))

	batch, _, err = s.QueryLabels(ctx, nil, []syntax.DID{did2}, "", 50)
	require.NoError(err)
	assert.Equal(0, len(batch))

	batch, _, err = s.QueryLabels(ctx, []string{"at://did:web:alice.example/app.bsky.feed.post/bbb"}, nil, "", 50)
	require.NoError(err)
	assert.Equal(2, len(batch))

	batch, _, err = s.QueryLabels(ctx, []string{"at://did:web:alice.example/app.*"}, nil, "", 50)
	require.NoError(err)
	assert.Equal(3, len(batch))

	batch, _, err = s.QueryLabels(ctx, []string{"*"}, nil, "", 50)
	require.NoError(err)
	assert.Equal(3, len(batch))

	batch, _, err = s.QueryLabels(ctx, []string{"*/aaa"}, nil, "", 50)
	require.NoError(err)
	assert.Equal(0, len(batch))

	require.NoError(s.SaveLabels(ctx, []labeling.Label{l1neg}))

	seq, err = s.LatestSeq(ctx)
	require.NoError(err)
	assert.Equal(int64(4), seq)

	batch, err = s.GetLabels(ctx, []string{l1.URI}, []syntax.DID{})
	require.NoError(err)
	assert.Equal(0, len(batch))

	assert.Error(s.SaveLabels(ctx, []labeling.Label{l1old}))
}
