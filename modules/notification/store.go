// Package notification stores the messages a user sees behind the bell on the
// website.
package notification

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// KindScoreChanged means that a rejudge changed the score of a submission.
const KindScoreChanged = "score_changed"

// Notification is a message to one user.
type Notification struct {
	ID          int64
	Kind        string
	CreatedAt   time.Time
	Unread      bool
	SubmShortID string
	TaskShortID string
	TaskName    string
	Old, New    Score
}

// Score is a result in tenths of a point.
type Score struct {
	ReceivedTenths int
	PossibleTenths int
}

// Store keeps notifications in Postgres. Scores are read from the evaluations
// a notification refers to, so they are not stored twice.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

const (
	// settled excludes evaluations that failed because of the judge itself.
	// The author's score did not really change to the result of those.
	settled = `%[1]s.stage = 'finished' AND (%[1]s.error_type IS NULL OR %[1]s.error_type = 'compilation')`

	// score selects received and possible tenths. Old evaluations have only
	// whole points.
	score = `COALESCE(NULLIF(%[1]s.received_score_tenths, 0), %[1]s.received_score * 10, 0),
		COALESCE(NULLIF(%[1]s.possible_score_tenths, 0), %[1]s.possible_score * 10, 0)`
)

// NotifyIfScoreChanged tells the author if evalUUID gave their submission a different
// score than the one they last knew. It does nothing for the first evaluation
// of a submission and for evaluations that have been replaced.
//
// While a notification is unread, further rejudges update it, and it goes away
// if the score returns to what it was.
func (s *Store) NotifyIfScoreChanged(ctx context.Context, evalUUID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var subm, author uuid.UUID
	var createdAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT s.uuid, s.author_uuid, e.created_at
		FROM submissions s JOIN evaluations e ON e.uuid = s.curr_eval_uuid
		WHERE e.uuid = $1 AND `+fmt.Sprintf(settled, "e")+`
		FOR UPDATE OF s`, evalUUID).Scan(&subm, &author, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get evaluated submission: %w", err)
	}

	var known uuid.UUID
	err = tx.QueryRow(ctx, `
		DELETE FROM notifications WHERE subm_uuid = $1 AND read_at IS NULL
		RETURNING old_eval_uuid`, subm).Scan(&known)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT p.uuid FROM evaluations p
			WHERE p.subm_uuid = $1 AND p.created_at < $2 AND `+fmt.Sprintf(settled, "p")+`
			ORDER BY p.created_at DESC LIMIT 1`, subm, createdAt).Scan(&known)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get known evaluation: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO notifications (user_uuid, kind, subm_uuid, old_eval_uuid, new_eval_uuid)
		SELECT $1, $2, $3, o.uuid, n.uuid
		FROM evaluations o, evaluations n
		WHERE o.uuid = $4 AND n.uuid = $5
			AND (`+fmt.Sprintf(score, "o")+`) IS DISTINCT FROM (`+fmt.Sprintf(score, "n")+`)`,
		author, KindScoreChanged, subm, known, evalUUID)
	if err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// List returns the user's unread notifications and those read in the last 30
// days, newest first.
func (s *Store) List(ctx context.Context, user uuid.UUID) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT n.id, n.kind, n.created_at, n.read_at IS NULL,
			s.short_id, s.task_shortid, COALESCE(t.full_name_dict->>'lv', s.task_shortid),
			`+fmt.Sprintf(score, "o")+`, `+fmt.Sprintf(score, "e")+`
		FROM notifications n
		JOIN submissions s ON s.uuid = n.subm_uuid
		LEFT JOIN tasks t ON t.short_id = s.task_shortid
		JOIN evaluations o ON o.uuid = n.old_eval_uuid
		JOIN evaluations e ON e.uuid = n.new_eval_uuid
		WHERE n.user_uuid = $1 AND (n.read_at IS NULL OR n.read_at > now() - interval '30 days')
		ORDER BY n.id DESC LIMIT 500`, user)
	if err != nil {
		return nil, fmt.Errorf("query notifications: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var n Notification
		err := row.Scan(&n.ID, &n.Kind, &n.CreatedAt, &n.Unread,
			&n.SubmShortID, &n.TaskShortID, &n.TaskName,
			&n.Old.ReceivedTenths, &n.Old.PossibleTenths,
			&n.New.ReceivedTenths, &n.New.PossibleTenths)
		return n, err
	})
}

// MarkRead marks the user's notifications up to and including lastID as read.
// Newer ones, which the user has not seen yet, stay unread.
func (s *Store) MarkRead(ctx context.Context, user uuid.UUID, lastID int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE user_uuid = $1 AND id <= $2 AND read_at IS NULL`, user, lastID)
	if err != nil {
		return fmt.Errorf("mark notifications read: %w", err)
	}
	return nil
}
