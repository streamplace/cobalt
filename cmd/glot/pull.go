package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path"
	"strings"

	"github.com/bluesky-social/indigo/api/agnostic"
	"github.com/bluesky-social/indigo/atproto/client"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"tangled.sh/bnewbold.net/cobalt/atproto/netclient"

	"github.com/urfave/cli/v3"
)

var (
	schemaNSID = syntax.NSID("com.atproto.lexicon.schema")
)

var cmdPull = &cli.Command{
	Name:      "pull",
	Usage:     "fetch (or update) lexicon schemas to local directory",
	ArgsUsage: `<nsid-pattern>+`,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "lexicons-dir",
			Value:   "./lexicons/",
			Usage:   "base directory for project Lexicon files",
			Sources: cli.EnvVars("LEXICONS_DIR"),
		},
		&cli.BoolFlag{
			Name:    "update",
			Aliases: []string{"u"},
			Usage:   "overwrite any existing local files",
		},
		// TODO: output-dir (instead of auto)
	},
	Action: runPull,
}

// Checks if a string is a valid NSID group pattern, which is a partial NSID ending in '.' or '.*'
func ParseNSIDGroup(raw string) (string, error) {
	if strings.HasSuffix(raw, ".*") {
		raw = raw[:len(raw)-1]
	}
	if !strings.HasSuffix(raw, ".") {
		return "", fmt.Errorf("not an NSID group pattern")
	}
	_, err := syntax.ParseNSID(raw + "name")
	if err != nil {
		return "", fmt.Errorf("not an NSID group pattern")
	}
	return raw, nil
}

func runPull(ctx context.Context, cmd *cli.Command) error {
	if !cmd.Args().Present() {
		return fmt.Errorf("no NSID patterns specified")
	}

	for _, p := range cmd.Args().Slice() {

		group, err := ParseNSIDGroup(p)
		if nil == err {
			if err := pullLexiconGroup(ctx, cmd, group); err != nil {
				return err
			}
			continue
		}

		nsid, err := syntax.ParseNSID(p)
		if err != nil {
			return fmt.Errorf("invalid Lexicon NSID pattern: %s", p)
		}
		if err := pullLexicon(ctx, cmd, nsid); err != nil {
			return err
		}
	}
	return nil
}

func pathForNSID(cmd *cli.Command, nsid syntax.NSID) string {
	base := cmd.String("lexicons-dir")
	sub := strings.ReplaceAll(nsid.String(), ".", "/")
	return path.Join(base, sub+".json")
}

func pullLexicon(ctx context.Context, cmd *cli.Command, nsid syntax.NSID) error {

	fpath := pathForNSID(cmd, nsid)
	if !cmd.Bool("update") {
		_, err := os.Stat(fpath)
		if err == nil {
			return fmt.Errorf("output file already exists: %s", fpath)
		}
	}

	// TODO: common net client
	netc := netclient.NewNetClient()
	dir := identity.BaseDirectory{}
	did, err := dir.ResolveNSID(ctx, nsid)
	if err != nil {
		return fmt.Errorf("failed to resolve NSID %s: %w", nsid, err)
	}

	var rec json.RawMessage
	cid, err := netc.GetRecord(ctx, did, schemaNSID, syntax.RecordKey(nsid), &rec)
	if err != nil {
		return err
	}
	slog.Info("fetched NSID schema record", "nsid", nsid, "cid", cid)

	return writeLexiconFile(ctx, cmd, nsid, fpath, rec)
}

func writeLexiconFile(ctx context.Context, cmd *cli.Command, nsid syntax.NSID, fpath string, rec json.RawMessage) error {

	var sf lexicon.SchemaFile
	err := json.Unmarshal(rec, &sf)
	if err == nil {
		err = sf.FinishParse()
	}
	if err != nil {
		return fmt.Errorf("schema record syntax invalid (%s): %w", nsid, err)
	}

	// ensure (nested) directory exists
	if err := os.MkdirAll(path.Dir(fpath), 0755); err != nil {
		return err
	}

	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')

	if err := os.WriteFile(fpath, b, 0666); err != nil {
		return err
	}

	slog.Info("wrote NSID schema record to disk", "nsid", nsid, "path", fpath)
	return nil
}

func pullLexiconGroup(ctx context.Context, cmd *cli.Command, group string) error {

	// TODO: netclient support for listing records
	dir := identity.BaseDirectory{}
	did, err := dir.ResolveNSID(ctx, syntax.NSID(group+"name"))
	if err != nil {
		return err
	}
	ident, err := dir.LookupDID(ctx, did)
	if err != nil {
		return err
	}
	c := client.NewAPIClient(ident.PDSEndpoint())

	cursor := ""
	for {
		// collection string, cursor string, limit int64, repo string, reverse bool
		resp, err := agnostic.RepoListRecords(ctx, c, "com.atproto.lexicon.schema", cursor, 100, ident.DID.String(), false)
		if err != nil {
			return err
		}
		for _, rec := range resp.Records {
			aturi, err := syntax.ParseATURI(rec.Uri)
			if err != nil {
				return err
			}
			nsid, err := syntax.ParseNSID(aturi.RecordKey().String())
			if err != nil {
				slog.Warn("ignoring invalid schema NSID", "did", ident.DID, "rkey", aturi.RecordKey())
				continue
			}
			if !strings.HasPrefix(nsid.String(), group) {
				// ignoring other NSIDs
				continue
			}
			if rec.Value == nil {
				return fmt.Errorf("missing record value: %s", nsid)
			}

			fpath := pathForNSID(cmd, nsid)
			if !cmd.Bool("update") {
				_, err := os.Stat(fpath)
				if err == nil {
					return fmt.Errorf("output file already exists: %s", fpath)
				}
			}
			if err := writeLexiconFile(ctx, cmd, nsid, fpath, *rec.Value); err != nil {
				return nil
			}
		}
		if resp.Cursor != nil && *resp.Cursor != "" {
			cursor = *resp.Cursor
		} else {
			break
		}
	}
	return nil
}
