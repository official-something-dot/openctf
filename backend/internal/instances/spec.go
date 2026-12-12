package instances

import (
	"context"
	"errors"
	"uuid"

	"github.com/betauia/openctf/backend/internal/database/dbgen"
)

var ErrNoInstance = errors.New("challenge has no instance")

const (
	defaultMemoryMB  = 512
	defaultCPUMillis = 1000 // 1 CPU
	defaultPidsLimit = 256
)

type Spec struct {
	Image            string
	Port             int
	MemoryMB         int64
	CPUMillis        int64
	PidsLimit        int64
	TeamName         string
	ChallengeName    string
	MaxTeamInstances int
}

func (h *Handler) loadSpec(ctx context.Context, team uuid.UUID, c dbgen.Challenge) (Spec, error) {
	if c.InstanceImage == nil || *c.InstanceImage == "" {
		return Spec{}, ErrNoInstance
	}
	q := dbgen.New(h.pool)
	t, err := q.GetTeam(ctx, dbgen.GetTeamParams{ID: team, IncludeHidden: true})
	if err != nil {
		return Spec{}, err
	}
	spec := Spec{
		Image:            *c.InstanceImage,
		Port:             int(orDefault(c.InstancePort, 80)),
		MemoryMB:         orDefault(c.InstanceMemoryMb, defaultMemoryMB),
		CPUMillis:        orDefault(c.InstanceCpuMillis, defaultCPUMillis),
		PidsLimit:        orDefault(c.InstancePidsLimit, defaultPidsLimit),
		TeamName:         t.Name,
		ChallengeName:    c.Title,
		MaxTeamInstances: h.maxInstances,
	}
	return spec, nil
}

func orDefault(v *int32, def int64) int64 {
	if v == nil {
		return def
	}
	return int64(*v)
}
