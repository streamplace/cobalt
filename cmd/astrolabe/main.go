package main

import (
	"context"
	"fmt"
	slogging "log/slog"
	"os"

	_ "github.com/joho/godotenv/autoload"

	"github.com/earthboundkid/versioninfo/v2"
	"github.com/urfave/cli/v3"
)

var (
	slog    = slogging.New(slogging.NewJSONHandler(os.Stdout, nil))
	version = versioninfo.Short()
)

func main() {
	if err := run(os.Args); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(-1)
	}
}

func run(args []string) error {

	app := cli.Command{
		Name:  "astrolabe",
		Usage: "public web interface to explore atproto network content",
	}

	app.Commands = []*cli.Command{
		&cli.Command{
			Name:   "serve",
			Usage:  "run the server",
			Action: serve,
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:     "bind",
					Usage:    "Specify the local IP/port to bind to",
					Required: false,
					Value:    ":8400",
					Sources:  cli.EnvVars("ASTROLABE_BIND"),
				},
				&cli.BoolFlag{
					Name:     "debug",
					Usage:    "Enable debug mode",
					Value:    false,
					Required: false,
					Sources:  cli.EnvVars("DEBUG"),
				},
			},
		},
		&cli.Command{
			Name:  "version",
			Usage: "print version",
			Action: func(ctx context.Context, cmd *cli.Command) error {
				fmt.Println(version)
				return nil
			},
		},
	}

	return app.Run(context.Background(), args)
}
