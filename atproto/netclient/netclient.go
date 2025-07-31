package netclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/syntax"
)

type NetClient struct {
	Client *http.Client
	// NOTE: maybe should use a "resolver" which doesn't do handle resolution? or leave that to calling code to configure
	Dir       identity.Directory
	UserAgent string
}

func NewNetClient() *NetClient {
	return &NetClient{
		// TODO: maybe custom client: SSRF, retries, timeout
		Client:    http.DefaultClient,
		Dir:       identity.DefaultDirectory(),
		UserAgent: "cobalt-netclient",
	}
}

// Fetches repo export (CAR file). Calling code is responsible for closing the returned [io.ReadCloser] on success (often an HTTP response body). Does not verify signatures or CAR format or structure in any way.
func (nc *NetClient) GetRepoCAR(ctx context.Context, did syntax.DID) (io.ReadCloser, error) {
	ident, err := nc.Dir.LookupDID(ctx, did)
	if err != nil {
		return nil, err
	}
	host := ident.PDSEndpoint()
	if host == "" {
		return nil, fmt.Errorf("account has no PDS host registered: %s", did.String())
	}
	// TODO: validate host
	// TODO: DID escaping (?)
	u := fmt.Sprintf("%s/xrpc/com.atproto.sync.getRepo?did=%s", host, did)

	slog.Debug("downloading repo CAR", "did", did, "url", u)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	if nc.UserAgent != "" {
		req.Header.Set("User-Agent", nc.UserAgent)
	}
	req.Header.Set("Accept", "application/vnd.ipld.car")

	resp, err := nc.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching repo CAR file (%s): %w", did, err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP error fetching repo CAR file (%s): %d", did, resp.StatusCode)
	}

	return resp.Body, nil
}

// Resolves and fetches blob from the network. Calling code must close the returned [io.ReadCloser] (eg, HTTP response body). Does not verify CID.
func (nc *NetClient) GetBlobReader(ctx context.Context, did syntax.DID, cid syntax.CID) (io.ReadCloser, error) {
	ident, err := nc.Dir.LookupDID(ctx, did)
	if err != nil {
		return nil, err
	}
	host := ident.PDSEndpoint()
	if host == "" {
		return nil, fmt.Errorf("account has no PDS host registered: %s", did.String())
	}
	// TODO: validate host
	// TODO: DID escaping (?)
	u := fmt.Sprintf("%s/xrpc/com.atproto.sync.getBlob?did=%s&cid=%s", host, did, cid)

	slog.Debug("downloading blob", "did", did, "cid", cid, "url", u)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	if nc.UserAgent != "" {
		req.Header.Set("User-Agent", nc.UserAgent)
	}
	req.Header.Set("Accept", "*/*")

	resp, err := nc.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching blob (%s, %s): %w", did, cid, err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP error fetching blob (%s, %s): %d", did, cid, resp.StatusCode)
	}

	return resp.Body, nil
}

var ErrMismatchedBlobCID = errors.New("mismatched blob CID")

// Fetches blob, writes in to provided buffer, and verified CID hash.
func (nc *NetClient) GetBlob(ctx context.Context, did syntax.DID, cid syntax.CID, buf *bytes.Buffer) error {
	stream, err := nc.GetBlobReader(ctx, did, cid)
	if err != nil {
		return err
	}
	defer stream.Close()

	if _, err := io.Copy(buf, stream); err != nil {
		return err
	}

	c, err := computeCID(buf.Bytes())
	if err != nil {
		return err
	}

	if c.String() != cid.String() {
		return ErrMismatchedBlobCID
	}
	return nil
}

type repoStatusResp struct {
	Active bool   `json:"active"`
	DID    string `json:"did"`
	Status string `json:"status,omitempty"`
}

// Fetches account status. Returns a boolean indicating active state, and a string describing any non-active status.
func (nc *NetClient) GetAccountStatus(ctx context.Context, did syntax.DID) (active bool, status string, err error) {
	ident, err := nc.Dir.LookupDID(ctx, did)
	if err != nil {
		return false, "", err
	}
	host := ident.PDSEndpoint()
	if host == "" {
		return false, "", fmt.Errorf("account has no PDS host registered: %s", did.String())
	}
	// TODO: validate host
	// TODO: DID escaping (?)
	u := fmt.Sprintf("%s/xrpc/com.atproto.sync.getRepoStatus?did=%s", host, did)

	slog.Debug("fetching account status", "did", did, "url", u)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return false, "", err
	}
	if nc.UserAgent != "" {
		req.Header.Set("User-Agent", nc.UserAgent)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := nc.Client.Do(req)
	if err != nil {
		return false, "", fmt.Errorf("fetching account status (%s): %w", did, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, "", fmt.Errorf("HTTP error fetching account status (%s): %d", did, resp.StatusCode)
	}

	var rsr repoStatusResp
	if err := json.NewDecoder(resp.Body).Decode(&rsr); err != nil {
		return false, "", fmt.Errorf("failed decoding account status response: %w", err)
	}

	return rsr.Active, rsr.Status, nil
}
