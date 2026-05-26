package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"time"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/labeling"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/events"

	"github.com/gorilla/websocket"
)

type LabelConsumer struct {
	Logger     *slog.Logger
	Dir        identity.Directory
	VerifySigs bool
}

// XXX: NewLabelConsumer

func (lc *LabelConsumer) Run(ctx context.Context, conn *websocket.Conn) error {

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	lc.startKeepalive(ctx, conn)

	lastSeq := int64(-1)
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
				lc.processLabelStreamInfo(ctx, evt)
			case "#labels":
				var evt comatproto.LabelSubscribeLabels_Labels
				if err := evt.UnmarshalCBOR(msgReader); err != nil {
					return fmt.Errorf("reading Labels event: %w", err)
				}

				if evt.Seq < lastSeq {
					// TODO: better logging
					lc.Logger.Error("got events out of order from stream", "seq", evt.Seq, "prev", lastSeq)
				}

				lastSeq = evt.Seq
				lc.processLabelStreamLabels(ctx, evt)
			}
		case events.EvtKindErrorFrame:
			var errframe events.ErrorFrame
			if err := errframe.UnmarshalCBOR(msgReader); err != nil {
				return err
			}
			// TODO: handle error frames better
			return fmt.Errorf("received stream error")
		default:
			return fmt.Errorf("unrecognized event stream header type: %d", header.Op)
		}
	}
}

func (lc *LabelConsumer) startKeepalive(ctx context.Context, conn *websocket.Conn) {

	go lc.wsKeepaliveLoop(ctx, conn)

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
		if err := conn.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
			lc.Logger.Error("failed to set read deadline", "err", err)
		}

		return nil
	})
}

func (lc *LabelConsumer) wsKeepaliveLoop(ctx context.Context, conn *websocket.Conn) {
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
				// ok ping
				failcount = 0
			}
		case <-ctx.Done():
			conn.Close()
			return
		}
	}
}

func (lc *LabelConsumer) processLabelStreamInfo(ctx context.Context, evt comatproto.LabelSubscribeLabels_Info) {
	lc.Logger.Info("label stream info message", "name", evt.Name, "msg", evt.Message)
}

func (lc *LabelConsumer) processLabelStreamLabels(ctx context.Context, evt comatproto.LabelSubscribeLabels_Labels) {
	for _, raw := range evt.Labels {
		lc.Logger.Debug("got raw label", "label", raw)

		lbl := labeling.FromLexicon(raw)

		if err := lbl.VerifySyntax(); err != nil {
			lc.Logger.Error("received invalid label", "label", lbl, "err", err)
			continue
		}

		if lc.VerifySigs {
			// TODO: optimize caching of identity key parsing
			ident, err := lc.Dir.LookupDID(ctx, syntax.DID(lbl.SourceDID))
			if err != nil {
				lc.Logger.Error("failed to resource label src DID", "src", lbl.SourceDID, "err", err)
				continue
			}

			labelKey, err := ident.GetPublicKey("atproto_label")
			if err != nil {
				lc.Logger.Error("label source DID does not have label signing key", "src", lbl.SourceDID, "err", err)
				continue
			}

			// TODO: should maybe purge and re-resolve identity?
			if err := lbl.VerifySignature(labelKey); err != nil {
				lc.Logger.Error("label signature validation failed", "src", lbl.SourceDID, "err", err)
				continue
			}
		}

		b, err := json.Marshal(lbl)
		if err != nil {
			lc.Logger.Error("failed to marshal label", "err", err)
			return
		}
		fmt.Println(string(b))
	}
}
