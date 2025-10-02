package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/bluesky-social/indigo/atproto/lexicon"
	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/urfave/cli/v3"
)

var (
	// internal error used to set non-zero return code (but not print separately)
	ErrLintFailures = errors.New("linting issues detected")
)

var cmdLint = &cli.Command{
	Name:        "lint",
	Usage:       "check schema syntax, best practices, and style",
	Description: "Parses lexicon schemas (JSON files) from disk and checks various style and best practice rules. Summarizes status for each file.\nOperates on entire ./lexicons/ directory unless specific files or directories are provided.",
	ArgsUsage:   `<file-or-dir>*`,
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "lexicons-dir",
			Value:   "./lexicons/",
			Usage:   "base directory for project Lexicon files",
			Sources: cli.EnvVars("LEXICONS_DIR"),
		},
		&cli.BoolFlag{
			Name:  "json",
			Usage: "output structured JSON",
		},
	},
	Action: runLint,
}

func runLint(ctx context.Context, cmd *cli.Command) error {
	paths := cmd.Args().Slice()
	if !cmd.Args().Present() {
		paths = []string{cmd.String("lexicons-dir")}
		_, err := os.Stat(paths[0])
		if err != nil {
			return fmt.Errorf("no path arguments specified and default lexicon directory not found\n%w", err)
		}
	}

	// TODO: load up entire directory in to a catalog? or have a "linter" struct?

	slog.Debug("starting lint run")
	anyFailures := false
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
				err = lintFilePath(ctx, cmd, fp)
				if err == ErrLintFailures {
					anyFailures = true
					return nil
				}
				return err
			}); err != nil {
				return err
			}
			continue
		}
		if err := lintFilePath(ctx, cmd, p); err != nil {
			if err == ErrLintFailures {
				anyFailures = true
			} else {
				return err
			}
		}
	}
	if anyFailures {
		return ErrLintFailures
	}
	return nil
}

func lintFilePath(ctx context.Context, cmd *cli.Command, p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}

	// parse file regularly
	// TODO: use json/v2 when available for case-sensitivity
	var sf lexicon.SchemaFile

	// two-part parsing before looking at errors
	err = json.Unmarshal(b, &sf)
	if err == nil {
		err = sf.FinishParse()
	}
	if err != nil {
		iss := LintIssue{
			FilePath: p,
			//NSID
			LintLevel:       "error",
			LintName:        "schema-json-parse",
			LintDescription: "parsing schema JSON file",
			Message:         err.Error(),
		}
		if cmd.Bool("json") {
			b, err := json.Marshal(iss)
			if err != nil {
				return nil
			}
			fmt.Println(string(b))
		} else {
			fmt.Printf(" 🔴 %s\n", p)
			fmt.Printf("    [%s]: %s\n", iss.LintName, iss.Message)
		}
		return ErrLintFailures
	}

	issues := lintSchemaFile(p, sf)

	// check for unknown fields (more strict, as a lint/warning)
	var unknownSF lexicon.SchemaFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&unknownSF); err != nil {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            syntax.NSID(sf.ID),
			LintLevel:       "warn",
			LintName:        "unexpected-field",
			LintDescription: "schema JSON contains unexpected data",
			Message:         err.Error(),
		})
	}

	if cmd.Bool("json") {
		for _, iss := range issues {
			b, err := json.Marshal(iss)
			if err != nil {
				return nil
			}
			fmt.Println(string(b))
		}
	} else {
		if len(issues) == 0 {
			fmt.Printf(" 🟢 %s\n", p)
		} else {
			fmt.Printf(" 🟡 %s\n", p)
			for _, iss := range issues {
				fmt.Printf("    [%s]: %s\n", iss.LintName, iss.Message)
			}
		}
	}
	if len(issues) > 0 {
		return ErrLintFailures
	}
	return nil
}

type LintIssue struct {
	FilePath        string      `json:"file-path,omitempty"`
	NSID            syntax.NSID `json:"nsid,omitempty"`
	LintLevel       string      `json:"lint-level,omitempty"`
	LintName        string      `json:"lint-name,omitempty"`
	LintDescription string      `json:"lint-description,omitempty"`
	Message         string      `json:"message,omitempty"`
}

var schemaNameRegex = regexp.MustCompile(`^[a-zA-Z]([a-zA-Z0-9]{0,255})?$`)

func checkSchemaName(raw string) error {
	if raw == "" {
		return errors.New("empty name")
	}
	if len(raw) > 255 {
		return errors.New("name is too long (255 chars max)")
	}
	if !schemaNameRegex.MatchString(raw) {
		return errors.New("name doesn't match recommended syntax/characters")
	}
	return nil
}

