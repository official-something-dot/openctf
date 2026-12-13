package instances

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/betauia/openctf/backend/internal/auth"
	"github.com/betauia/openctf/backend/internal/database"
	"github.com/betauia/openctf/backend/internal/database/dbgen"
	"github.com/betauia/openctf/backend/internal/httpx"
	"github.com/betauia/openctf/backend/internal/policy"
)

var (
	ErrNotFound         = errors.New("instance not found")
	ErrTooManyInstances = errors.New("team instance limit reached")
)

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/challenges/{cid}/instance", h.a.Optional(h.get))
	mux.HandleFunc("POST /api/challenges/{cid}/instance", h.a.Optional(h.start))
	mux.HandleFunc("DELETE /api/challenges/{cid}/instance", h.a.Optional(h.stop))
	mux.HandleFunc("POST /api/challenges/{cid}/instance/extend", h.a.Optional(h.extend))

	// Admin Routes
	mux.HandleFunc("GET /api/admin/instances", h.a.Authorise(policy.InstanceRead, h.adminGet))
	mux.HandleFunc("DELETE /api/admin/instances/{team}/{cid}", h.a.Authorise(policy.InstanceStop, h.adminStop))
}

func target(w http.ResponseWriter, r *http.Request, u *auth.User) (team, cid uuid.UUID, ok bool) {
	if u == nil {
		auth.Deny(w, u)
		return team, cid, false
	}
	cid, ok = httpx.PathID(w, r, "cid")
	if !ok {
		return
	}
	if u.TeamID == nil {
		httpx.Error(w, http.StatusBadRequest, "You are not in a team")
		return team, cid, false
	}
	return *u.TeamID, cid, true
}

// allowed checks action against res and answers 403 (or 500) when it is not allowed.
func (h *Handler) allowed(w http.ResponseWriter, r *http.Request, u *auth.User, action string, res policy.Resource) bool {
	ok, err := h.a.IsAllowed(r, u, action, res)
	if err != nil {
		httpx.InternalError(w, r, err)
		return false
	}
	if !ok {
		auth.Deny(w, u)
	}
	return ok
}

// teamResource is the team's instance of challenge cid, for the read and stop policies.
func teamResource(team, cid uuid.UUID) policy.Resource {
	return policy.Resource{ID: cid.String(), Attributes: map[string]any{"team_id": team.String()}}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, u *auth.User) {
	team, cid, ok := target(w, r, u)
	if !ok || !h.allowed(w, r, u, policy.InstanceRead, teamResource(team, cid)) {
		return
	}
	row, err := dbgen.New(h.pool).GetLiveInstance(r.Context(), dbgen.GetLiveInstanceParams{TeamID: team, ChallengeID: cid})
	if database.IsNotFound(err) {
		httpx.Error(w, http.StatusNotFound, "No running instance")
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	inst, err := h.rt.Get(r.Context(), team, cid)
	if errors.Is(err, ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "No running instance")
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	inst.ExpiresAt = row.ExpiresAt
	httpx.JSON(w, http.StatusOK, inst)
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request, u *auth.User) {
	team, cid, ok := target(w, r, u)
	if !ok {
		return
	}
	c, err := dbgen.New(h.pool).GetChallenge(r.Context(), dbgen.GetChallengeParams{ID: cid, IncludeHidden: true})
	if database.IsNotFound(err) {
		httpx.Error(w, http.StatusNotFound, "Challenge not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	res := policy.Resource{ID: cid.String(), Attributes: map[string]any{
		"visible":        c.IsVisible,
		"needs_instance": c.InstanceImage != nil && *c.InstanceImage != "",
		"team_id":        team.String(),
	}}
	if !h.allowed(w, r, u, policy.InstanceStart, res) {
		return
	}
	spec, err := h.loadSpec(r.Context(), team, c)
	if errors.Is(err, ErrNoInstance) {
		httpx.Error(w, http.StatusNotFound, "This challenge has no instance")
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	q := dbgen.New(h.pool)
	row, err := q.CreateInstance(r.Context(), dbgen.CreateInstanceParams{
		TeamID: team, ChallengeID: cid, TtlSeconds: int32(instanceTTL / time.Second),
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	inst, err := h.rt.Start(r.Context(), team, cid, spec)
	if errors.Is(err, ErrTooManyInstances) {
		// Free the row CreateInstance added, so the refused start doesn't hold a slot.
		_ = q.DeleteInstance(context.WithoutCancel(r.Context()), dbgen.DeleteInstanceParams{TeamID: team, ChallengeID: cid})
		httpx.Error(w, http.StatusConflict, "Your team has reached its instance limit. Stop an instance to start another.")
		return
	}
	if err != nil {
		ctx := context.WithoutCancel(r.Context())
		if _, getErr := h.rt.Get(ctx, team, cid); errors.Is(getErr, ErrNotFound) {
			_ = q.DeleteInstance(ctx, dbgen.DeleteInstanceParams{TeamID: team, ChallengeID: cid})
		}
		httpx.InternalError(w, r, err)
		return
	}
	inst.ExpiresAt = row.ExpiresAt
	httpx.JSON(w, http.StatusCreated, inst)
}

// extend adds extendBy to the instance's lifetime, but never leaves more than maxRemaining.
func (h *Handler) extend(w http.ResponseWriter, r *http.Request, u *auth.User) {
	team, cid, ok := target(w, r, u)
	if !ok || !h.allowed(w, r, u, policy.InstanceExtend, teamResource(team, cid)) {
		return
	}
	row, err := dbgen.New(h.pool).ExtendInstance(r.Context(), dbgen.ExtendInstanceParams{
		TeamID:        team,
		ChallengeID:   cid,
		ExtendSeconds: int32(extendBy / time.Second),
		MaxSeconds:    int32(maxRemaining / time.Second),
	})
	if database.IsNotFound(err) {
		httpx.Error(w, http.StatusNotFound, "No running instance")
		return
	}
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]time.Time{"expires_at": row.ExpiresAt})
}

// stop removes the instance's container and its row.
func (h *Handler) stop(w http.ResponseWriter, r *http.Request, u *auth.User) {
	team, cid, ok := target(w, r, u)
	if !ok || !h.allowed(w, r, u, policy.InstanceStop, teamResource(team, cid)) {
		return
	}
	// Container first: if removing it fails, the row stays and the reaper retries.
	if err := h.rt.Stop(r.Context(), team, cid); err != nil && !errors.Is(err, ErrNotFound) {
		httpx.InternalError(w, r, err)
		return
	}
	err := dbgen.New(h.pool).DeleteInstance(r.Context(), dbgen.DeleteInstanceParams{TeamID: team, ChallengeID: cid})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// admin routes
func (h *Handler) adminGet(w http.ResponseWriter, r *http.Request, u *auth.User) {
	rows, err := dbgen.New(h.pool).ListLiveInstancesAdmin(r.Context())
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rows)
}

func (h *Handler) adminStop(w http.ResponseWriter, r *http.Request, u *auth.User) {
	team, ok := httpx.PathID(w, r, "team")
	if !ok {
		return
	}
	cid, ok := httpx.PathID(w, r, "cid")
	if !ok {
		return
	}
	if err := h.rt.Stop(r.Context(), team, cid); err != nil && !errors.Is(err, ErrNotFound) {
		httpx.InternalError(w, r, err)
		return
	}
	err := dbgen.New(h.pool).DeleteInstance(r.Context(), dbgen.DeleteInstanceParams{TeamID: team, ChallengeID: cid})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
