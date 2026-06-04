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
	Name:      "stream",
	Usage:     "create new lexicon schema from template",
	ArgsUsage: "<did-or-url>",
	Flags: []cli.Flag{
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

	svcArg := cmd.Args().First()
	if svcArg == "" {
		return fmt.Errorf("labeler service arg is required")
	}

	lc := labelclient.NewConsumer(func(ctx context.Context, labels []labeling.Label, seq int64) {
		for _, lbl := range labels {
			b, err := json.Marshal(lbl)
			if err != nil {
				slog.Error("failed to marshal label", "err", err)
				continue
			}
			fmt.Println(string(b))
		}
	})
	lc.SkipVerifySig = !cmd.Bool("verify-sig")
	lc.AllowInsecure = true

	cursor := int64(-1)
	if cmd.IsSet("cursor") {
		cursor = cmd.Int64("cursor")
	}

	if strings.HasPrefix(svcArg, "did:") {
		did, err := syntax.ParseDID(svcArg)
		if err != nil {
			return fmt.Errorf("invalid mod service DID: %w", err)
		}
		return lc.SubscribeDID(ctx, did, cursor)
	}
	return lc.Subscribe(ctx, svcArg, cursor)
}
