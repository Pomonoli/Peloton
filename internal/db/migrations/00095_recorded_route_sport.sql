-- +goose Up
ALTER TABLE recorded_routes
    ADD COLUMN activity_type text NOT NULL DEFAULT 'ride' CHECK (activity_type IN ('ride', 'run'));

ALTER TABLE recorded_route_tracks
    ADD COLUMN activity_type text NOT NULL DEFAULT 'ride' CHECK (activity_type IN ('ride', 'run'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION queue_recorded_route() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'activities' THEN
        IF NEW.type IN ('ride', 'run') AND NEW.primary_stream_source_id IS NOT NULL
            OR TG_OP = 'UPDATE' AND OLD.type IN ('ride', 'run') AND OLD.primary_stream_source_id IS NOT NULL THEN
            INSERT INTO recorded_route_queue (activity_id, available_at) VALUES (NEW.id, now())
            ON CONFLICT (activity_id) DO UPDATE
            SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
        END IF;
    ELSE
        INSERT INTO recorded_route_queue (activity_id, available_at)
        SELECT id, now() FROM activities WHERE type IN ('ride', 'run') AND primary_stream_source_id = NEW.id
        ON CONFLICT (activity_id) DO UPDATE
        SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION queue_recorded_route_user() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO recorded_route_queue (activity_id, available_at)
    SELECT id, now() FROM activities WHERE user_id = NEW.id AND type IN ('ride', 'run')
        AND deleted_at IS NULL AND primary_stream_source_id IS NOT NULL
    ORDER BY id
    ON CONFLICT (activity_id) DO UPDATE
    SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

INSERT INTO recorded_route_queue (activity_id, available_at, live)
SELECT id, LEAST(start_time, now()), false
FROM activities
WHERE type = 'run' AND deleted_at IS NULL AND primary_stream_source_id IS NOT NULL
ON CONFLICT (activity_id) DO NOTHING;

-- Legacy running records used a different timing algorithm and can be rebuilt
-- from their existing sources with records recompute.
DELETE FROM best_efforts WHERE activity_type = 'run';

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION queue_recorded_route() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'activities' THEN
        IF NEW.type = 'ride' AND NEW.primary_stream_source_id IS NOT NULL
            OR TG_OP = 'UPDATE' AND OLD.type = 'ride' AND OLD.primary_stream_source_id IS NOT NULL THEN
            INSERT INTO recorded_route_queue (activity_id, available_at) VALUES (NEW.id, now())
            ON CONFLICT (activity_id) DO UPDATE
            SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
        END IF;
    ELSE
        INSERT INTO recorded_route_queue (activity_id, available_at)
        SELECT id, now() FROM activities WHERE type = 'ride' AND primary_stream_source_id = NEW.id
        ON CONFLICT (activity_id) DO UPDATE
        SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION queue_recorded_route_user() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO recorded_route_queue (activity_id, available_at)
    SELECT id, now() FROM activities WHERE user_id = NEW.id AND type = 'ride'
        AND deleted_at IS NULL AND primary_stream_source_id IS NOT NULL
    ORDER BY id
    ON CONFLICT (activity_id) DO UPDATE
    SET generation = recorded_route_queue.generation + 1, attempts = 0, live = true, available_at = EXCLUDED.available_at;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

ALTER TABLE recorded_route_tracks DROP COLUMN activity_type;
ALTER TABLE recorded_routes DROP COLUMN activity_type;
