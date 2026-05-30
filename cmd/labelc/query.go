package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/urfave/cli/v3"
)

var cmdQuery = &cli.Command{
	Name:      "query",
	Usage:     "get labels matching criteria",
	ArgsUsage: "<did-or-url>",
	Flags: []cli.Flag{
		&cli.StringSliceFlag{
			Name:  "uri",
			Usage: "URI patterns to match (multiple allowed)",
		},
		&cli.StringSliceFlag{
			Name:  "src",
			Usage: "source DIDs to filter label to (multiple allowed)",
		},
		&cli.BoolFlag{
			Name:  "verify-sig",
			Usage: "verify label signatures",
		},
	},
	Action: runQuery,
}

func runQuery(ctx context.Context, cmd *cli.Command) error {

	dir := identity.DefaultDirectory()

	sources := cmd.StringSlice("src")
	uriPatterns := cmd.StringSlice("uri")

	svcArg := cmd.Args().First()
	if svcArg == "" {
		return fmt.Errorf("labeler service arg is required")
	}
	svcURL := svcArg
	if strings.HasPrefix(svcArg, "did:") {
		did, err := syntax.ParseDID(svcArg)
		if err != nil {
			return err
		}
		ident, err := dir.LookupDID(ctx, did)
		if err != nil {
			return fmt.Errorf("failed to resolve labeler service DID: %w", err)
		}
		atLabeler, ok := ident.Services["atproto_labeler"]
		if !ok || atLabeler.Type != "AtprotoLabeler" {
			return fmt.Errorf("DID does not include labeler service endpoint: %s", did)
		}
		svcURL = atLabeler.URL
	}

	c := atclient.NewAPIClient(svcURL)
	cursor := ""

	for {
		resp, err := comatproto.LabelQueryLabels(ctx, c, cursor, 100, sources, uriPatterns)
		if err != nil {
			return err
		}

		for _, ll := range resp.Labels {
			lbl := labeling.FromLexicon(ll)
			if err := lbl.VerifySyntax(); err != nil {
				slog.Warn("skipping invalid label", "label", lbl, "err", err)
				continue
			}
			if cmd.Bool("verify-sig") {
				did := syntax.DID(lbl.SourceDID)
				ident, err := dir.LookupDID(ctx, did)
				if err != nil {
					slog.Warn("failed to resolve label src DID", "did", did, "label", lbl, "err", err)
				}
				labelKey, err := ident.GetPublicKey("atproto_label")
				if err != nil {
					slog.Warn("label source DID does not have label signing key", "src", lbl.SourceDID, "err", err)
					continue
				}
				if err := lbl.VerifySignature(labelKey); err != nil {
					slog.Warn("label signature validation failed", "src", lbl.SourceDID, "err", err)
					continue
				}
			}
			b, err := json.Marshal(lbl)
			if err != nil {
				return err
			}
			fmt.Println(string(b))
		}
		if len(resp.Labels) == 0 || resp.Cursor == nil || *resp.Cursor == cursor {
			break
		}
		cursor = *resp.Cursor
	}
	return nil
}
