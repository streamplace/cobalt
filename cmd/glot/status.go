package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/bluesky-social/indigo/api/agnostic"
	"github.com/bluesky-social/indigo/atproto/client"
	"github.com/bluesky-social/indigo/atproto/data"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/urfave/cli/v3"
)

var cmdStatus = &cli.Command{
	Name:        "status",
	Usage:       "check if local lexicons are in-sync with live network",
	Description: "Enumerates all local lexicons (JSON files), and checks for changes against the live network\nWill detect new published lexicons under a known lexicon group, but will not discover new groups under the same domain prefix.\nOperates on entire ./lexicons/ directory unless specific files or directories are provided.",
	ArgsUsage:   `<file-or-dir>*`,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "lexicons-dir",
			Value:   "./lexicons/",
			Usage:   "base directory for project Lexicon files",
			Sources: cli.EnvVars("LEXICONS_DIR"),
		},
	},
	Action: runStatus,
}

func loadSchemaPath(fpath string) (syntax.NSID, *json.RawMessage, error) {
	b, err := os.ReadFile(fpath)
	if err != nil {
		return "", nil, err
	}

	// parse file to check for errors
	// TODO: use json/v2 when available for case-sensitivity
	var sf lexicon.SchemaFile
	err = json.Unmarshal(b, &sf)
	if err == nil {
		err = sf.FinishParse()
	}
	if err == nil {
		err = sf.CheckSchema()
	}
	if err != nil {
		return "", nil, err
	}

	var rec json.RawMessage
	if err := json.Unmarshal(b, &rec); err != nil {
		return "", nil, err
	}
	return syntax.NSID(sf.ID), &rec, nil
}

func runStatus(ctx context.Context, cmd *cli.Command) error {
	return compareSchemas(ctx, cmd, statusCompare)
}

func statusCompare(ctx context.Context, cmd *cli.Command, nsid syntax.NSID, localJSON, remoteJSON json.RawMessage) error {

	// new remote schema (missing local)
	if localJSON == nil {
		fmt.Printf(" ⭕ %s\n", nsid)
		return nil
	}

	// new unpublished local schema
	if remoteJSON == nil {
		fmt.Printf(" 🟠 %s\n", nsid)
		return nil
	}

	local, err := data.UnmarshalJSON(localJSON)
	if err != nil {
		return err
	}
	remote, err := data.UnmarshalJSON(remoteJSON)
	if err != nil {
		return err
	}
	delete(local, "$type")
	delete(remote, "$type")
	if reflect.DeepEqual(local, remote) {
		fmt.Printf(" 🟢 %s\n", nsid)
	} else {
		fmt.Printf(" 🟣 %s\n", nsid)
	}
	return nil
}

func compareSchemas(ctx context.Context, cmd *cli.Command, comp func(ctx context.Context, cmd *cli.Command, nsid syntax.NSID, localJSON, remoteJSON json.RawMessage) error) error {
	paths := cmd.Args().Slice()
	if !cmd.Args().Present() {
		paths = []string{cmd.String("lexicons-dir")}
		_, err := os.Stat(paths[0])
		if err != nil {
			return fmt.Errorf("no path arguments specified and default lexicon directory not found\n%w", err)
		}
	}

	// collect all NSID/path mappings
	localSchemas := map[syntax.NSID]json.RawMessage{}
	remoteSchemas := map[syntax.NSID]json.RawMessage{}

	for _, p := range paths {
		finfo, err := os.Stat(p)
		if err != nil {
			return fmt.Errorf("failed loading %s: %w", p, err)
		}
		if finfo.IsDir() {
			if err := filepath.WalkDir(p, func(fp string, d fs.DirEntry, err error) error {
				if d.IsDir() || path.Ext(fp) != ".json" {
					return nil
				}
				nsid, rec, err := loadSchemaPath(fp)
				if err != nil {
					return err
				}
				localSchemas[nsid] = *rec
				return nil
			}); err != nil {
				return err
			}
			continue
		}
		nsid, rec, err := loadSchemaPath(p)
		if err != nil {
			return err
		}
		localSchemas[nsid] = *rec
	}

	localGroups := map[string]bool{}
	allNSIDMap := map[syntax.NSID]bool{}
	for k := range localSchemas {
		g := nsidGroup(k)
		localGroups[g] = true
		allNSIDMap[k] = true
	}

	for g := range localGroups {
		if err := fetchLexiconGroup(ctx, cmd, g, &remoteSchemas); err != nil {
			return err
		}
	}

	for k := range remoteSchemas {
		allNSIDMap[k] = true
	}
	allNSID := []string{}
	for k := range allNSIDMap {
		allNSID = append(allNSID, string(k))
	}
	sort.Strings(allNSID)

	anyFailures := false
	for _, k := range allNSID {
		nsid := syntax.NSID(k)
		if err := comp(ctx, cmd, nsid, localSchemas[nsid], remoteSchemas[nsid]); err != nil {
			if err != ErrLintFailures {
				return err
			}
			anyFailures = true
		}
	}

	if anyFailures {
		return ErrLintFailures
	}
	return nil
}

func fetchLexiconGroup(ctx context.Context, cmd *cli.Command, group string, remote *map[syntax.NSID]json.RawMessage) error {

	slog.Debug("trying to load NSID group", "group", group)

	// TODO: netclient support for listing records
	dir := identity.BaseDirectory{}
	did, err := dir.ResolveNSID(ctx, syntax.NSID(group+"name"))
	if err != nil {
		// if NSID isn't registered, just skip comparison
		slog.Warn("skipping NSID pattern which did not resolve", "group", group)
		return nil
	}
	ident, err := dir.LookupDID(ctx, did)
	if err != nil {
		return err
	}
	c := client.NewAPIClient(ident.PDSEndpoint())

	cursor := ""
	for {
		// collection string, cursor string, limit int64, repo string, reverse bool
		resp, err := agnostic.RepoListRecords(ctx, c, schemaNSID.String(), cursor, 100, ident.DID.String(), false)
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

			// parse file to check for errors
			// TODO: use json/v2 when available for case-sensitivity
			var sf lexicon.SchemaFile
			err = json.Unmarshal(*rec.Value, &sf)
			if err == nil {
				err = sf.FinishParse()
			}
			if err == nil {
				err = sf.CheckSchema()
			}
			if err != nil {
				return fmt.Errorf("invalid lexicon schema record (%s): %w", nsid, err)
			}

			(*remote)[nsid] = *rec.Value

		}
		if resp.Cursor != nil && *resp.Cursor != "" {
			cursor = *resp.Cursor
		} else {
			break
		}
	}
	return nil
}
