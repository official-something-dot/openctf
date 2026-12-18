package instances

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTeamLocksExclusive(t *testing.T) {
	var l teamLocks
	team := uuid.New()
	var inside, maxInside atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			release, err := l.acquire(context.Background(), team)
			if err != nil {
				t.Error(err)
				return
			}
			n := inside.Add(1)
			for {
				m := maxInside.Load()
				if n <= m || maxInside.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			inside.Add(-1)
			release()
		})
	}
	wg.Wait()
	if got := maxInside.Load(); got != 1 {
		t.Fatalf("%d holders at once, want 1", got)
	}
	if len(l.m) != 0 {
		t.Fatalf("%d entries left in the map, want 0", len(l.m))
	}
}

func TestTeamLocksIndependentTeams(t *testing.T) {
	var l teamLocks
	r1, err := l.acquire(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	r2, err := l.acquire(ctx, uuid.New())
	if err != nil {
		t.Fatalf("other team blocked: %v", err)
	}
	r2()
}

func TestTeamLocksWaitHonoursContext(t *testing.T) {
	var l teamLocks
	team := uuid.New()
	release, err := l.acquire(context.Background(), team)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := l.acquire(ctx, team); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	release()
	if len(l.m) != 0 {
		t.Fatalf("%d entries left in the map, want 0", len(l.m))
	}
}

// TestLockTeamAcrossProcesses uses two Handlers, as two backend processes would:
// only the advisory lock stands between them.
func TestLockTeamAcrossProcesses(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	a, b := &Handler{pool: pool}, &Handler{pool: pool}
	team := uuid.New()

	_, unlock, err := a.lockTeam(context.Background(), team)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, _, err := b.lockTeam(ctx, team); err == nil {
		t.Fatal("second process took a held lock")
	}

	unlock()
	_, unlock2, err := b.lockTeam(context.Background(), team)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	unlock2()

	// The cancelled wait must not have left a lock behind on a pooled connection.
	var held int
	err = pool.QueryRow(context.Background(),
		"SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = $1::oid AND objid = $2::oid",
		uint32(lockSpace), uint32(teamLockKey(team))).Scan(&held)
	if err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Fatalf("%d advisory locks still held", held)
	}
}
