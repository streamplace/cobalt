package labelclient

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/atcrypto"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/events"
	"github.com/gorilla/websocket"
)

type LabelHandler func(ctx context.Context, labels []labeling.Label, seq int64)

var userAgent = "cobalt-label-consumer"

// Single-threaded label string consumer.
type Consumer struct {
	Logger *slog.Logger
	Dir    identity.Directory
	// If true, skips signature verification
	SkipVerifySig bool
	AllowInsecure bool
	UserAgent     string
	Callback      LabelHandler

	ctx      context.Context
	lastSeq  int64
	keyCache map[syntax.DID]atcrypto.PublicKey
}

func NewConsumer(callback LabelHandler) *Consumer {

	// skip handle verification; longer cache duration
	bdir := identity.BaseDirectory{
		SkipHandleVerification: true,
		TryAuthoritativeDNS:    false,
		UserAgent:              userAgent,
	}
	cdir := identity.NewCacheDirectory(&bdir, 10_000, 7*time.Hour*24, time.Minute*2, time.Minute*5)

	return &Consumer{
		Logger:        slog.Default(),
		Dir:           cdir,
		SkipVerifySig: false,
		UserAgent:     userAgent,
		Callback:      callback,
	}
}

func (lc *Consumer) SubscribeDID(ctx context.Context, did syntax.DID, cursor int64) error {

	ident, err := lc.Dir.LookupDID(ctx, did)
	if err != nil {
		return fmt.Errorf("failed to resolve labeler service DID: %w", err)
	}
	atLabeler, ok := ident.Services["atproto_labeler"]
	if !ok || atLabeler.Type != "AtprotoLabeler" {
		return fmt.Errorf("DID does not include labeler service endpoint: %s", did)
	}
	return lc.Subscribe(ctx, atLabeler.URL, cursor)
}

func (lc *Consumer) Subscribe(ctx context.Context, host string, cursor int64) error {

	// TODO: SSRF protection? configurable?
	dialer := websocket.DefaultDialer
	raw, err := url.Parse(host)
	if err != nil {
		return fmt.Errorf("invalid labeler URL: %w", err)
	}
	u := url.URL{
		Scheme: raw.Scheme,
		Host:   raw.Host,
	}
	switch u.Scheme {
	case "http", "ws":
		if !lc.AllowInsecure {
			return fmt.Errorf("insecure connection schemes not supported: %s", host)
		}
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "wss":
		// pass
	default:
		return fmt.Errorf("unsupported URL scheme: %s", host)
	}
	u.Path = "xrpc/com.atproto.label.subscribeLabels"
	if cursor >= 0 {
		u.RawQuery = fmt.Sprintf("cursor=%d", cursor)
	}
	urlString := u.String()
	slog.Info("connecting", "url", urlString)
	conn, _, err := dialer.Dial(urlString, http.Header{
		"User-Agent": []string{userAgent},
	})
	if err != nil {
		return fmt.Errorf("subscribing to label stream failed (dialing): %w", err)
	}
	if lc.Logger != nil {
		lc.Logger = lc.Logger.With("host", u.Host)
	}
	return lc.SubscribeConn(ctx, conn)
}

