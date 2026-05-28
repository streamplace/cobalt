package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/joho/godotenv/autoload"

	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/util/cliutil"
	"github.com/earthboundkid/versioninfo/v2"
	"github.com/urfave/cli/v3"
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
		Name:  "labelmaker",
		Usage: "minimal atproto labeling service",
		Commands: []*cli.Command{
			&cli.Command{
				Name:   "serve",
				Usage:  "run the service",
				Action: runServe,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "db-url",
						Usage:   "database connection string for relay database",
						Value:   "sqlite://data/labelmaker.sqlite",
						Sources: cli.EnvVars("DATABASE_URL"),
					},
					&cli.StringFlag{
						Name:     "bind",
						Usage:    "Specify the local IP/port to bind to",
						Required: false,
						Value:    ":8484",
						Sources:  cli.EnvVars("LABELMAKER_BIND"),
					},
					&cli.StringFlag{
						Name:     "service-did",
						Usage:    "service DID that the labeler operates as",
						Required: true,
						Sources:  cli.EnvVars("LABELMAKER_DID"),
					},
					&cli.StringSliceFlag{
						Name:    "auth-did",
						Usage:   "accounts which are authorized to create/negate labels",
						Sources: cli.EnvVars("LABELMAKER_AUTH_DIDS"),
					},
					&cli.StringFlag{
						Name:     "signing-key",
						Usage:    "private cryptographic key used for label signing (as multibase)",
						Required: true,
						Sources:  cli.EnvVars("LABELMAKER_SIGNING_KEY_SECRET"),
					},
					&cli.StringFlag{
						Name:    "admin-password",
						Usage:   "secret password for admin auth (HTTP Basic, user 'admin')",
						Sources: cli.EnvVars("LABELMAKER_ADMIN_PASSWORD"),
					},
				},
			},
		},
	}

	return app.Run(context.Background(), args)
}

func runServe(ctx context.Context, cmd *cli.Command) error {

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{}))
	slog.SetDefault(logger)

	did, err := syntax.ParseDID(cmd.String("service-did"))
	if err != nil {
		return err
	}
	authDIDs := []syntax.DID{}
	for _, raw := range cmd.StringSlice("auth-did") {
		d, err := syntax.ParseDID(raw)
		if err != nil {
			return err
		}
		authDIDs = append(authDIDs, d)
	}

	signingKey, err := atcrypto.ParsePrivateMultibase(cmd.String("signing-key"))
	if err != nil {
		return err
	}

	dburl := cmd.String("db-url")
	db, err := cliutil.SetupDatabase(dburl, 20)
	if err != nil {
		return err
	}

	srv, err := NewServer(db, signingKey, did, authDIDs, cmd.String("admin-password"))
	if err != nil {
		return err
	}

	// signal handler for graceful shutdown
	go func() {
		sigint := make(chan os.Signal, 1)
		signal.Notify(sigint, os.Interrupt, syscall.SIGTERM)
		<-sigint
		srv.Logger.Info("caught signal, shutting down")
		srv.Shutdown()
	}()

	bind := cmd.String("bind")
	srv.Logger.Info("starting API server", "bind", bind)
	go srv.RunBroker()
	srv.RunAPI(cmd.String("bind"))

	return nil
}
