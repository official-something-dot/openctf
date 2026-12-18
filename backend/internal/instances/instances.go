package instances

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/betauia/openctf/backend/internal/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Runtime interface {
	Get(ctx context.Context, team, chall uuid.UUID) (*Instance, error)
	Start(ctx context.Context, team, chall uuid.UUID, spec Spec) (*Instance, error)
	Stop(ctx context.Context, team, chall uuid.UUID) error
	List(ctx context.Context) ([]Key, error)
}

// Key names one team's instance of one challenge.
type Key struct {
	Team      uuid.UUID
	Challenge uuid.UUID
}

// Instance lifetimes.
const (
	instanceTTL  = 30 * time.Minute // lifetime of a new instance
	extendBy     = 30 * time.Minute // added by each extend request
	maxRemaining = 1 * time.Hour    // an extend never leaves more than this
)

type Handler struct {
	pool         *pgxpool.Pool
	a            *auth.Auth
	publish      func(event string, data any)
	rt           Runtime
	maxInstances int
	locks        teamLocks
}

type Instance struct {
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	ExpiresAt time.Time `json:"expires_at"`
}

// New connects to the instance runtime named by hostType. host is the public hostname
// players connect to; it is returned as each instance's Host.
func New(pool *pgxpool.Pool, a *auth.Auth, hostType, host string, maxInstances int, publish func(string, any)) (*Handler, error) {
	var rt Runtime
	var err error
	switch hostType {
	case "docker":
		rt, err = newDockerRuntime(host)
	// case "kubernetes":
	// 	rt, err = newK8sRuntime()
	default:
		return nil, fmt.Errorf("unknown HOST_TYPE %q", hostType)
	}
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", hostType, err)
	}
	return &Handler{pool: pool, a: a, publish: publish, rt: rt, maxInstances: maxInstances}, nil
}
