package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 512
	sendBufferSize = 16
)

// CountStore provides the poll data needed by realtime clients.
type CountStore interface {
	Counts(ctx context.Context, pollID string) (map[string]int64, error)
}

// ViewerStore tracks live viewer counts.
type ViewerStore interface {
	Join(ctx context.Context, pollID string) (int64, error)
	Leave(ctx context.Context, pollID string) (int64, error)
	Count(ctx context.Context, pollID string) (int64, error)
}

// Hub manages WebSocket rooms backed by Redis pub/sub. One Redis subscription
// is shared by all local clients watching the same poll.
type Hub struct {
	redis   *redis.Client
	counts  CountStore
	viewers ViewerStore

	mu    sync.Mutex
	rooms map[string]*room
}

type room struct {
	pollID string
	hub    *Hub

	mu      sync.Mutex
	clients map[*client]struct{}
	pubsub  *redis.PubSub
	closed  bool
}

type client struct {
	room *room
	conn *websocket.Conn
	send chan []byte
}

type countsMessage struct {
	Type       string           `json:"type"`
	PollID     string           `json:"pollId"`
	Counts     map[string]int64 `json:"counts"`
	TotalVotes int64            `json:"totalVotes"`
	Viewers    int64            `json:"viewers"`
}

type viewersMessage struct {
	Type    string `json:"type"`
	PollID  string `json:"pollId"`
	Viewers int64  `json:"viewers"`
}

// NewHub creates a realtime hub.
func NewHub(redisClient *redis.Client, counts CountStore, viewers ViewerStore) *Hub {
	return &Hub{
		redis:   redisClient,
		counts:  counts,
		viewers: viewers,
		rooms:   make(map[string]*room),
	}
}

// Serve registers conn as a viewer of pollID, sends the current snapshot, and
// blocks until the connection closes.
func (h *Hub) Serve(ctx context.Context, pollID string, conn *websocket.Conn) error {
	r, err := h.getOrCreateRoom(ctx, pollID)
	if err != nil {
		return err
	}

	c := &client{
		room: r,
		conn: conn,
		send: make(chan []byte, sendBufferSize),
	}
	if err := r.addClient(c); err != nil {
		return err
	}

	// Ensure we always unregister, even if snapshot/viewer setup fails.
	joined := false
	defer func() {
		h.unregister(c, joined)
	}()

	viewers, err := h.viewers.Join(ctx, pollID)
	if err != nil {
		return fmt.Errorf("join viewers: %w", err)
	}
	joined = true
	h.publishViewers(pollID, viewers)

	if err := h.sendSnapshot(ctx, c, pollID, viewers); err != nil {
		return err
	}

	go c.writePump()
	c.readPump()
	return nil
}

func (h *Hub) getOrCreateRoom(ctx context.Context, pollID string) (*room, error) {
	h.mu.Lock()
	if existing, ok := h.rooms[pollID]; ok {
		h.mu.Unlock()
		return existing, nil
	}

	pubsub := h.redis.Subscribe(ctx, pollChannel(pollID))
	// Force the subscription to be created before any client relies on it.
	if _, err := pubsub.Receive(ctx); err != nil {
		h.mu.Unlock()
		_ = pubsub.Close()
		return nil, fmt.Errorf("subscribe poll %s: %w", pollID, err)
	}

	r := &room{
		pollID:  pollID,
		hub:     h,
		clients: make(map[*client]struct{}),
		pubsub:  pubsub,
	}
	h.rooms[pollID] = r
	h.mu.Unlock()

	go r.listen()
	return r, nil
}

func (r *room) addClient(c *client) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return fmt.Errorf("room closed")
	}
	r.clients[c] = struct{}{}
	return nil
}

func (h *Hub) unregister(c *client, joined bool) {
	pollID := c.room.pollID

	if joined {
		viewers, err := h.viewers.Leave(context.Background(), pollID)
		if err != nil {
			log.Printf("realtime: leave poll %s: %v", pollID, err)
		} else {
			h.publishViewers(pollID, viewers)
		}
	}

	h.mu.Lock()
	r := c.room
	r.mu.Lock()
	if _, ok := r.clients[c]; ok {
		delete(r.clients, c)
		close(c.send)
	}
	if len(r.clients) == 0 && !r.closed {
		if current, ok := h.rooms[pollID]; ok && current == r {
			delete(h.rooms, pollID)
		}
		r.closed = true
		if r.pubsub != nil {
			_ = r.pubsub.Close()
			r.pubsub = nil
		}
	}
	r.mu.Unlock()
	h.mu.Unlock()
}

func (r *room) listen() {
	ch := r.pubsub.Channel()
	for msg := range ch {
		if msg == nil {
			continue
		}
		r.broadcast([]byte(msg.Payload))
	}

	// Subscription ended. If clients remain (Redis drop/unexpected close), tear
	// them down so they can reconnect and re-establish the subscription.
	r.hub.mu.Lock()
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		if current, ok := r.hub.rooms[r.pollID]; ok && current == r {
			delete(r.hub.rooms, r.pollID)
		}
	}
	clients := make([]*client, 0, len(r.clients))
	for c := range r.clients {
		delete(r.clients, c)
		clients = append(clients, c)
	}
	if r.pubsub != nil {
		_ = r.pubsub.Close()
		r.pubsub = nil
	}
	r.mu.Unlock()
	r.hub.mu.Unlock()

	for _, c := range clients {
		close(c.send)
		_ = c.conn.Close()
	}
}

func (r *room) broadcast(payload []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for c := range r.clients {
		select {
		case c.send <- payload:
		default:
			// Slow client: drop the connection instead of blocking the room.
			delete(r.clients, c)
			close(c.send)
			_ = c.conn.Close()
		}
	}
}

func (h *Hub) publishViewers(pollID string, viewers int64) {
	payload, err := json.Marshal(viewersMessage{
		Type:    "viewers",
		PollID:  pollID,
		Viewers: viewers,
	})
	if err != nil {
		log.Printf("realtime: marshal viewers for poll %s: %v", pollID, err)
		return
	}
	if err := h.redis.Publish(context.Background(), pollChannel(pollID), payload).Err(); err != nil {
		log.Printf("realtime: publish viewers for poll %s: %v", pollID, err)
	}
}

func (h *Hub) sendSnapshot(ctx context.Context, c *client, pollID string, viewers int64) error {
	counts, err := h.counts.Counts(ctx, pollID)
	if err != nil {
		return fmt.Errorf("read counts: %w", err)
	}

	var total int64
	for _, count := range counts {
		total += count
	}

	payload, err := json.Marshal(countsMessage{
		Type:       "counts",
		PollID:     pollID,
		Counts:     counts,
		TotalVotes: total,
		Viewers:    viewers,
	})
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}

	select {
	case c.send <- payload:
		return nil
	default:
		return fmt.Errorf("client send buffer full")
	}
}

func (c *client) readPump() {
	defer c.conn.Close()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
		// Clients are not expected to send application messages; reads exist to
		// process control frames (pong/close).
	}
}

func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func pollChannel(pollID string) string {
	return "poll:" + pollID
}
