package main

import (
	"context"
	"fmt"
	"os"

	_ "github.com/joho/godotenv/autoload"

	"github.com/earthboundkid/versioninfo/v2"
	"github.com/urfave/cli/v3"
)

func main() {
	err := run(os.Args)
	if err == ErrLintFailures {
		os.Exit(1)
	} else if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(-1)
	}
}

func run(args []string) error {

	app := cli.Command{
		Name:        "glot",
		Usage:       "ATProto Lexicon Schema Tool",
		Description: "Generic utility for working AT Lexicon schema files: fetching and updating existing public schemas; development and maintenance of new schemas; synchronization with the live network.\nFor more about AT Lexicon language see: https://atproto.com/specs/lexicon",
		Version:     versioninfo.Short(),
	}
	app.Commands = []*cli.Command{
		cmdLexLint,
		cmdLexPull,
		cmdLexStatus,
		cmdLexDiff,
		cmdLexBreaking,
		cmdLexNew,
		cmdLexPublish,
		cmdLexUnpublish,
		cmdLexCheckDNS,
		cmdLexCodegen,
	}
	return app.Run(context.Background(), args)
}
