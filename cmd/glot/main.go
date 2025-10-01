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
		Name:    "glot",
		Usage:   "AT Lexicon Tool",
		Version: versioninfo.Short(),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "log-level",
				Usage:   "log verbosity level (eg: warn, info, debug)",
				Sources: cli.EnvVars("GLOT_LOG_LEVEL", "GO_LOG_LEVEL", "LOG_LEVEL"),
			},
		},
	}
	app.Commands = []*cli.Command{
		cmdLint,
		cmdPull,
		cmdStatus,
		cmdDiff,
		cmdCompat,
	}
	return app.Run(context.Background(), args)
}
