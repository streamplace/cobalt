package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	_ "github.com/joho/godotenv/autoload"

	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/earthboundkid/versioninfo/v2"
	"github.com/urfave/cli/v3"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var (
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
		Name:  "lexidex",
		Usage: "atproto Lexicon index and schema browser",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "sqlite-path",
				Usage:   "Database file path",
				Value:   "./lexidex.sqlite",
				Sources: cli.EnvVars("LEXIDEX_SQLITE_PATH"),
			},
			&cli.StringFlag{
				Name:    "jetstream-host",
				Usage:   "URL (scheme, host, path) to jetstream host for firehose consumption",
				Value:   "wss://jetstream2.us-west.bsky.network/subscribe",
				Sources: cli.EnvVars("LEXIDEX_JETSTREAM_HOST"),
			},
		},
	}

	app.Commands = []*cli.Command{
		&cli.Command{
			Name:   "serve",
			Usage:  "run the server",
			Action: runServe,
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:     "bind",
					Usage:    "Specify the local IP/port to bind to",
					Required: false,
					Value:    ":8500",
					Sources:  cli.EnvVars("LEXIDEX_BIND"),
				},
			},
		},
		&cli.Command{
			Name:   "crawl",
			Usage:  "crawl a single NSID",
			Action: runCrawl,
		},
		&cli.Command{
			Name:   "load-dir",
			Usage:  "load lexicons from a local file directory",
			Action: runLoadDir,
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

func runServe(ctx context.Context, cmd *cli.Command) error {
	srv, err := NewWebServer(ctx, cmd)
	if err != nil {
		return err
	}
	RunAllMigrations(srv.db)

	srv.RunWeb()
	srv.RunConsumer()
	return srv.RunSignalHandler()
}

func runCrawl(ctx context.Context, cmd *cli.Command) error {

	s := cmd.Args().First()
	if s == "" {
		return fmt.Errorf("need to provide Lexicon NSID as an argument")
	}
	nsid, err := syntax.ParseNSID(s)
	if err != nil {
		return err
	}

	db, err := gorm.Open(sqlite.Open(cmd.String("sqlite-path")))
	if err != nil {
		return fmt.Errorf("failed to open db: %w", err)
	}

	RunAllMigrations(db)
	return CrawlLexicon(ctx, db, nsid, "cli")
}

func runLoadDir(ctx context.Context, cmd *cli.Command) error {

	p := cmd.Args().First()
	if p == "" {
		return fmt.Errorf("need to provide directory path as an argument")
	}

	db, err := gorm.Open(sqlite.Open(cmd.String("sqlite-path")))
	if err != nil {
		return fmt.Errorf("failed to open db: %w", err)
	}
	RunAllMigrations(db)
	return LoadDirectory(ctx, db, p)
}
