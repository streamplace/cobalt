package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/gorilla/websocket"
	"github.com/urfave/cli/v3"
)

var USER_AGENT = "cobalt-labelc"

var cmdStream = &cli.Command{
	Name:  "stream",
	Usage: "create new lexicon schema from template",
	Flags: []cli.Flag{
		&cli.StringFlag{
			// XXX: make this a positional arg; and accept handles and URLs?
			Name:    "mod-service",
			Usage:   "DID of moderation service to connect to",
			Value:   "did:plc:ar7c4by46qjdydhdevvrndac", // XXX: this is just bsky mod service
			Sources: cli.EnvVars("ATP_MOD_SERVICE", "MOD_SERVICE"),
		},
		&cli.IntFlag{
			Name:  "cursor",
			Usage: "cursor to consume at",
		},
		&cli.BoolFlag{
			Name:  "verify-sig",
			Usage: "verify label signatures",
		},
	},
	Action: runStream,
}

func runStream(ctx context.Context, cmd *cli.Command) error {

	// TODO: could allow DID or URL?
	did, err := syntax.ParseDID(cmd.String("mod-service"))
	if err != nil {
		return fmt.Errorf("invalid mod service DID: %w", err)
	}

	// skip handle verification
	bdir := identity.BaseDirectory{
		SkipHandleVerification: true,
		TryAuthoritativeDNS:    false,
		SkipDNSDomainSuffixes:  []string{".bsky.social"},
		UserAgent:              USER_AGENT,
	}
	cdir := identity.NewCacheDirectory(&bdir, 10_000, time.Hour*24, time.Minute*2, time.Minute*5)

	ident, err := cdir.LookupDID(ctx, did)
	if err != nil {
		return err
	}
	atLabeler, ok := ident.Services["atproto_labeler"]
	if !ok || atLabeler.Type != "AtprotoLabeler" {
		return fmt.Errorf("service DID does not include labeler entry")
	}
	host := atLabeler.URL

	dialer := websocket.DefaultDialer
	u, err := url.Parse(host)
	if err != nil {
		return fmt.Errorf("invalid labeler URL: %w", err)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	u.Path = "xrpc/com.atproto.label.subscribeLabels"
	if cmd.IsSet("cursor") {
		u.RawQuery = fmt.Sprintf("cursor=%d", cmd.Int("cursor"))
	}
	urlString := u.String()
	conn, _, err := dialer.Dial(urlString, http.Header{
		"User-Agent": []string{USER_AGENT},
	})
	if err != nil {
		return fmt.Errorf("subscribing to label stream failed (dialing): %w", err)
	}

	lc := LabelConsumer{
		VerifySigs: cmd.Bool("verify"),
		Logger:     slog.With("system", "labeling", "remote", conn.RemoteAddr().String()),
		Dir:        cdir,
	}

	return lc.Run(ctx, conn)
}
