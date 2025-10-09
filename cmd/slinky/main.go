package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/repo"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"tangled.sh/bnewbold.net/cobalt/atproto/netclient"

	"github.com/ipfs/go-cid"
	"github.com/urfave/cli/v3"
)

func userAgent() string {
	return "cobalt-slinky"
}

func main() {
	app := cli.Command{
		Name:  "slinky",
		Usage: "minimal atproto network dump/backfill tool",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "relay-host",
				Usage:   "relay (and collectiondir) host, including URL scheme",
				Value:   "https://relay1.us-west.bsky.network",
				Sources: cli.EnvVars("ATP_RELAY_HOST", "RELAY_HOST"),
			},
			&cli.IntFlag{
				Name:    "jobs",
				Aliases: []string{"j"},
				Usage:   "worker concurrency",
				Value:   4,
			},
		},
	}
	app.Commands = []*cli.Command{
		{
			Name:      "dump-record",
			Usage:     "enumerates and prints all instances of a specific record (collection+rkey)",
			ArgsUsage: "<collection>",
			Action:    runDumpRecord,
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:  "rkey",
					Usage: "fixed record key",
					Value: "self",
				},
			},
		},
		{
			Name:      "dump-collection",
			Usage:     "enumerates and prints all records of a given type in the network",
			ArgsUsage: "<collection>",
			Action:    runDumpCollection,
		},
	}

	// default logging to stderr
	h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(h))

	if err := app.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(-1)
	}
}

// TODO: error handling (errgroup?)
func enumerateAccounts(cmd *cli.Command, collection syntax.NSID, tasks chan syntax.DID) error {
	ctx := context.Background()
	slog.Info("enumerating accounts", "collection", collection)
	defer close(tasks)

	c := atclient.NewAPIClient(cmd.String("relay-host"))
	c.Headers.Set("User-Agent", userAgent())
	// TODO: robust HTTP client (retries, longer timeout)

	cursor := ""
	for {
		page, err := comatproto.SyncListReposByCollection(ctx, c, collection.String(), cursor, 0)
		if err != nil {
			slog.Error("enumerating accounts", "host", c.Host, "cursor", cursor, "err", err)
			return err
		}

		for _, row := range page.Repos {
			did, err := syntax.ParseDID(row.Did)
			if err != nil {
				slog.Warn("invalid DID syntax in enumeration", "did", row.Did, "err", err)
				continue
			}
			tasks <- did
		}

		if page.Cursor == nil || *page.Cursor == "" || *page.Cursor == cursor {
			break
		}
		cursor = *page.Cursor
	}
	return nil
}

type RecordLine struct {
	Value      json.RawMessage  `json:"value"`
	DID        syntax.DID       `json:"did"`
	Collection syntax.NSID      `json:"collection"`
	RecordKey  syntax.RecordKey `json:"rkey"`
	CID        syntax.CID       `json:"cid"`
}

func runDumpRecord(ctx context.Context, cmd *cli.Command) error {

	if cmd.Args().First() == "" {
		return fmt.Errorf("need to provide collection as an argument")
	}
	collection, err := syntax.ParseNSID(cmd.Args().First())
	if err != nil {
		return err
	}

	rkey, err := syntax.ParseRecordKey(cmd.String("rkey"))
	if err != nil {
		return err
	}

	nc := netclient.NewNetClient()
	nc.UserAgent = userAgent()

	tasks := make(chan syntax.DID, 5000)
	wg := sync.WaitGroup{}
	for range cmd.Int("jobs") {
		wg.Add(1)
		go func() {
			ctx := context.Background()
			defer wg.Done()
			for did := range tasks {
				var rec json.RawMessage
				recCID, err := nc.GetRecord(ctx, did, collection, rkey, &rec)
				if err != nil {
					slog.Error("failed fetching record from PDS", "did", did, "collection", collection, "rkey", rkey, "err", err)
					continue
				}

				line := RecordLine{
					Value:      rec,
					DID:        did,
					Collection: collection,
					RecordKey:  rkey,
					CID:        recCID,
				}

				b, err := json.Marshal(line)
				if err != nil {
					slog.Error("failed serializing JSON", "err", err)
					continue
				}
				fmt.Println(string(b))
			}
		}()
	}

	go enumerateAccounts(cmd, collection, tasks)

	wg.Wait()

	return nil
}

func runDumpCollection(ctx context.Context, cmd *cli.Command) error {

	if cmd.Args().First() == "" {
		return fmt.Errorf("need to provide collection as an argument")
	}
	collection, err := syntax.ParseNSID(cmd.Args().First())
	if err != nil {
		return err
	}

	nc := netclient.NewNetClient()
	nc.UserAgent = userAgent()

	tasks := make(chan syntax.DID, 5000)
	wg := sync.WaitGroup{}
	for range cmd.Int("jobs") {
		wg.Add(1)
		go func() {
			ctx := context.Background()
			defer wg.Done()
			for did := range tasks {

				stream, err := nc.GetRepoCAR(ctx, did)
				if err != nil {
					slog.Error("failed fetching repo CAR", "did", did, "err", err)
					continue
				}
				// NOTE: must Close() stream in all code paths!

				_, repo, err := repo.LoadRepoFromCAR(ctx, stream)
				stream.Close()
				if err != nil {
					slog.Error("failed parsing repo CAR", "did", did, "err", err)
					continue
				}

				// NOTE: much of this routine should be refactored in to a 'repo.WalkRecords()' method
				err = repo.MST.Walk(func(key []byte, val cid.Cid) error {
					wcoll, rkey, err := syntax.ParseRepoPath(string(key))
					if err != nil {
						return err
					}

					// only visit records in collection
					if wcoll != collection {
						return nil
					}

					recBytes, recCID, err := repo.GetRecordBytes(ctx, collection, rkey)
					if err != nil {
						return err
					}

					recVal, err := atdata.UnmarshalCBOR(recBytes)
					if err != nil {
						return err
					}

					recJSON, err := json.Marshal(recVal)
					if err != nil {
						return err
					}

					var recRaw json.RawMessage
					if err := json.Unmarshal(recJSON, &recRaw); err != nil {
						return err
					}

					line := RecordLine{
						Value:      recRaw,
						DID:        did,
						Collection: collection,
						RecordKey:  rkey,
						CID:        syntax.CID(recCID.String()),
					}

					b, err := json.Marshal(line)
					if err != nil {
						return err
					}
					fmt.Println(string(b))
					return nil
				})
				if err != nil {
					slog.Error("failed processing record", "did", did, "err", err)
					continue
				}
			}
		}()
	}

	go enumerateAccounts(cmd, collection, tasks)

	wg.Wait()

	return nil
}
