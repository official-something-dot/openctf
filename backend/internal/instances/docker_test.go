package instances

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/moby/moby/client"
)

// ---- Unit tests: no Docker needed ----

func TestSlug(t *testing.T) {
	tests := []struct {
		name, in, fallback, want string
	}{
		{"lowercases", "MyTeam", "team", "myteam"},
		{"spaces become one dash", "my   team", "team", "my-team"},
		{"symbols become one dash", "web!!101", "x", "web-101"},
		{"no leading dash", "  --hello", "x", "hello"},
		{"no trailing dash", "hello!!", "x", "hello"},
		{"accents dropped", "Café Ålesund", "x", "cafe-alesund"},
		{"norwegian letters spelled", "Æøå Blåbær", "x", "aeoa-blabaer"},
		{"other spelled letters", "Straße Łódź", "x", "strasse-lodz"},
		{"non-latin dropped", "日本 team", "x", "team"},
		{"empty uses fallback", "", "team", "team"},
		{"only symbols uses fallback", "!!!", "challenge", "challenge"},
		{"cut to 24", strings.Repeat("a", 40), "x", strings.Repeat("a", 24)},
		{"no trailing dash after cut", strings.Repeat("a", 23) + " b", "x", strings.Repeat("a", 23)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := slug(tt.in, tt.fallback); got != tt.want {
				t.Errorf("slug(%q, %q) = %q, want %q", tt.in, tt.fallback, got, tt.want)
			}
		})
	}
}

// Docker container names must match [a-zA-Z0-9][a-zA-Z0-9_.-]+.
var dockerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)

func TestInstanceName(t *testing.T) {
	team, chall := uuid.NewV7(), uuid.NewV7()
	spec := Spec{TeamName: "Ålesund Hackers!", ChallengeName: "Web 101: SQLi"}

	name := instanceName(team, chall, spec)
	if !dockerName.MatchString(name) {
		t.Fatalf("instanceName = %q, not a valid Docker container name", name)
	}
	if !strings.HasPrefix(name, "openctf-alesund-hackers-web-101-sqli-") {
		t.Errorf("instanceName = %q, want readable team and challenge slugs", name)
	}
	if again := instanceName(team, chall, spec); again != name {
		t.Errorf("instanceName not deterministic: %q then %q", name, again)
	}
	// The hash, not the display names, keeps instances apart.
	if other := instanceName(uuid.NewV7(), chall, spec); other == name {
		t.Errorf("different teams with the same name got the same container name %q", name)
	}
	if other := instanceName(team, uuid.NewV7(), spec); other == name {
		t.Errorf("different challenges with the same name got the same container name %q", name)
	}
}

// ---- Integration tests: need a Docker daemon ----

// testImage is a small image that listens on testPort. OPENCTF_TEST_IMAGE overrides it,
// for example to use a mirror; the override must also listen on port 80.
const testPort = 80

// testHost is the public hostname the test runtime reports for its instances.
const testHost = "instances.test"

func testImage() string {
	if img := os.Getenv("OPENCTF_TEST_IMAGE"); img != "" {
		return img
	}
	return "traefik/whoami:v1.10.3"
}

// newTestRuntime connects to Docker, or skips the test when -short is set or no daemon
// is reachable.
func newTestRuntime(t *testing.T) *dockerRuntime {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping Docker test in -short mode")
	}
	d, err := newDockerRuntime(testHost)
	if err != nil {
		t.Skipf("Docker not available: %v", err)
	}
	t.Cleanup(func() { _ = d.c.Close() })
	return d
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func testSpec() Spec {
	return Spec{
		Image:         testImage(),
		Port:          testPort,
		MemoryMB:      64,
		CPUMillis:     250,
		PidsLimit:     32,
		TeamName:      "test team",
		ChallengeName: "test challenge",

		MaxTeamInstances: 3,
	}
}

