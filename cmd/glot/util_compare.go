package main

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/urfave/cli/v3"
)

func runComparisons(ctx context.Context, cmd *cli.Command, comp func(ctx context.Context, cmd *cli.Command, nsid syntax.NSID, localJSON, remoteJSON json.RawMessage) error) error {

	// collect all NSID/path mappings
	localSchemas, err := collectSchemaJSON(cmd)
	if err != nil {
		return err
	}
	remoteSchemas := map[syntax.NSID]json.RawMessage{}

	localGroups := map[string]bool{}
	allNSIDMap := map[syntax.NSID]bool{}
	for k := range localSchemas {
		g := nsidGroup(k)
		localGroups[g] = true
		allNSIDMap[k] = true
	}

	for g := range localGroups {
		if err := resolveLexiconGroup(ctx, cmd, g, &remoteSchemas); err != nil {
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
