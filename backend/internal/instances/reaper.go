package instances

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/betauia/openctf/backend/internal/database/dbgen"
)

const reapInterval = 30 * time.Second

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

func (h *Handler) reap(ctx context.Context) {
	q := dbgen.New(h.pool)

	expired, err := q.ClaimExpiredInstances(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "claim expired instances", "err", err)
		return
	}
	for _, e := range expired {
		h.remove(ctx, Key{Team: e.TeamID, Challenge: e.ChallengeID}, "expired")
	}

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
	isLive := make(map[Key]bool, len(live))
	for _, l := range live {
		isLive[Key{Team: l.TeamID, Challenge: l.ChallengeID}] = true
	}
	for _, k := range running {
		if !isLive[k] {
			h.remove(ctx, k, "orphaned")
		}
	}
}

func (h *Handler) remove(ctx context.Context, k Key, why string) {
	err := h.rt.Stop(ctx, k.Team, k.Challenge)
	if errors.Is(err, ErrNotFound) {
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "remove instance", "reason", why, "team", k.Team, "challenge", k.Challenge, "err", err)
		return
	}
	slog.InfoContext(ctx, "removed instance", "reason", why, "team", k.Team, "challenge", k.Challenge)
}