// startInstance starts a fresh instance with random ids and removes it when the test ends.
func startInstance(t *testing.T, d *dockerRuntime) (team, chall uuid.UUID, inst *Instance) {
	t.Helper()
	team, chall = uuid.NewV7(), uuid.NewV7()
	t.Cleanup(func() {
		err := d.Stop(context.Background(), team, chall)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	inst, err := d.Start(testCtx(t), team, chall, testSpec())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	return team, chall, inst
}

// containerIDs returns the IDs of every container (running or not) of the instance.
func containerIDs(t *testing.T, d *dockerRuntime, team, chall uuid.UUID) []string {
	t.Helper()
	res, err := d.c.ContainerList(testCtx(t), client.ContainerListOptions{
		All:     true,
		Filters: instanceFilter(team, chall),
	})
	if err != nil {
		t.Fatalf("ContainerList: %v", err)
	}
	ids := make([]string, 0, len(res.Items))
	for _, c := range res.Items {
		ids = append(ids, c.ID)
	}
	return ids
}

func TestDockerStartPublishesPort(t *testing.T) {
	d := newTestRuntime(t)
	_, _, inst := startInstance(t, d)
	if inst.Port <= 0 || inst.Port > 65535 {
		t.Errorf("Start returned port %d, want a published host port", inst.Port)
	}
	if inst.Host != testHost {
		t.Errorf("Start returned host %q, want %q", inst.Host, testHost)
	}
}

func TestDockerGet(t *testing.T) {
	d := newTestRuntime(t)
	ctx := testCtx(t)

	if _, err := d.Get(ctx, uuid.NewV7(), uuid.NewV7()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get of unknown instance: err = %v, want ErrNotFound", err)
	}

	team, chall, started := startInstance(t, d)
	got, err := d.Get(ctx, team, chall)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Port != started.Port || got.Host != started.Host {
		t.Errorf("Get = %s:%d, Start = %s:%d", got.Host, got.Port, started.Host, started.Port)
	}
}

func TestDockerStartIsIdempotent(t *testing.T) {
	d := newTestRuntime(t)
	team, chall, first := startInstance(t, d)
	before := containerIDs(t, d, team, chall)

	second, err := d.Start(testCtx(t), team, chall, testSpec())
	if err != nil {
		t.Fatalf("second Start: %v", err)
	}
	if second.Port != first.Port {
		t.Errorf("second Start port = %d, want the running instance's %d", second.Port, first.Port)
	}
	if after := containerIDs(t, d, team, chall); !slices.Equal(before, after) {
		t.Errorf("second Start changed containers: %v -> %v", before, after)
	}
}

// A container that exists but is not running (left by a crash) is replaced on Start.
func TestDockerStartReplacesStoppedContainer(t *testing.T) {
	d := newTestRuntime(t)
	ctx := testCtx(t)
	team, chall, _ := startInstance(t, d)

	old := containerIDs(t, d, team, chall)
	if len(old) != 1 {
		t.Fatalf("got %d containers after Start, want 1", len(old))
	}
	if _, err := d.c.ContainerStop(ctx, old[0], client.ContainerStopOptions{}); err != nil {
		t.Fatalf("ContainerStop: %v", err)
	}
	if _, err := d.Get(ctx, team, chall); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get of stopped instance: err = %v, want ErrNotFound", err)
	}

	if _, err := d.Start(ctx, team, chall, testSpec()); err != nil {
		t.Fatalf("Start after crash: %v", err)
	}
	now := containerIDs(t, d, team, chall)
	if len(now) != 1 || now[0] == old[0] {
		t.Errorf("containers after restart = %v, want one new container replacing %s", now, old[0])
	}
}

func TestDockerStartAppliesLimits(t *testing.T) {
	d := newTestRuntime(t)
	team, chall, _ := startInstance(t, d)
	ids := containerIDs(t, d, team, chall)
	if len(ids) != 1 {
		t.Fatalf("got %d containers, want 1", len(ids))
	}

	res, err := d.c.ContainerInspect(testCtx(t), ids[0], client.ContainerInspectOptions{})
	if err != nil {
		t.Fatalf("ContainerInspect: %v", err)
	}
	c, spec := res.Container, testSpec()
	if c.HostConfig == nil {
		t.Fatal("container has no HostConfig")
	}
	r := c.HostConfig.Resources
	if want := spec.MemoryMB << 20; r.Memory != want {
		t.Errorf("Memory = %d, want %d", r.Memory, want)
	}
	if want := spec.CPUMillis * 1_000_000; r.NanoCPUs != want {
		t.Errorf("NanoCPUs = %d, want %d", r.NanoCPUs, want)
	}
	if r.PidsLimit == nil || *r.PidsLimit != spec.PidsLimit {
		t.Errorf("PidsLimit = %v, want %d", r.PidsLimit, spec.PidsLimit)
	}
	for k, want := range map[string]string{
		labelManaged: "true", labelTeam: team.String(), labelChallenge: chall.String(),
	} {
		if got := c.Config.Labels[k]; got != want {
			t.Errorf("label %s = %q, want %q", k, got, want)
		}
	}
}

func TestDockerStop(t *testing.T) {
	d := newTestRuntime(t)
	ctx := testCtx(t)

	if err := d.Stop(ctx, uuid.NewV7(), uuid.NewV7()); !errors.Is(err, ErrNotFound) {
		t.Errorf("Stop of unknown instance: err = %v, want ErrNotFound", err)
	}

	team, chall, _ := startInstance(t, d)
	if err := d.Stop(ctx, team, chall); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if ids := containerIDs(t, d, team, chall); len(ids) != 0 {
		t.Errorf("containers left after Stop: %v", ids)
	}
	if _, err := d.Get(ctx, team, chall); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after Stop: err = %v, want ErrNotFound", err)
	}
}

func TestDockerList(t *testing.T) {
	d := newTestRuntime(t)
	team, chall, _ := startInstance(t, d)
	want := Key{Team: team, Challenge: chall}

	keys, err := d.List(testCtx(t))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if n := countKey(keys, want); n != 1 {
		t.Errorf("List has %d entries for %v, want 1", n, want)
	}

	if err := d.Stop(testCtx(t), team, chall); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	keys, err = d.List(testCtx(t))
	if err != nil {
		t.Fatalf("List after Stop: %v", err)
	}
	if countKey(keys, want) != 0 {
		t.Errorf("List still has %v after Stop", want)
	}
}

func countKey(keys []Key, k Key) int {
	n := 0
	for _, x := range keys {
		if x == k {
			n++
		}
	}
	return n
}
