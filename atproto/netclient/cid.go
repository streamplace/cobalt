package netclient

import (
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
)

func computeCID(b []byte) (*cid.Cid, error) {
	// TODO: not sure why this would ever fail; could we ignore or panic?
	// TODO: is there a more performant way to call SHA256, then wrap?
	builder := cid.NewPrefixV1(cid.Raw, multihash.SHA2_256)
	c, err := builder.Sum(b)
	if err != nil {
		return nil, err
	}
	return &c, err
}
