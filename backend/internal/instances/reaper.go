package instances

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/betauia/openctf/backend/internal/database"
	"github.com/betauia/openctf/backend/internal/database/dbgen"
)

const (
	reapInterval = 30 * time.Second
	// reapLockWait is how long the reaper waits for a busy team (one pulling an
	// image, say) before leaving its containers to the next pass.
	reapLockWait = 5 * time.Second
)

func (h *Handler) RunReaper(ctx context.Context) {
	t := time.NewTicker(reapInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			h.reap(ctx)
		}
	}
}

// reap removes every container without a live row: expired instances and
// orphans. An expired row is no instance, so dropping those rows needs no lock;
// each container is removed under its team's lock, after checking again that
// no start or reset has made it live since it was listed.
func (h *Handler) reap(ctx context.Context) {
	q := dbgen.New(h.pool)

	expired, err := q.ClaimExpiredInstances(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "claim expired instances", "err", err)
		return
	}
	isExpired := make(map[Key]bool, len(expired))
	for _, e := range expired {
		isExpired[Key{Team: e.TeamID, Challenge: e.ChallengeID}] = true
	}

	// Containers before rows: a start adds its row before its container, so a
	// container listed here has its row in the list below unless it is gone.
	running, err := h.rt.List(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "list instance containers", "err", err)
		return
	}
	live, err := q.ListLiveInstances(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "list live instances", "err", err)
		return
	}
	seen := make(map[Key]bool, len(live)+len(running))
	for _, l := range live {
		seen[Key{Team: l.TeamID, Challenge: l.ChallengeID}] = true
	}
	for _, k := range running {
		if seen[k] {
			continue // live, or a duplicate container of one already handled
		}
		seen[k] = true
		why := "orphaned"
		if isExpired[k] {
			why = "expired"
		}
		h.reapInstance(ctx, k, why)
	}
}

func (h *Handler) reapInstance(ctx context.Context, k Key, why string) {
	lctx, cancel := context.WithTimeout(ctx, reapLockWait)
	q, unlock, err := h.lockTeam(lctx, k.Team)
	cancel()
	if err != nil {
		slog.WarnContext(ctx, "skip reaping instance", "reason", why, "team", k.Team, "challenge", k.Challenge, "err", err)
		return
	}
	defer unlock()

	_, err = q.GetLiveInstance(ctx, dbgen.GetLiveInstanceParams{TeamID: k.Team, ChallengeID: k.Challenge})
	if err == nil {
		return // started again since it was listed
	}
	if !database.IsNotFound(err) {
		slog.ErrorContext(ctx, "check instance before reaping", "team", k.Team, "challenge", k.Challenge, "err", err)
		return
	}
	err = h.rt.Stop(ctx, k.Team, k.Challenge)
	if errors.Is(err, ErrNotFound) {
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "remove instance", "reason", why, "team", k.Team, "challenge", k.Challenge, "err", err)
		return
	}
	slog.InfoContext(ctx, "removed instance", "reason", why, "team", k.Team, "challenge", k.Challenge)
}
