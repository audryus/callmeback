package postgres

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/audryus/callmeback"
)

// openTestDB connects to the database in CALLMEBACK_TEST_DATABASE_URL and
// migrates it; the test is skipped when it's unset. It never reads
// CALLMEBACK_DATABASE_URL, so tests can't reach the app's data by accident.
// Tests create rows for random users and remove them (see newUser).
func openTestDB(t testing.TB) *DB {
	t.Helper()
	url := os.Getenv("CALLMEBACK_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("CALLMEBACK_TEST_DATABASE_URL is not set")
	}
	m, err := NewMigrator(url)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	db := NewDB(url)
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// newUser returns a random user ID whose endpoints and sessions are deleted
// when the test ends.
func newUser(t testing.TB, db *DB) string {
	t.Helper()
	id := uuid.NewV4().String()
	t.Cleanup(func() {
		ctx := context.Background()
		// Forwards don't go with the endpoint any more: delete them first.
		db.pool.Exec(ctx, "DELETE FROM callmeback.forwards WHERE user_id = $1", id)
		db.pool.Exec(ctx, "DELETE FROM callmeback.endpoints WHERE user_id = $1", id)
		db.pool.Exec(ctx, "DELETE FROM callmeback.sessions WHERE user_id = $1", id)
	})
	return id
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

// warmPool opens n connections, so that n goroutines started next really run
// their queries at once instead of waiting for connections to open.
func warmPool(t testing.TB, db *DB, n int) {
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() { db.pool.Exec(t.Context(), "SELECT pg_sleep(0.05)") })
	}
	wg.Wait()
}

// stubTx records whether Within committed or rolled back. Other pgx.Tx
// methods panic if called.
type stubTx struct {
	pgx.Tx
	commitErr             error
	committed, rolledBack bool
}

func (tx *stubTx) Commit(context.Context) error {
	tx.committed = tx.commitErr == nil
	return tx.commitErr
}

// Rollback after Commit does nothing, as in pgx.
func (tx *stubTx) Rollback(context.Context) error {
	if tx.committed {
		return pgx.ErrTxClosed
	}
	tx.rolledBack = true
	return nil
}

// stubDatabase hands out tx, or fails to begin with beginErr.
type stubDatabase struct {
	callmeback.Database
	tx       *stubTx
	beginErr error
}

func (d stubDatabase) BeginTx(context.Context) (pgx.Tx, error) {
	return d.tx, d.beginErr
}

func TestWorkInTransactionIsCommittedOnSuccess(t *testing.T) {
	tx := &stubTx{}
	err := NewTxManager(stubDatabase{tx: tx}).Within(t.Context(), func(ctx context.Context) error {
		if (&DB{}).Acquire(ctx) != callmeback.DBTX(tx) {
			t.Error("services don't get the transaction")
		}
		return nil
	})
	if err != nil || !tx.committed || tx.rolledBack {
		t.Errorf("err = %v, tx = %+v", err, tx)
	}
}

func TestFailedWorkIsRolledBack(t *testing.T) {
	tx, cause := &stubTx{}, errors.New("boom")
	err := NewTxManager(stubDatabase{tx: tx}).Within(t.Context(), func(context.Context) error { return cause })
	if !errors.Is(err, cause) || tx.committed || !tx.rolledBack {
		t.Errorf("err = %v, tx = %+v", err, tx)
	}
}

// A panic, or t.Fatal in a test (runtime.Goexit), must not leave the
// transaction open: its connection would never go back to the pool, and
// closing the pool would wait for it forever.
func TestWorkThatPanicsOrExitsIsRolledBack(t *testing.T) {
	for name, stop := range map[string]func(){"panic": func() { panic("boom") }, "goexit": runtime.Goexit} {
		tx := &stubTx{}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = recover() }()
			_ = NewTxManager(stubDatabase{tx: tx}).Within(t.Context(), func(context.Context) error {
				stop()
				return nil
			})
		}()
		<-done
		if !tx.rolledBack || tx.committed {
			t.Errorf("%s: tx = %+v, want rolled back", name, tx)
		}
	}
}

func TestFailedCommitIsReported(t *testing.T) {
	cause := errors.New("commit failed")
	err := NewTxManager(stubDatabase{tx: &stubTx{commitErr: cause}}).Within(t.Context(), func(context.Context) error { return nil })
	if !errors.Is(err, cause) {
		t.Errorf("err = %v", err)
	}
}

func TestOpenFailsWhenDatabaseIsUnreachable(t *testing.T) {
	// Nothing listens on port 1.
	db := NewDB("postgres://u:p@127.0.0.1:1/db?sslmode=disable")
	if err := db.Open(); err == nil {
		t.Fatal("Open succeeded")
	}
	db.Close() // safe after a failed Open
}
