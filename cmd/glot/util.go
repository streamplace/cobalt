package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/urfave/cli/v3"
)

var (
	schemaNSID = syntax.NSID("com.atproto.lexicon.schema")
)

func nsidGroup(nsid syntax.NSID) string {
	parts := strings.Split(string(nsid), ".")
	g := strings.Join(parts[0:len(parts)-1], ".") + "."
	return g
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

func pathForNSID(cmd *cli.Command, nsid syntax.NSID) string {

	odir := cmd.String("output-dir")
	if odir != "" {
		return path.Join(odir, nsid.Name()+".json")
	}

	base := cmd.String("lexicons-dir")
	sub := strings.ReplaceAll(nsid.String(), ".", "/")
	return path.Join(base, sub+".json")
}
