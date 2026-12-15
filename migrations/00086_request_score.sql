-- Request score (ADR-0128): the admin panel's "Ümumi bal" weighs on-time
-- resolves, first response within the norm and quality (not reopened).
-- Workspaces gain the weights (default 60/20/20, summing to 100) and the
-- first-response norms per kind in working minutes (default urgent 30,
-- normal 120). Nothing is stored per request: the score is computed from
-- the ADR-0126 tables when the panel is read.
--
-- Locking: ADD COLUMN with constant defaults is metadata-only; the CHECKs
-- validate the workspaces table once under its short ACCESS EXCLUSIVE lock
-- (a handful of rows).

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE workspaces
    ADD COLUMN score_on_time_weight  smallint NOT NULL DEFAULT 60,
    ADD COLUMN score_response_weight smallint NOT NULL DEFAULT 20,
    ADD COLUMN score_quality_weight  smallint NOT NULL DEFAULT 20,
    ADD COLUMN response_norm_urgent_min smallint NOT NULL DEFAULT 30,
    ADD COLUMN response_norm_normal_min smallint NOT NULL DEFAULT 120,
    ADD CONSTRAINT workspaces_score_weights_check CHECK (
        score_on_time_weight BETWEEN 0 AND 100 AND score_response_weight BETWEEN 0 AND 100
        AND score_quality_weight BETWEEN 0 AND 100
        AND score_on_time_weight + score_response_weight + score_quality_weight = 100),
    ADD CONSTRAINT workspaces_response_norms_check CHECK (
        response_norm_urgent_min BETWEEN 5 AND 1440 AND response_norm_normal_min BETWEEN 5 AND 1440);

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE workspaces
    DROP CONSTRAINT workspaces_response_norms_check,
    DROP CONSTRAINT workspaces_score_weights_check,
    DROP COLUMN response_norm_normal_min,
    DROP COLUMN response_norm_urgent_min,
    DROP COLUMN score_quality_weight,
    DROP COLUMN score_response_weight,
    DROP COLUMN score_on_time_weight;
