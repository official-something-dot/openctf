-- +goose Up
-- Instances run on Docker or Kubernetes, so the columns are named after the
-- instance rather than the backend.
ALTER TABLE challenges RENAME COLUMN docker_image TO instance_image;
-- Port the service listens on inside the container. The port players connect to
-- is assigned by the runtime when the instance starts.
ALTER TABLE challenges RENAME COLUMN docker_port TO instance_port;

-- Per-challenge resource limits. NULL means "use the server default".
ALTER TABLE challenges
    ADD COLUMN instance_memory_mb  INTEGER CHECK (instance_memory_mb  > 0),
    ADD COLUMN instance_cpu_millis INTEGER CHECK (instance_cpu_millis > 0), -- 1000 = 1 CPU
    ADD COLUMN instance_pids_limit INTEGER CHECK (instance_pids_limit > 0);

-- One row per running instance. The expiry lives here rather than on the
-- container, because Docker labels cannot change and instances can be extended.
CREATE TABLE instances (
    team_id      UUID        NOT NULL REFERENCES teams(id)      ON DELETE CASCADE,
    challenge_id UUID        NOT NULL REFERENCES challenges(id) ON DELETE CASCADE,
    expires_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (team_id, challenge_id)
);
-- The clean-up job looks up expired instances.
CREATE INDEX instances_expires_at_idx ON instances (expires_at);

-- +goose Down
DROP TABLE instances;
ALTER TABLE challenges
    DROP COLUMN instance_memory_mb,
    DROP COLUMN instance_cpu_millis,
    DROP COLUMN instance_pids_limit;
ALTER TABLE challenges RENAME COLUMN instance_port TO docker_port;
ALTER TABLE challenges RENAME COLUMN instance_image TO docker_image;