package instances

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"uuid"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
	"golang.org/x/text/unicode/norm"
)

type dockerRuntime struct {
	c    *client.Client
	host string
}

func newDockerRuntime(host string) (*dockerRuntime, error) {
	c, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if _, err := c.Ping(ctx, client.PingOptions{}); err != nil {
		return nil, err
	}
	d := &dockerRuntime{c: c, host: host}
	if err := d.ensureNetwork(ctx); err != nil {
		return nil, fmt.Errorf("ensure network %s: %w", instanceNetwork, err)
	}
	return d, nil
}

var _ Runtime = (*dockerRuntime)(nil)

const (
	labelManaged   = "openctf.managed"
	labelTeam      = "openctf.team"
	labelChallenge = "openctf.challenge"

	instanceNetwork = "openctf-network"
)

func instanceFilter(team, chall uuid.UUID) client.Filters {
	return make(client.Filters).Add("label",
		labelManaged+"=true",
		labelTeam+"="+team.String(),
		labelChallenge+"="+chall.String(),
	)
}

// Supporting Functions

func (d *dockerRuntime) ensureNetwork(ctx context.Context) error {
	_, err := d.c.NetworkInspect(ctx, instanceNetwork, client.NetworkInspectOptions{})
	if err == nil || !errdefs.IsNotFound(err) {
		return err
	}
	_, err = d.c.NetworkCreate(ctx, instanceNetwork, client.NetworkCreateOptions{
		Driver: "bridge",
		Options: map[string]string{
			"com.docker.network.bridge.enable_icc": "false",
			"com.docker.network.bridge.name":       "br-openctf",
		},
		Labels: map[string]string{labelManaged: "true"},
	})
	if errdefs.IsConflict(err) {
		return nil
	}
	return err
}

// inspectInstance builds an Instance from a container ID or name.
func (d *dockerRuntime) inspectInstance(ctx context.Context, idOrName string) (*Instance, error) {
	res, err := d.c.ContainerInspect(ctx, idOrName, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c := res.Container

	inst := &Instance{Host: d.host}
	if c.NetworkSettings != nil {
		for _, bindings := range c.NetworkSettings.Ports {
			for _, b := range bindings {
				if port, err := strconv.Atoi(b.HostPort); err == nil && port != 0 {
					inst.Port = port
					break
				}
			}
			if inst.Port != 0 {
				break
			}
		}
	}
	return inst, nil
}

// instanceName gives a readable container name like "openctf-my-team-web-101-3f9a2c1e".
func instanceName(team, chall uuid.UUID, spec Spec) string {
	sum := sha256.Sum256(append(team[:], chall[:]...))
	return "openctf-" + slug(spec.TeamName, "team") + "-" + slug(spec.ChallengeName, "challenge") +
		"-" + hex.EncodeToString(sum[:4])
}

// pull downloads image and waits until the pull has finished.
func (d *dockerRuntime) pull(ctx context.Context, image string) error {
	resp, err := d.c.ImagePull(ctx, image, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	return resp.Wait(ctx)
}

// letterSpelling spells letters that don't decompose into a base letter plus accents.
var letterSpelling = map[rune]string{
	'æ': "ae", 'ø': "o", 'œ': "oe", 'ß': "ss", 'þ': "th", 'ð': "d", 'đ': "d", 'ł': "l", 'ı': "i",
}

// transliterate spells s in ASCII where it can: accents are dropped ("å" -> "a",
// "é" -> "e") and letters like "æ" and "ø" are spelled out. Other characters are kept.
func transliterate(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if sp, ok := letterSpelling[r]; ok {
			b.WriteString(sp)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func slug(s, fallback string) string {
	const maxLen = 24
	var b strings.Builder
	dash := false
	for _, r := range transliterate(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
		if b.Len() >= maxLen {
			break
		}
	}
	out := strings.TrimRight(b.String(), "-")
	if len(out) > maxLen {
		out = strings.TrimRight(out[:maxLen], "-")
	}
	if out == "" {
		return fallback
	}
	return out
}

// teamInstances returns how many challenges the team has an instance of.
// Several containers for one challenge (a stale one left by a crash) count once.
func (d *dockerRuntime) teamInstances(ctx context.Context, team uuid.UUID) (int, error) {
	existing, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		All: true,
		Filters: make(client.Filters).Add("label",
			labelManaged+"=true",
			labelTeam+"="+team.String(),
		),
	})
	if err != nil {
		return 0, err
	}
	challenges := map[string]bool{}
	for _, c := range existing.Items {
		challenges[c.Labels[labelChallenge]] = true
	}
	return len(challenges), nil
}

// Docker runtime functions

// get running instance
func (d *dockerRuntime) Get(ctx context.Context, team, chall uuid.UUID) (*Instance, error) {
	existing, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		Filters: instanceFilter(team, chall), // running only
	})
	if err != nil {
		return nil, err
	}
	if len(existing.Items) == 0 {
		return nil, ErrNotFound
	}
	return d.inspectInstance(ctx, existing.Items[0].ID)
}

