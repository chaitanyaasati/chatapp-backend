package ws

import (
	"context"
	"encoding/json"
	"log"

	"github.com/redis/go-redis/v9"
)

// channel is the single Redis Pub/Sub channel all instances publish to and
// subscribe on. Every instance receives every broadcast and filters by its own
// local subscriptions (Hub.Broadcast is a no-op for groups it has no clients
// in). For very high throughput this can be sharded into per-group channels.
const channel = "chat:broadcast"

// envelope wraps a client-facing payload with the group it belongs to, so a
// subscribing instance knows which local clients to fan it out to.
type envelope struct {
	GroupID string          `json:"group_id"`
	Payload json.RawMessage `json:"payload"`
}

// Backplane fans WebSocket broadcasts across all app instances via Redis
// Pub/Sub. Publishing and local delivery are decoupled: a message is published
// to Redis, and every instance (including the publisher) delivers it to its own
// connected members through the local Hub.
type Backplane struct {
	rdb *redis.Client
	hub *Hub
}

func NewBackplane(rdb *redis.Client, hub *Hub) *Backplane {
	return &Backplane{rdb: rdb, hub: hub}
}

// Publish broadcasts payload for a group to all instances.
func (b *Backplane) Publish(ctx context.Context, groupID string, payload []byte) error {
	env, err := json.Marshal(envelope{GroupID: groupID, Payload: payload})
	if err != nil {
		return err
	}
	return b.rdb.Publish(ctx, channel, env).Err()
}

// Run subscribes to the backplane and forwards every received message to the
// local Hub until ctx is cancelled. Start it once per instance in a goroutine.
func (b *Backplane) Run(ctx context.Context) {
	sub := b.rdb.Subscribe(ctx, channel)
	defer sub.Close()

	ch := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var env envelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				log.Printf("backplane: discarding bad envelope: %v", err)
				continue
			}
			b.hub.Broadcast(env.GroupID, env.Payload)
		}
	}
}
