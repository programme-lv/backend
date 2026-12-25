-- Messages shown behind the bell on the website.
CREATE TABLE notifications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_uuid uuid NOT NULL REFERENCES users(uuid) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('score_changed')),
    subm_uuid uuid NOT NULL REFERENCES submissions(uuid) ON DELETE CASCADE,
    old_eval_uuid uuid NOT NULL REFERENCES evaluations(uuid) ON DELETE CASCADE,
    new_eval_uuid uuid NOT NULL REFERENCES evaluations(uuid) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at timestamptz
);
CREATE INDEX notifications_user_uuid_idx ON notifications (user_uuid, id);
-- One unread notification per submission: a later rejudge replaces it.
CREATE UNIQUE INDEX notifications_unread_subm_idx ON notifications (subm_uuid) WHERE read_at IS NULL;

-- Tell the authors of submissions whose score changed when they were rejudged
-- on 25 December 2026, after two judging bugs were fixed (v2.27.1, v2.27.2).
WITH rejudged AS (
    SELECT s.uuid AS subm_uuid, s.author_uuid, e.uuid AS new_eval_uuid,
        COALESCE(NULLIF(e.received_score_tenths, 0), e.received_score * 10, 0) AS received,
        COALESCE(NULLIF(e.possible_score_tenths, 0), e.possible_score * 10, 0) AS possible,
        (SELECT p.uuid FROM evaluations p
         WHERE p.subm_uuid = s.uuid AND p.created_at < '2026-12-24 22:00+00'
             AND p.stage = 'finished' AND (p.error_type IS NULL OR p.error_type = 'compilation')
         ORDER BY p.created_at DESC LIMIT 1) AS old_eval_uuid
    FROM submissions s JOIN evaluations e ON e.uuid = s.curr_eval_uuid
    WHERE s.created_at < '2026-12-24 22:00+00' AND e.created_at >= '2026-12-24 22:00+00'
        AND e.stage = 'finished' AND (e.error_type IS NULL OR e.error_type = 'compilation')
)
INSERT INTO notifications (user_uuid, kind, subm_uuid, old_eval_uuid, new_eval_uuid)
SELECT r.author_uuid, 'score_changed', r.subm_uuid, r.old_eval_uuid, r.new_eval_uuid
FROM rejudged r
JOIN evaluations o ON o.uuid = r.old_eval_uuid
JOIN users u ON u.uuid = r.author_uuid
WHERE (COALESCE(NULLIF(o.received_score_tenths, 0), o.received_score * 10, 0),
       COALESCE(NULLIF(o.possible_score_tenths, 0), o.possible_score * 10, 0))
    IS DISTINCT FROM (r.received, r.possible);
