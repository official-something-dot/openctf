# Instances

A challenge can have a container that each team starts for itself, for example a vulnerable web app. The code is in [`internal/instances`](../internal/instances). The routes are listed in the [API reference](api.md#instances).

## Configuring a challenge

These columns on `challenges` control the instance (migration `00003_instance_columns.sql`). A challenge has an instance when `instance_image` is set and not empty.

| Column                | Default    | Notes                                                                |
| --------------------- | ---------- | -------------------------------------------------------------------- |
| `instance_image`      | _(none)_   | Image to run. Pulled on first start if it isn't on the host           |
| `instance_port`       | `80`       | TCP port the service listens on inside the container                 |
| `instance_memory_mb`  | `512`      | Memory limit. Swap is limited to the same amount                     |
| `instance_cpu_millis` | `1000`     | CPU limit, where 1000 is one CPU                                     |
| `instance_pids_limit` | `256`      | Most processes the container may run                                 |

`NULL` means the default. Positive values only.

## Lifetime

Each running instance has a row in the `instances` table, keyed by team and challenge, holding its `expires_at`. The expiry lives in Postgres rather than on the container because Docker labels can't be changed after creation.

- **Start** creates the row with a 30-minute lifetime, then starts the container. Starting again while the instance is live keeps the existing expiry, so repeated starts can't extend it.
- **Extend** adds 30 minutes, but never leaves more than 2 hours remaining.
- **Stop** removes the container first, then the row. If removing the container fails, the row stays and the reaper retries later.

The durations are constants in [`instances.go`](../internal/instances/instances.go).

## Limits

A team may run `MAX_INSTANCES` instances at once (default 3). The count is the number of distinct challenges the team has containers for, read from Docker. A start over the limit answers `409` and deletes the row it just created, so the refused start doesn't hold a slot.

## Reaper

`RunReaper` runs in the background from [`app.go`](../internal/httpserver/app.go) and stops when the server shuts down. Every 30 seconds it:

1. deletes expired rows (`ClaimExpiredInstances`) and removes their containers;
2. removes every managed container that has no live row (orphans, for example after a crash or a failed start).

Errors are logged and retried on the next tick.

## Docker runtime

`HOST_TYPE=docker` selects the Docker runtime, the only one so far. On startup the server pings Docker and creates the `openctf-network` bridge network if it is missing; failing either stops the server. The client reads the standard `DOCKER_HOST` and `DOCKER_*` variables. In Compose, the backend mounts `/var/run/docker.sock`.

Each container:

- is named `openctf-<team>-<challenge>-<hash>`, with the team and challenge names turned into ASCII slugs of at most 24 characters (`Blåbær` becomes `blabaer`), and the hash taken from the two IDs;
- is labelled `openctf.managed=true`, `openctf.team=<team id>` and `openctf.challenge=<challenge id>`. The runtime finds containers by these labels, not by name;
- joins `openctf-network`, where inter-container traffic is disabled (`enable_icc=false`), so instances can't reach each other;
- publishes `instance_port` on a random host port, which is returned as the instance's `port`;
- drops all capabilities except `CHOWN`, `SETUID`, `SETGID`, `DAC_OVERRIDE`, `FOWNER`, `NET_BIND_SERVICE` and `KILL`;
- runs with the memory, CPU and process limits above.

A stopped container left behind for a team and challenge is removed before a new one starts.

## Adding a runtime

A runtime implements the `Runtime` interface in [`instances.go`](../internal/instances/instances.go):

| Method  | Does                                                                                  |
| ------- | ------------------------------------------------------------------------------------- |
| `Get`   | Returns the running instance, or `ErrNotFound`                                        |
| `Start` | Starts the instance, or returns the running one. `ErrTooManyInstances` over the limit |
| `Stop`  | Removes everything belonging to the instance, or returns `ErrNotFound`                |
| `List`  | Returns the team and challenge of every instance it manages, for the reaper            |

Add a case for it to the `HOST_TYPE` switch in `New`. A Kubernetes runtime is stubbed out there.

## Permissions

The player routes check `instance:start`, `instance:read`, `instance:extend` and `instance:stop` (statements `TeamInstanceStart` and `TeamInstanceControl`, see [PBAC](policies.md)). Start needs a visible challenge with an instance, a team and a running CTF. The other actions need the instance to belong to the subject's team and a running CTF. A banned team can't start or extend (`DenyBannedTeam`).
