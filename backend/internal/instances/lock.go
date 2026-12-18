package instances

import (
	"context"
	"hash/fnv"
	"sync"
	"time"
	"uuid"

	"github.com/betauia/openctf/backend/internal/database/dbgen"
)

// lockSpace is the first key of every instance advisory lock, so they can't
// collide with advisory locks taken for anything else.
const lockSpace int32 = 0x696e7374 // "inst"

const unlockTimeout = 5 * time.Second

// teamLocks holds one in-process lock per team. Requests wait here, before
// taking a database connection, so waiters can't use up the pool.
type teamLocks struct {
	mu sync.Mutex
	m  map[uuid.UUID]*teamLock
}

type teamLock struct {
	sem  chan struct{} // holds one token while locked
	refs int           // holders and waiters; the entry is dropped at zero
}

func (l *teamLocks) acquire(ctx context.Context, team uuid.UUID) (release func(), err error) {
	l.mu.Lock()
	if l.m == nil {
		l.m = map[uuid.UUID]*teamLock{}
	}
	tl := l.m[team]
	if tl == nil {
		tl = &teamLock{sem: make(chan struct{}, 1)}
		l.m[team] = tl
	}
	tl.refs++
	l.mu.Unlock()

	drop := func() {
		l.mu.Lock()
		tl.refs--
		if tl.refs == 0 {
			delete(l.m, team)
		}
		l.mu.Unlock()
	}
	select {
	case tl.sem <- struct{}{}:
		return func() { <-tl.sem; drop() }, nil
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
}

// lockTeam serialises every change to the team's instances (start, stop,
// reset, reaping), here and in any other backend process. The team limit is
// checked under the same lock, so concurrent starts can't exceed it.
//
// It returns queries bound to the connection holding the lock: use them for
// the locked work, so it needs no second connection. ctx only bounds the wait;
// call unlock when done.
func (h *Handler) lockTeam(ctx context.Context, team uuid.UUID) (q *dbgen.Queries, unlock func(), err error) {
	release, err := h.locks.acquire(ctx, team)
	if err != nil {
		return nil, nil, err
	}
	conn, err := h.pool.Acquire(ctx)
	if err != nil {
		release()
		return nil, nil, err
	}
	key := teamLockKey(team)
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1, $2)", lockSpace, key); err != nil {
		// A cancel can race the grant: close the connection so the server
		// drops any lock it holds, instead of returning it to the pool.
		_ = conn.Conn().Close(context.WithoutCancel(ctx))
		conn.Release()
		release()
		return nil, nil, err
	}
	unlock = func() {
		uctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
		defer cancel()
		if _, err := conn.Exec(uctx, "SELECT pg_advisory_unlock($1, $2)", lockSpace, key); err != nil {
			_ = conn.Conn().Close(uctx)
		}
		conn.Release()
		release()
	}
	return dbgen.New(conn), unlock, nil
}

// teamLockKey hashes the team to an advisory lock key. Two teams sharing a key
// only wait for each other; they never interfere.
func teamLockKey(team uuid.UUID) int32 {
	h := fnv.New32a()
	h.Write(team[:])
	return int32(h.Sum32())
}
