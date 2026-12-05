// Package outbox makes "change state and announce it" safe.
//
// The problem: if a module saves a change and then publishes an event, a
// crash between the two loses the event (or, the other way round, announces a
// change that never saved). The fix: write the event into the outbox_events
// table in the SAME transaction as the change. A Relay then publishes saved
// events in order and marks them done. Delivery is at-least-once, so
// consumers dedupe by event id (bus.OnceTx).
package outbox

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/iamNanak/cutline/pkg/bus"
	"github.com/iamNanak/cutline/pkg/storage"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate creates the outbox tables.
func Migrate(ctx context.Context, db *sql.DB) error {
	return storage.Migrate(ctx, db, "outbox", migrations, "migrations")
}

// Event is what a module announces.
type Event struct {
	Topic   string
	Key     string
	Payload any // marshalled to JSON
}

// Add saves the event inside the caller's transaction. It refuses to run
// without one, because an event written outside the state change's
// transaction is exactly the bug the outbox exists to prevent.
func Add(ctx context.Context, tx *sql.Tx, e Event) (string, error) {
	if tx == nil {
		return "", errors.New("outbox: Add needs the transaction that changes the state")
	}
	if e.Topic == "" {
		return "", errors.New("outbox: event topic is required")
	}
	payload, err := json.Marshal(e.Payload)
	if err != nil {
		return "", fmt.Errorf("outbox: marshal %s payload: %w", e.Topic, err)
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO outbox_events (id, topic, key, payload, created_at) VALUES (?, ?, ?, ?, ?)`,
		id, e.Topic, e.Key, payload, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return "", fmt.Errorf("outbox: save event: %w", err)
	}
	return id, nil
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("outbox: event id: %w", err)
	}
	return "evt_" + hex.EncodeToString(b[:]), nil
}

// Publisher delivers a message; *bus.Bus satisfies it.
type Publisher interface {
	Publish(ctx context.Context, m bus.Message) error
}

// Relay publishes saved events in the order they were written.
type Relay struct {
	DB          *sql.DB
	Pub         Publisher
	Log         *slog.Logger
	Batch       int           // events per round; default 100
	Interval    time.Duration // pause between rounds when idle; default 500ms
	MaxAttempts int           // after this many failures an event is parked as dead; default 10
}

func (r *Relay) defaults() {
	if r.Batch <= 0 {
		r.Batch = 100
	}
	if r.Interval <= 0 {
		r.Interval = 500 * time.Millisecond
	}
	if r.MaxAttempts <= 0 {
		r.MaxAttempts = 10
	}
	if r.Log == nil {
		r.Log = slog.Default()
	}
}

type pending struct {
	seq      int64
	msg      bus.Message
	attempts int
}

// Drain publishes every pending event once and returns how many succeeded.
// It stops at the first failure so later events never overtake an earlier
// one; the failed event is retried on the next round.
func (r *Relay) Drain(ctx context.Context) (int, error) {
	r.defaults()
	total := 0
	for {
		batch, err := r.next(ctx)
		if err != nil || len(batch) == 0 {
			return total, err
		}
		for _, p := range batch {
			if err := r.Pub.Publish(ctx, p.msg); err != nil {
				return total, r.recordFailure(ctx, p, err)
			}
			if _, err := r.DB.ExecContext(ctx, `UPDATE outbox_events SET published_at = ? WHERE seq = ?`,
				time.Now().UTC().Format(time.RFC3339Nano), p.seq); err != nil {
				return total, fmt.Errorf("outbox: mark published: %w", err)
			}
			total++
		}
	}
}

func (r *Relay) next(ctx context.Context) ([]pending, error) {
	rows, err := r.DB.QueryContext(ctx,
		`SELECT seq, id, topic, key, payload, created_at, attempts FROM outbox_events
		 WHERE published_at IS NULL AND dead_at IS NULL ORDER BY seq LIMIT ?`, r.Batch)
	if err != nil {
		return nil, fmt.Errorf("outbox: read pending: %w", err)
	}
	defer func() { _ = rows.Close() }() // read errors surface through rows.Err below
	var out []pending
	for rows.Next() {
		var p pending
		var created string
		var payload []byte
		if err := rows.Scan(&p.seq, &p.msg.ID, &p.msg.Topic, &p.msg.Key, &payload, &created, &p.attempts); err != nil {
			return nil, err
		}
		p.msg.Payload = payload
		p.msg.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Relay) recordFailure(ctx context.Context, p pending, cause error) error {
	attempts := p.attempts + 1
	var deadAt any
	if attempts >= r.MaxAttempts {
		deadAt = time.Now().UTC().Format(time.RFC3339Nano)
		r.Log.Error("outbox: event parked after repeated failures", "event", p.msg.ID, "topic", p.msg.Topic, "attempts", attempts, "error", cause)
	}
	if _, err := r.DB.ExecContext(ctx,
		`UPDATE outbox_events SET attempts = ?, last_error = ?, dead_at = ? WHERE seq = ?`,
		attempts, truncate(cause.Error(), 1000), deadAt, p.seq); err != nil {
		return errors.Join(cause, fmt.Errorf("outbox: record failure: %w", err))
	}
	return fmt.Errorf("outbox: publish %s: %w", p.msg.ID, cause)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Run drains repeatedly until ctx ends. A failed round is logged and retried
// after Interval.
func (r *Relay) Run(ctx context.Context) error {
	r.defaults()
	t := time.NewTicker(r.Interval)
	defer t.Stop()
	for {
		if _, err := r.Drain(ctx); err != nil && ctx.Err() == nil {
			r.Log.Warn("outbox: relay round failed; will retry", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}