// create new instance
func (d *dockerRuntime) Start(ctx context.Context, team, chall uuid.UUID, spec Spec) (*Instance, error) {
	existing, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: instanceFilter(team, chall),
	})
	if err != nil {
		return nil, err
	}
	for _, c := range existing.Items {
		if c.State == container.StateRunning {
			return d.inspectInstance(ctx, c.ID)
		}
	}
	for _, c := range existing.Items {
		_, err := d.c.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true})
		if err != nil && !errdefs.IsNotFound(err) {
			return nil, fmt.Errorf("remove stale %s: %w", c.ID, err)
		}
	}

	instanceCount, err := d.teamInstances(ctx, team)
	if err != nil {
		return nil, fmt.Errorf("count team instances: %w", err)
	}
	if instanceCount >= spec.MaxTeamInstances {
		return nil, ErrTooManyInstances
	}

	containerPort, err := network.ParsePort(fmt.Sprintf("%d/tcp", spec.Port))
	if err != nil {
		return nil, err
	}
	opts := client.ContainerCreateOptions{
		Name: instanceName(team, chall, spec),
		Config: &container.Config{
			Image:        spec.Image,
			ExposedPorts: network.PortSet{containerPort: {}},
			Labels: map[string]string{
				labelManaged:   "true",
				labelTeam:      team.String(),
				labelChallenge: chall.String(),
			},
		},
		HostConfig: &container.HostConfig{
			NetworkMode:  container.NetworkMode(instanceNetwork),
			PortBindings: network.PortMap{containerPort: {{}}},
			CapDrop:      []string{"ALL"},
			CapAdd:       []string{"CHOWN", "SETUID", "SETGID", "DAC_OVERRIDE", "FOWNER", "NET_BIND_SERVICE", "KILL"},
			Resources: container.Resources{
				Memory:     spec.MemoryMB << 20,
				MemorySwap: spec.MemoryMB << 20,
				NanoCPUs:   spec.CPUMillis * 1_000_000,
				PidsLimit:  &spec.PidsLimit,
			},
		},
	}

	created, err := d.c.ContainerCreate(ctx, opts)
	if errdefs.IsNotFound(err) {
		if err := d.pull(ctx, spec.Image); err != nil {
			return nil, fmt.Errorf("pull %s: %w", spec.Image, err)
		}
		created, err = d.c.ContainerCreate(ctx, opts)
	}
	if errdefs.IsConflict(err) {
		return d.inspectInstance(ctx, opts.Name)
	}
	if err != nil {
		return nil, err
	}

	if _, err := d.c.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		// Don't leave a created-but-dead container behind.
		_, _ = d.c.ContainerRemove(context.WithoutCancel(ctx), created.ID, client.ContainerRemoveOptions{Force: true})
		return nil, err
	}
	return d.inspectInstance(ctx, created.ID)
}

// Stop force-removes every container of the team's instance of chall.
func (d *dockerRuntime) Stop(ctx context.Context, team, chall uuid.UUID) error {
	existing, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: instanceFilter(team, chall),
	})
	if err != nil {
		return err
	}
	if len(existing.Items) == 0 {
		return ErrNotFound
	}
	for _, c := range existing.Items {
		_, err := d.c.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{Force: true})
		// Conflict: another Stop (the reaper, an admin) is already removing it.
		if err != nil && !errdefs.IsNotFound(err) && !errdefs.IsConflict(err) {
			return fmt.Errorf("remove %s: %w", c.ID, err)
		}
	}
	return nil
}

// List returns the team and challenge of every managed container.
func (d *dockerRuntime) List(ctx context.Context) ([]Key, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", labelManaged+"=true"),
	})
	if err != nil {
		return nil, err
	}
	seen := map[Key]bool{}
	var keys []Key
	for _, c := range res.Items {
		team, errT := uuid.Parse(c.Labels[labelTeam])
		chall, errC := uuid.Parse(c.Labels[labelChallenge])
		if errT != nil || errC != nil {
			continue
		}
		k := Key{Team: team, Challenge: chall}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return keys, nil
}
