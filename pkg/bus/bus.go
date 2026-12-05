// Package bus delivers event messages between modules inside one process.
//
// Events are facts ("transcript.ready"). They reach the bus through the
// outbox (see pkg/outbox), which may deliver a message more than once, so
// consumers that change state wrap their handler in OnceTx. Later the same
// Publisher/Subscribe shape can sit on NATS or Kafka when modules split.
package bus

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/iamNanak/cutline/pkg/storage"
)

// Message is one event as delivered to consumers.
type Message struct {
	ID        string          `json:"id"`
	Topic     string          `json:"topic"`
	Key       string          `json:"key"` // groups related events, e.g. a project id
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"createdAt"`
}

// Handler processes one message. Returning an error asks for redelivery.
type Handler func(ctx context.Context, m Message) error

type subscription struct {
	consumer string
	handle   Handler
}

// Bus is an in-process publish/subscribe hub. It is safe for concurrent use.
type Bus struct {
	mu   sync.RWMutex
	subs map[string][]subscription
}

// New returns an empty Bus.
func New() *Bus { return &Bus{subs: map[string][]subscription{}} }

// Subscribe registers a named consumer for a topic.
func (b *Bus) Subscribe(topic, consumer string, h Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[topic] = append(b.subs[topic], subscription{consumer: consumer, handle: h})
}

// Publish hands the message to every consumer of its topic, in the order they
// subscribed. All consumers run even if one fails; the joined error makes the
// outbox retry, and OnceTx stops the consumers that already succeeded from
// doing their work twice.
func (b *Bus) Publish(ctx context.Context, m Message) error {
	b.mu.RLock()
	subs := append([]subscription(nil), b.subs[m.Topic]...)
	b.mu.RUnlock()
	var errs []error
	for _, s := range subs {
		if err := s.handle(ctx, m); err != nil {
			errs = append(errs, fmt.Errorf("consumer %s: %w", s.consumer, err))
		}
	}
	return errors.Join(errs...)
}

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate creates the bus tables (bus_processed).
func Migrate(ctx context.Context, db *sql.DB) error {
	return storage.Migrate(ctx, db, "bus", migrations, "migrations")
}

// TxHandler does a consumer's work inside the transaction that also records
// the message as processed.
type TxHandler func(ctx context.Context, tx *sql.Tx, m Message) error

// OnceTx makes a consumer idempotent: the first delivery of a message id runs
// h and records the id in the same transaction; later deliveries are skipped.
// If h fails, nothing is recorded and the next delivery tries again.
func OnceTx(db *sql.DB, consumer string, h TxHandler) Handler {
	return func(ctx context.Context, m Message) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO bus_processed (consumer, event_id, processed_at) VALUES (?, ?, ?)
			 ON CONFLICT (consumer, event_id) DO NOTHING`,
			consumer, m.ID, time.Now().UTC().Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("bus: record processed: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return nil // already processed
		}
		if err := h(ctx, tx, m); err != nil {
			return err
		}
		return tx.Commit()
	}
}
