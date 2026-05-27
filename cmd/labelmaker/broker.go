package main

import (
	"context"
	"log/slog"
	"sync"

	"github.com/gorilla/websocket"
)

type Broker struct {
	logger     *slog.Logger
	subs       map[string]*Subscriber
	mtx        sync.RWMutex
	broadcast  chan LabelsMessage
	register   chan *Subscriber
	unregister chan *Subscriber
	ctx        context.Context
	cancel     context.CancelFunc
}

type Subscriber struct {
	broker *Broker
	id     string
	conn   *websocket.Conn
	send   chan LabelsMessage
	seq    int64
}

func NewBroker() *Broker {
	ctx, cancel := context.WithCancel(context.Background())
	return &Broker{
		logger:     slog.Default(),
		subs:       make(map[string]*Subscriber),
		broadcast:  make(chan LabelsMessage, 256),
		register:   make(chan *Subscriber),
		unregister: make(chan *Subscriber),
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (b *Broker) Run() {
	b.logger.Info("starting up message broker")
	for {
		select {
		case <-b.ctx.Done():
			b.logger.Info("shutting down broker")
			// close all channels and wipe subscriber list
			b.mtx.Lock()
			for _, sub := range b.subs {
				close(sub.send)
			}
			b.subs = make(map[string]*Subscriber)
			b.mtx.Unlock()
			return
		case sub := <-b.register:
			// register new subscriber
			b.mtx.Lock()
			b.subs[sub.id] = sub
			b.mtx.Unlock()
			b.logger.Info("registered new subscriber connection", "id", sub.id)
		case sub := <-b.unregister:
			b.mtx.Lock()
			// note that subscriber might unregister itself if it never finished backfill
			if _, ok := b.subs[sub.id]; ok {
				delete(b.subs, sub.id)
				close(sub.send)
			}
			b.mtx.Unlock()
			b.logger.Info("removed subscriber connection", "id", sub.id)
		case msg := <-b.broadcast:
			b.mtx.RLock()
			// fan out message to all active subscribers
			for _, sub := range b.subs {
				select {
				case sub.send <- msg:
					// success
				default:
					// backpressure
					b.logger.Warn("disconnecting slow subscriber (send channel overflow)", "id", sub.id)
					go func(s *Subscriber) {
						b.unregister <- s
					}(sub)
				}
			}
			b.mtx.RUnlock()
		}
	}
}

func (b *Broker) Shutdown() {
	b.cancel()
}
