package main

import (
	"encoding/json"
	"context"
	"fmt"
	"log/slog"

	"tangled.org/bnewbold.net/cobalt/labelclient"

	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/atproto/labeling"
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

	lc := labelclient.NewConsumer(func (lbl labeling.Label) {
		b, err := json.Marshal(lbl)
		if err != nil {
			slog.Error("failed to marshal label", "err", err)
			return
		}
		fmt.Println(string(b))
	})
	lc.SkipVerifySig = !cmd.Bool("verify-sig")

	cursor := int64(-1)
	if cmd.IsSet("cursor") {
		cursor = cmd.Int64("cursor")
	}

	return lc.SubscribeDID(ctx, did, cursor)
}
