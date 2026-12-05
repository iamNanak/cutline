package outbox_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iamNanak/cutline/pkg/bus"
	"github.com/iamNanak/cutline/pkg/outbox"
	"github.com/iamNanak/cutline/pkg/storage"
)

func setup(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := outbox.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := bus.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE demo_items (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	return db
}

// saveItem changes state and announces it in one transaction, like a module would.
func saveItem(t *testing.T, db *sql.DB, id string, fail bool) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO demo_items (id) VALUES (?)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := outbox.Add(ctx, tx, outbox.Event{Topic: "item.saved", Key: id, Payload: map[string]string{"id": id}}); err != nil {
		t.Fatal(err)
	}
	if !fail {
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEventIsSavedOnlyWithItsStateChange(t *testing.T) {
	db := setup(t)
	saveItem(t, db, "kept", false)
	saveItem(t, db, "rolled-back", true)

	var got []string
	b := bus.New()
	b.Subscribe("item.saved", "test", func(_ context.Context, m bus.Message) error {
		var p map[string]string
		if err := json.Unmarshal(m.Payload, &p); err != nil {
			return err
		}
		got = append(got, p["id"])
		return nil
	})
	n, err := (&outbox.Relay{DB: db, Pub: b}).Drain(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(got) != 1 || got[0] != "kept" {
		t.Fatalf("published %d %v; want only the committed event", n, got)
	}
	// A second drain has nothing left.
	if n, _ := (&outbox.Relay{DB: db, Pub: b}).Drain(context.Background()); n != 0 {
		t.Fatalf("second drain published %d, want 0", n)
	}
}

func TestAddRefusesWithoutTransaction(t *testing.T) {
	if _, err := outbox.Add(context.Background(), nil, outbox.Event{Topic: "x"}); err == nil {
		t.Fatal("want an error without a transaction")
	}
}

func TestFailedPublishIsRetriedInOrderAndConsumersDedupe(t *testing.T) {
	db := setup(t)
	saveItem(t, db, "a", false)
	saveItem(t, db, "b", false)

	ctx := context.Background()
	var order []string
	effects := 0
	failNext := true
	b := bus.New()
	// A consumer that succeeds and writes state, deduped by OnceTx.
	b.Subscribe("item.saved", "counter", bus.OnceTx(db, "counter", func(_ context.Context, _ *sql.Tx, m bus.Message) error {
		effects++
		order = append(order, m.Key)
		return nil
	}))
	// A flaky consumer that fails the first time.
	b.Subscribe("item.saved", "flaky", func(context.Context, bus.Message) error {
		if failNext {
			failNext = false
			return errors.New("temporary")
		}
		return nil
	})

	r := &outbox.Relay{DB: db, Pub: b}
	if _, err := r.Drain(ctx); err == nil {
		t.Fatal("first drain should report the failure")
	}
	if n, err := r.Drain(ctx); err != nil || n != 2 {
		t.Fatalf("second drain: n=%d err=%v; want both events", n, err)
	}
	// "a" was delivered twice, but the counter's effect happened once per event.
	if effects != 2 || order[0] != "a" || order[1] != "b" {
		t.Fatalf("effects=%d order=%v; want 2 in order a,b", effects, order)
	}
}

func TestEventIsParkedAfterMaxAttempts(t *testing.T) {
	db := setup(t)
	saveItem(t, db, "poison", false)
	b := bus.New()
	b.Subscribe("item.saved", "always-fails", func(context.Context, bus.Message) error { return errors.New("boom") })

	r := &outbox.Relay{DB: db, Pub: b, MaxAttempts: 2}
	for range 3 {
		_, _ = r.Drain(context.Background())
	}
	var attempts int
	var dead sql.NullString
	if err := db.QueryRow(`SELECT attempts, dead_at FROM outbox_events`).Scan(&attempts, &dead); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || !dead.Valid {
		t.Fatalf("attempts=%d dead=%v; want parked after 2", attempts, dead.Valid)
	}
}