func lintSchemaFile(p string, sf lexicon.SchemaFile) []LintIssue {
	issues := []LintIssue{}

	nsid, err := syntax.ParseNSID(sf.ID)
	if err != nil {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            syntax.NSID(sf.ID),
			LintLevel:       "error",
			LintName:        "invalid-nsid",
			LintDescription: "schema file declares NSID with invalid syntax",
			Message:         fmt.Sprintf("NSID string: %s", sf.ID),
		})
	}
	if nsid == "" {
		nsid = syntax.NSID(sf.ID)
	}
	if sf.Lexicon != 1 {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            nsid,
			LintLevel:       "error",
			LintName:        "lexicon-version",
			LintDescription: "unsupported Lexicon language version",
			Message:         fmt.Sprintf("found version: %d", sf.Lexicon),
		})
		return issues
	}

	for defname, def := range sf.Defs {
		defiss := lintSchemaDef(p, nsid, defname, def)
		if len(defiss) > 0 {
			issues = append(issues, defiss...)
		}
	}

	return issues
}

func lintSchemaDef(p string, nsid syntax.NSID, defname string, def lexicon.SchemaDef) []LintIssue {
	issues := []LintIssue{}

	// missing description issue, in case it is needed
	missingDesc := func() LintIssue {
		return LintIssue{
			FilePath:        p,
			NSID:            nsid,
			LintLevel:       "warn",
			LintName:        "missing-primary-description",
			LintDescription: "primary types (record, query, procedure, subscription, permission-set) should include a description",
			Message:         "primary type missing a description",
		}
	}

	if err := def.CheckSchema(); err != nil {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            nsid,
			LintLevel:       "error",
			LintName:        "lexicon-schema",
			LintDescription: "basic structure schema checks (additional errors may be collapsed)",
			Message:         err.Error(),
		})
	}

	if err := checkSchemaName(defname); err != nil {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            nsid,
			LintLevel:       "warn",
			LintName:        "def-name-syntax",
			LintDescription: "definition name does not follow syntax guidance",
			Message:         fmt.Sprintf("%s: %s", err.Error(), defname),
		})
	}

	if nsid.Name() == "defs" && defname == "main" {
		issues = append(issues, LintIssue{
			FilePath:        p,
			NSID:            nsid,
			LintLevel:       "warn",
			LintName:        "defs-main-definition",
			LintDescription: "defs schemas should not have a 'main'",
			Message:         "defs schemas should not have a 'main'",
		})
	}

	switch def.Inner.(type) {
	case lexicon.SchemaRecord, lexicon.SchemaQuery, lexicon.SchemaProcedure, lexicon.SchemaSubscription, lexicon.SchemaPermissionSet:
		if defname != "main" {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "error",
				LintName:        "non-main-primary",
				LintDescription: "primary types (record, query, procedure, subscription, permission-set) must be 'main' definition",
				Message:         fmt.Sprintf("primary definition types must be 'main': %s", defname),
			})
		}
	}

	switch v := def.Inner.(type) {
	case lexicon.SchemaRecord:
		if v.Description == nil || *v.Description == "" {
			issues = append(issues, missingDesc())
		}
		reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: v.Record})
		if len(reciss) > 0 {
			issues = append(issues, reciss...)
		}
	case lexicon.SchemaQuery:
		if v.Description == nil || *v.Description == "" {
			issues = append(issues, missingDesc())
		}
		if v.Parameters != nil {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Parameters})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		if v.Output == nil {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "warn",
				LintName:        "endpoint-output-undefined",
				LintDescription: "API endpoints should define an output (even if empty)",
				Message:         "missing output definition",
			})
		} else {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Output})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		// TODO: error names
	case lexicon.SchemaProcedure:
		if v.Description == nil || *v.Description == "" {
			issues = append(issues, missingDesc())
		}
		if v.Parameters != nil {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Parameters})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		if v.Input != nil {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Input})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		if v.Output == nil {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "warn",
				LintName:        "endpoint-output-undefined",
				LintDescription: "API endpoints should define an output (even if empty)",
				Message:         "missing output definition",
			})
		} else {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Output})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		// TODO: error names
	case lexicon.SchemaSubscription:
		if v.Description == nil || *v.Description == "" {
			issues = append(issues, missingDesc())
		}
		if v.Parameters != nil {
			reciss := lintSchemaRecursive(p, nsid, lexicon.SchemaDef{Inner: *v.Parameters})
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		if v.Message != nil {
			// TODO: v.Message.Schema must be a union (CheckSchema verified this). and must only have local references (same file), and should have at least one defined
			reciss := lintSchemaRecursive(p, nsid, v.Message.Schema)
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		} else {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "warn",
				LintName:        "subscription-no-messages",
				LintDescription: "no subscription message types defined",
				Message:         "no subscription message types defined",
			})
		}
		// TODO: at least one message type
	case lexicon.SchemaPermissionSet:
		if v.Title == nil || *v.Title == "" {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "warn",
				LintName:        "permissionset-no-title",
				LintDescription: "permission sets should include a title",
				Message:         "missing title",
			})
		}
		// TODO: missing detail
		// TODO: translated descriptions?
		if len(v.Permissions) == 0 {
			issues = append(issues, LintIssue{
				FilePath:        p,
				NSID:            nsid,
				LintLevel:       "warn",
				LintName:        "permissionset-no-permissions",
				LintDescription: "permission sets should define at least one permission",
				Message:         "empty permission set",
			})
		}
		for _, perm := range v.Permissions {
			// TODO: any lints on permissions?
			_ = perm
		}
	case lexicon.SchemaPermission, lexicon.SchemaNull, lexicon.SchemaBoolean, lexicon.SchemaInteger, lexicon.SchemaString, lexicon.SchemaBytes, lexicon.SchemaCIDLink, lexicon.SchemaArray, lexicon.SchemaObject, lexicon.SchemaBlob, lexicon.SchemaToken, lexicon.SchemaRef, lexicon.SchemaUnion, lexicon.SchemaUnknown:
		reciss := lintSchemaRecursive(p, nsid, def)
		if len(reciss) > 0 {
			issues = append(issues, reciss...)
		}
	default:
		slog.Info("no lint rules for top-level schema definition type", "type", fmt.Sprintf("%T", def.Inner))
	}
	return issues
}

