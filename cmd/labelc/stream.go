package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"tangled.org/bnewbold.net/cobalt/labelclient"

	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/urfave/cli/v3"
)

var USER_AGENT = "cobalt-labelc"

var cmdStream = &cli.Command{
	Name:  "stream",
	Usage: "create new lexicon schema from template",
	Flags: []cli.Flag{
		&cli.StringFlag{
			// XXX: make this a positional arg; and accept handles and URLs?
			Name:  "mod-service",
			Usage: "DID of moderation service to connect to",
			// XXX: remove this default
			Value:   "did:plc:ar7c4by46qjdydhdevvrndac",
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

	lc := labelclient.NewConsumer(func(lbl labeling.Label) {
		b, err := json.Marshal(lbl)
		if err != nil {
			slog.Error("failed to marshal label", "err", err)
			return
		}
		fmt.Println(string(b))
	})
	lc.SkipVerifySig = !cmd.Bool("verify-sig")
	lc.AllowInsecure = true

	cursor := int64(-1)
	if cmd.IsSet("cursor") {
		cursor = cmd.Int64("cursor")
	}

	svc := cmd.String("mod-service")
	if strings.HasPrefix(svc, "did:") {
		did, err := syntax.ParseDID(cmd.String("mod-service"))
		if err != nil {
			return fmt.Errorf("invalid mod service DID: %w", err)
		}
		return lc.SubscribeDID(ctx, did, cursor)
	}
	return lc.Subscribe(ctx, svc, cursor)
}
