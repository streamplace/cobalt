package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path"

	"github.com/bluesky-social/indigo/atproto/lexicon"
	"tangled.org/bnewbold.net/cobalt/lex/lexgen"

	"github.com/urfave/cli/v3"
	"golang.org/x/tools/imports"
)

var cmdLexCodegen = &cli.Command{
	Name:        "codegen",
	Usage:       "output Go code (types) for indicated lexicon schemas",
	Description: "Enumerates all local lexicons (JSON files), and outputs Go source file for each.\nOperates on entire ./lexicons/ directory unless specific files or directories are provided.",
	ArgsUsage:   `<file-or-dir>*`,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "lexicons-dir",
			Value:   "lexicons/",
			Usage:   "base directory for project Lexicon files",
			Sources: cli.EnvVars("LEXICONS_DIR"),
		},
		&cli.StringFlag{
			Name:    "output-dir",
			Value:   "./codegen-output/",
			Usage:   "base directory for output packages",
			Sources: cli.EnvVars("OUTPUT_DIR"),
		},
		&cli.BoolFlag{
			Name:  "no-imports-tidy",
			Usage: "skip cleanup of go imports in writen output",
		},
		&cli.BoolFlag{
			Name:  "streamplace",
			Usage: "use the Streamplace go-dasl codegen profile (pkg/lex value types, DRISL CBOR adapters)",
		},
		&cli.BoolFlag{
			Name:  "legacy-mode",
			Usage: "use the legacy (cmd/lexgen-compatible) codegen profile",
		},
	},
	Action: runLexCodegen,
}

func runLexCodegen(ctx context.Context, cmd *cli.Command) error {

	// enumerate lexicon JSON file paths
	filePaths, err := collectPaths(cmd)
	if err != nil {
		return err
	}

	// construct full catalog of local schemas
	cat, err := collectCatalog(cmd)
	if err != nil {
		return err
	}

	anyFailures := false
	for _, p := range filePaths {
		if err := genFile(ctx, cmd, cat, p); err != nil {
			fmt.Printf(" 🟠 %s\n", p)
			fmt.Printf(" [failed]: %s\n", err)
			anyFailures = true
			continue
		}
		fmt.Printf(" 🟢 %s\n", p)
	}
	if anyFailures {
		return fmt.Errorf("some codegen failed")
	}
	return nil
}

func genFile(ctx context.Context, cmd *cli.Command, cat lexicon.Catalog, p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("failed to read lexicon schema from disk (%s): %w", p, err)
	}

	// parse file regularly
	// NOTE: use json/v2 when it stabilizes for case-sensitivity
	var sf lexicon.SchemaFile

	err = json.Unmarshal(b, &sf)
	if err == nil {
		err = sf.FinishParse()
	}
	if err == nil {
		err = sf.CheckSchema()
	}
	if err != nil {
		return fmt.Errorf("failed to parse lexicon schema from disk (%s): %w", p, err)
	}

	flat, err := lexgen.FlattenSchemaFile(&sf)
	if err != nil {
		return fmt.Errorf("internal codegen flattening error (%s): %w", p, err)
	}

	cfg := lexgen.NewGenConfig()
	if cmd.Bool("streamplace") {
		cfg = lexgen.StreamplaceConfig()
	} else if cmd.Bool("legacy-mode") {
		cfg = lexgen.LegacyConfig()
	}

	buf := new(bytes.Buffer)
	gen := lexgen.CodeGenerator{
		Config: cfg,
		Lex:    flat,
		Cat:    cat,
		Out:    buf,
	}
	if err := gen.WriteLexicon(); err != nil {
		return fmt.Errorf("failed to format codegen output (%s): %w", p, err)
	}

	outPath := path.Join(cmd.String("output-dir"), gen.PkgName(), gen.FileName())
	if err := os.MkdirAll(path.Dir(outPath), 0755); err != nil {
		return err
	}

	if !cmd.Bool("no-imports-tidy") {
		// NOTE: processing imports per file gets slow if imports are missing
		fmtOpts := imports.Options{
			Comments:  true,
			TabIndent: false,
			TabWidth:  4,
		}
		formatted, err := imports.Process(outPath, buf.Bytes(), &fmtOpts)
		if err != nil {
			return fmt.Errorf("failed to format codegen output (%s): %w", p, err)
		}
		return os.WriteFile(outPath, formatted, 0644)
	} else {
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			return fmt.Errorf("failed to format codegen output (%s): %w", p, err)
		}
		return os.WriteFile(outPath, formatted, 0644)
	}
}