func lintSchemaRecursive(p string, nsid syntax.NSID, def lexicon.SchemaDef) []LintIssue {
	issues := []LintIssue{}

	switch v := def.Inner.(type) {
	case lexicon.SchemaPermission:
		// TODO: anything?
	case lexicon.SchemaNull:
		// pass
	case lexicon.SchemaBoolean:
		// TODO: default true
		// TODO: both default and const
	case lexicon.SchemaInteger:
		// TODO: both default and const
	case lexicon.SchemaString:
		// TODO: no format and no max length
		// TODO: format and length limits
		// TODO: grapheme limit set, and maxlen either too low or not set
		// TODO: very large max size
		// TODO: format=handle strings within an record type
	case lexicon.SchemaBytes:
		// TODO: very large max size
	case lexicon.SchemaCIDLink:
		// pass
	case lexicon.SchemaArray:
		reciss := lintSchemaRecursive(p, nsid, v.Items)
		if len(reciss) > 0 {
			issues = append(issues, reciss...)
		}
	case lexicon.SchemaObject:
		// NOTE: CheckSchema already verifies that nullable and required are valid against property keys
		for _, propdef := range v.Properties {
			reciss := lintSchemaRecursive(p, nsid, propdef)
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
			// TODO: property name syntax
		}
		for _, k := range v.Nullable {
			if !slices.Contains(v.Required, k) {
				issues = append(issues, LintIssue{
					FilePath:        p,
					NSID:            nsid,
					LintLevel:       "warn",
					LintName:        "nullable-and-optional",
					LintDescription: "object properties should not be both optional and nullable",
					Message:         fmt.Sprintf("field is both nullable and optional: %s", k),
				})
			}
		}
	case lexicon.SchemaBlob:
		// pass
	case lexicon.SchemaParams:
		// NOTE: CheckSchema already verifies that required are valid against property keys
		for _, propdef := range v.Properties {
			reciss := lintSchemaRecursive(p, nsid, propdef)
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
			// TODO: property name syntax
		}
	case lexicon.SchemaToken:
		// pass
	case lexicon.SchemaRef:
		// TODO: resolve? locally vs globally?
	case lexicon.SchemaUnion:
		// TODO: open vs closed?
		// TODO: check that refs actually resolve?
	case lexicon.SchemaUnknown:
		// pass
	case lexicon.SchemaBody:
		if v.Schema != nil {
			// NOTE: CheckSchema already verified that v.Schema is an object, ref, or union
			reciss := lintSchemaRecursive(p, nsid, *v.Schema)
			if len(reciss) > 0 {
				issues = append(issues, reciss...)
			}
		}
		// TODO: empty/invalid Encoding (mimetype)
	default:
		slog.Info("no lint rules for recursive schema type", "type", fmt.Sprintf("%T", def.Inner), "nsid", nsid)
	}

	return issues
}