func (lc *Consumer) SubscribeConn(ctx context.Context, conn *websocket.Conn) error {

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	lc.startKeepalive(ctx, conn)

	lc.lastSeq = -1
	for {
		select {
		case <-ctx.Done():
			lc.Logger.Info("shutting down")
			return ctx.Err()
		default:
		}

		msgType, msgReader, err := conn.NextReader()
		if err != nil {
			return fmt.Errorf("websocket connection read error: %w", err)
		}

		switch msgType {
		case websocket.BinaryMessage:
			// pass
		default:
			return fmt.Errorf("unhandled websocket message type: %T", msgType)
		}

		var header events.EventHeader
		if err := header.UnmarshalCBOR(msgReader); err != nil {
			return fmt.Errorf("reading header: %w", err)
		}

		switch header.Op {
		case events.EvtKindMessage:
			switch header.MsgType {
			case "#info":
				var evt comatproto.LabelSubscribeLabels_Info
				if err := evt.UnmarshalCBOR(msgReader); err != nil {
					return err
				}
				lc.Logger.Info("label stream info message", "name", evt.Name, "msg", evt.Message)
			case "#labels":
				var evt comatproto.LabelSubscribeLabels_Labels
				if err := evt.UnmarshalCBOR(msgReader); err != nil {
					return fmt.Errorf("reading Labels event: %w", err)
				}

				if evt.Seq <= lc.lastSeq {
					lc.Logger.Warn("skipping out-of-order label stream message", "seq", evt.Seq, "prev", lc.lastSeq)
					continue
				}

				batch := make([]labeling.Label, 0, len(evt.Labels))
				for _, evtlbl := range evt.Labels {
					lbl := labeling.FromLexicon(evtlbl)
					if !lc.verifyLabel(ctx, lbl) {
						lc.Logger.Warn("skipping invalid label", "label", lbl, "seq", evt.Seq)
						continue
					}
					batch = append(batch, lbl)
				}
				if lc.Callback != nil {
					lc.Callback(ctx, batch, evt.Seq)
				}

				lc.lastSeq = evt.Seq
			default:
				lc.Logger.Warn("ignoring unrecognized event stream message", "type", header.MsgType)
			}
		case events.EvtKindErrorFrame:
			var errframe events.ErrorFrame
			if err := errframe.UnmarshalCBOR(msgReader); err != nil {
				return fmt.Errorf("parsing error frame: %w", err)
			}
			return fmt.Errorf("received stream error: %s: %s", errframe.Error, errframe.Message)
		default:
			return fmt.Errorf("unrecognized event stream header type: %d", header.Op)
		}
	}
}

func (lc *Consumer) startKeepalive(ctx context.Context, conn *websocket.Conn) {

	go lc.keepaliveLoop(ctx, conn)

	conn.SetPingHandler(func(msg string) error {
		err := conn.WriteControl(websocket.PongMessage, []byte(msg), time.Now().Add(time.Second*60))
		if err == websocket.ErrCloseSent {
			return nil
		} else if e, ok := err.(net.Error); ok && e.Temporary() {
			return nil
		}
		return err
	})

	conn.SetPongHandler(func(_ string) error {
		if err := conn.SetReadDeadline(time.Now().Add(time.Second * 60)); err != nil {
			lc.Logger.Error("failed to set read deadline", "err", err)
			return err
		}
		return nil
	})
}

func (lc *Consumer) keepaliveLoop(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(time.Second * 30)
	defer t.Stop()
	failcount := 0

	for {
		select {
		case <-t.C:
			if err := conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(time.Second*10)); err != nil {
				lc.Logger.Warn("websocket failed to ping", "err", err)
				failcount++
				if failcount >= 4 {
					lc.Logger.Error("too many ping failures for websocket connection", "failures", failcount)
					conn.Close()
					return
				}
			} else {
				// successful ping
				failcount = 0
			}
		case <-ctx.Done():
			conn.Close()
			return
		}
	}
}

func (lc *Consumer) verifyLabel(ctx context.Context, lbl labeling.Label) bool {

	if err := lbl.VerifySyntax(); err != nil {
		lc.Logger.Warn("skipping invalid label", "label", lbl, "err", err)
		return false
	}

	if !lc.SkipVerifySig {
		did := syntax.DID(lbl.SourceDID)

		labelKey, ok := lc.keyCache[did]
		if !ok {
			ident, err := lc.Dir.LookupDID(ctx, did)
			if err != nil {
				lc.Logger.Error("failed to resolve label src DID", "src", lbl.SourceDID, "err", err)
				return false
			}

			labelKey, err = ident.GetPublicKey("atproto_label")
			if err != nil {
				lc.Logger.Warn("label source DID does not have label signing key", "src", lbl.SourceDID, "err", err)
				return false
			}

			if lc.keyCache == nil {
				lc.keyCache = make(map[syntax.DID]atcrypto.PublicKey, 1)
			}
			lc.keyCache[did] = labelKey
		}

		// TODO: should maybe purge and re-resolve identity?
		if err := lbl.VerifySignature(labelKey); err != nil {
			lc.Logger.Warn("label signature validation failed", "src", lbl.SourceDID, "err", err)
			return false
		}
	}
	return true
}

func (lc *Consumer) GetLastSeq() int64 {
	return lc.lastSeq
}
