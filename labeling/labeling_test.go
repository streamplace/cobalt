package labeling

import (
	"testing"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/stretchr/testify/assert"
)

func TestLabeling(t *testing.T) {
	assert := assert.New(t)
	ctx := t.Context()

	priv, err := atcrypto.GeneratePrivateKeyP256()
	if err != nil {
		t.Fail()
	}
	pub, err := priv.PublicKey()
	if err != nil {
		t.Fail()
	}

	signer := LabelMaker{
		DID:        syntax.DID("did:web:labeler.example.com"),
		SigningKey: priv,
	}

	l1, err := signer.CreateLabel("at://did:web:subj.example.com/com.example.record/one", "", "great")
	if err != nil {
		t.Fail()
	}

	l2, err := signer.CreateLabel("did:web:subj.example.com", "", "wunderbar")
	if err != nil {
		t.Fail()
	}

	store := NewMemStore()
	assert.NoError(store.PutLabels(ctx, []labeling.Label{*l1, *l2}))

	out1, err := store.GetLabels(ctx, []string{l1.URI, l2.URI}, []syntax.DID{signer.DID})
	assert.NoError(err)
	assert.Equal(2, len(out1))
	assert.NoError(out1[0].VerifySignature(pub))
	assert.NoError(out1[1].VerifySignature(pub))

	out2, err := store.GetLabels(ctx, []string{"did:web:other.example.com"}, []syntax.DID{signer.DID})
	assert.NoError(err)
	assert.Equal(0, len(out2))

	out3, err := store.GetLabels(ctx, []string{l1.URI, l2.URI}, []syntax.DID{"did:web:subj.example.com"})
	assert.NoError(err)
	assert.Equal(0, len(out3))
}
