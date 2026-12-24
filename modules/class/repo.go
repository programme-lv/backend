package class

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errJoinCodeTaken = errors.New("join code taken")
	errTaskMissing   = errors.New("task does not exist")
)

// pgRepo stores classes. Every teacher query also requires users.is_teacher,
// so withdrawing the teacher flag closes access to the classes immediately.
//
// Results are read straight from submissions and evaluations: one query per
// class page instead of one per pupil.
type pgRepo struct {
	pool *pgxpool.Pool
}

// NewPgRepo returns a class repository backed by pool.
func NewPgRepo(pool *pgxpool.Pool) *pgRepo {
	return &pgRepo{pool: pool}
}

// teacherName is the teacher's full name, or the username if it is not set.
const teacherName = `COALESCE(NULLIF(btrim(t.firstname || ' ' || t.lastname), ''), t.username)`

// bestScores selects the best finished submission per (class, pupil, task).
// Best means the most points, then the earliest submission.
const bestScores = `
	SELECT DISTINCT ON (m.class_id, s.author_uuid, s.task_shortid)
		m.class_id, s.author_uuid, s.task_shortid, s.short_id,
		COALESCE(NULLIF(e.received_score_tenths, 0), e.received_score * 10, 0),
		COALESCE(NULLIF(e.possible_score_tenths, 0), e.possible_score * 10, 0),
		COALESCE((s.created_at AT TIME ZONE 'Europe/Riga')::date > ct.due_on, FALSE)
	FROM class_members m
	JOIN class_tasks ct ON ct.class_id = m.class_id
	JOIN submissions s ON s.author_uuid = m.user_uuid AND s.task_shortid = ct.task_short_id
	JOIN evaluations e ON e.uuid = s.curr_eval_uuid AND e.stage = 'finished'
	WHERE %s
	ORDER BY m.class_id, s.author_uuid, s.task_shortid,
		COALESCE(NULLIF(e.received_score_tenths, 0), e.received_score * 10, 0) DESC,
		s.created_at, s.uuid`

type scoreRow struct {
	classID  int64
	userUUID uuid.UUID
	taskID   string
	score    Score
}

func (r *pgRepo) listScores(ctx context.Context, where string, arg any) ([]scoreRow, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(bestScores, where), arg)
	if err != nil {
		return nil, fmt.Errorf("query class scores: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (scoreRow, error) {
		var s scoreRow
		err := row.Scan(&s.classID, &s.userUUID, &s.taskID, &s.score.SubmShortID,
			&s.score.ReceivedTenths, &s.score.PossibleTenths, &s.score.Late)
		return s, err
	})
}

func (r *pgRepo) IsTeacher(ctx context.Context, userUUID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE uuid = $1 AND is_teacher)`, userUUID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check teacher: %w", err)
	}
	return ok, nil
}

func (r *pgRepo) ListTeachers(ctx context.Context) ([]Teacher, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.uuid, t.username, t.firstname, t.lastname,
			(SELECT count(*) FROM classes c WHERE c.teacher_uuid = t.uuid)
		FROM users t WHERE t.is_teacher ORDER BY t.username`)
	if err != nil {
		return nil, fmt.Errorf("query teachers: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Teacher])
}

// SetTeacher returns pgx.ErrNoRows if the username does not exist.
func (r *pgRepo) SetTeacher(ctx context.Context, username string, isTeacher bool) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET is_teacher = $2 WHERE username = $1`, username, isTeacher)
	if err != nil {
		return fmt.Errorf("set teacher %s: %w", username, err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

const classColumns = `c.id, c.name, c.join_code,
	(SELECT count(*) FROM class_members m WHERE m.class_id = c.id),
	ARRAY(SELECT ct.task_short_id FROM class_tasks ct WHERE ct.class_id = c.id ORDER BY ct.task_short_id)`

func (r *pgRepo) ListClasses(ctx context.Context, teacher uuid.UUID) ([]Class, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+classColumns+`
		FROM classes c JOIN users t ON t.uuid = c.teacher_uuid AND t.is_teacher
		WHERE c.teacher_uuid = $1 ORDER BY c.created_at, c.id`, teacher)
	if err != nil {
		return nil, fmt.Errorf("query classes: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Class])
}

// GetClass returns pgx.ErrNoRows unless the teacher owns the class.
func (r *pgRepo) GetClass(ctx context.Context, teacher uuid.UUID, classID int64) (Class, error) {
	var c Class
	err := r.pool.QueryRow(ctx, `
		SELECT `+classColumns+`
		FROM classes c JOIN users t ON t.uuid = c.teacher_uuid AND t.is_teacher
		WHERE c.id = $1 AND c.teacher_uuid = $2`, classID, teacher).
		Scan(&c.ID, &c.Name, &c.JoinCode, &c.MemberCount, &c.TaskIDs)
	if err != nil {
		return Class{}, fmt.Errorf("get class %d: %w", classID, err)
	}
	return c, nil
}

func (r *pgRepo) CreateClass(ctx context.Context, teacher uuid.UUID, name, joinCode string) (Class, error) {
	c := Class{Name: name, JoinCode: joinCode, TaskIDs: []string{}}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO classes (teacher_uuid, name, join_code) VALUES ($1, $2, $3)
		RETURNING id`, teacher, name, joinCode).Scan(&c.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "classes_join_code_key" {
		return Class{}, errJoinCodeTaken
	}
	if err != nil {
		return Class{}, fmt.Errorf("create class: %w", err)
	}
	return c, nil
}

func (r *pgRepo) RenameClass(ctx context.Context, classID int64, name string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE classes SET name = $2 WHERE id = $1`, classID, name); err != nil {
		return fmt.Errorf("rename class %d: %w", classID, err)
	}
	return nil
}

func (r *pgRepo) DeleteClass(ctx context.Context, classID int64) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM classes WHERE id = $1`, classID); err != nil {
		return fmt.Errorf("delete class %d: %w", classID, err)
	}
	return nil
}

type classTask struct {
	classID int64
	task    Task
}

func (r *pgRepo) listTasks(ctx context.Context, where string, arg any) ([]classTask, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT ct.class_id, ct.task_short_id, ct.due_on,
			COALESCE(tasks.full_name_dict->>tasks.orig_lang, tasks.full_name_dict->>'lv', tasks.short_id)
		FROM class_tasks ct JOIN tasks ON tasks.short_id = ct.task_short_id
		WHERE `+where+`
		ORDER BY ct.class_id, ct.due_on NULLS LAST, ct.assigned_at, ct.task_short_id`, arg)
	if err != nil {
		return nil, fmt.Errorf("query class tasks: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (classTask, error) {
		var t classTask
		err := row.Scan(&t.classID, &t.task.ShortID, &t.task.DueOn, &t.task.FullName)
		return t, err
	})
}

func (r *pgRepo) ListTasks(ctx context.Context, classID int64) ([]Task, error) {
	classTasks, err := r.listTasks(ctx, `ct.class_id = $1`, classID)
	if err != nil {
		return nil, err
	}
	tasks := make([]Task, 0, len(classTasks))
	for _, t := range classTasks {
		tasks = append(tasks, t.task)
	}
	return tasks, nil
}

func (r *pgRepo) ListMembers(ctx context.Context, classID int64) ([]Member, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.uuid, u.username, u.firstname, u.lastname
		FROM class_members m JOIN users u ON u.uuid = m.user_uuid
		WHERE m.class_id = $1
		ORDER BY lower(u.lastname), lower(u.firstname), u.username`, classID)
	if err != nil {
		return nil, fmt.Errorf("query class members: %w", err)
	}
	members, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Member, error) {
		m := Member{Scores: map[string]Score{}}
		err := row.Scan(&m.UserUUID, &m.Username, &m.Firstname, &m.Lastname)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan class members: %w", err)
	}

	scores, err := r.listScores(ctx, `m.class_id = $1`, classID)
	if err != nil {
		return nil, err
	}
	index := make(map[uuid.UUID]int, len(members))
	for i, m := range members {
		index[m.UserUUID] = i
	}
	for _, s := range scores {
		if i, ok := index[s.userUUID]; ok {
			members[i].Scores[s.taskID] = s.score
		}
	}
	return members, nil
}

// AssignTasks adds tasks or moves the due date of tasks already assigned.
// It returns errTaskMissing, and changes nothing, if any task does not exist.
func (r *pgRepo) AssignTasks(ctx context.Context, classID int64, taskIDs []string, dueOn *time.Time) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO class_tasks (class_id, task_short_id, due_on)
		SELECT $1, unnest($2::text[]), $3::date
		ON CONFLICT (class_id, task_short_id) DO UPDATE SET due_on = EXCLUDED.due_on`,
		classID, taskIDs, dueOn)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "class_tasks_task_short_id_fkey" {
		return errTaskMissing
	}
	if err != nil {
		return fmt.Errorf("assign tasks to class %d: %w", classID, err)
	}
	return nil
}

func (r *pgRepo) UnassignTask(ctx context.Context, classID int64, taskID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM class_tasks WHERE class_id = $1 AND task_short_id = $2`, classID, taskID)
	if err != nil {
		return fmt.Errorf("unassign task from class %d: %w", classID, err)
	}
	return nil
}

// GetInvite returns pgx.ErrNoRows for an unknown code. viewer may be uuid.Nil.
func (r *pgRepo) GetInvite(ctx context.Context, joinCode string, viewer uuid.UUID) (Invite, error) {
	var i Invite
	err := r.pool.QueryRow(ctx, `
		SELECT c.id, c.name, `+teacherName+`, c.teacher_uuid,
			EXISTS(SELECT 1 FROM class_members m WHERE m.class_id = c.id AND m.user_uuid = $2)
		FROM classes c JOIN users t ON t.uuid = c.teacher_uuid AND t.is_teacher
		WHERE c.join_code = $1`, joinCode, viewer).
		Scan(&i.ClassID, &i.ClassName, &i.TeacherName, &i.TeacherUUID, &i.Joined)
	if err != nil {
		return Invite{}, fmt.Errorf("get class invite: %w", err)
	}
	return i, nil
}

func (r *pgRepo) AddMember(ctx context.Context, classID int64, userUUID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO class_members (class_id, user_uuid) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, classID, userUUID)
	if err != nil {
		return fmt.Errorf("add member to class %d: %w", classID, err)
	}
	return nil
}

// RemoveMember returns pgx.ErrNoRows if the user is not in the class.
func (r *pgRepo) RemoveMember(ctx context.Context, classID int64, userUUID uuid.UUID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM class_members WHERE class_id = $1 AND user_uuid = $2`, classID, userUUID)
	if err != nil {
		return fmt.Errorf("remove member from class %d: %w", classID, err)
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// ListAssignments returns the classes a pupil has joined, oldest first.
func (r *pgRepo) ListAssignments(ctx context.Context, pupil uuid.UUID) ([]Assignment, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.id, c.name, `+teacherName+`
		FROM class_members m
		JOIN classes c ON c.id = m.class_id
		JOIN users t ON t.uuid = c.teacher_uuid AND t.is_teacher
		WHERE m.user_uuid = $1 ORDER BY m.joined_at, c.id`, pupil)
	if err != nil {
		return nil, fmt.Errorf("query joined classes: %w", err)
	}
	assignments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Assignment, error) {
		a := Assignment{Tasks: []Task{}, Scores: map[string]Score{}}
		err := row.Scan(&a.ClassID, &a.ClassName, &a.TeacherName)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan joined classes: %w", err)
	}
	if len(assignments) == 0 {
		return assignments, nil
	}
	index := make(map[int64]int, len(assignments))
	for i, a := range assignments {
		index[a.ClassID] = i
	}

	tasks, err := r.listTasks(ctx, `ct.class_id IN (SELECT class_id FROM class_members WHERE user_uuid = $1)`, pupil)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		if i, ok := index[t.classID]; ok {
			assignments[i].Tasks = append(assignments[i].Tasks, t.task)
		}
	}
	scores, err := r.listScores(ctx, `m.user_uuid = $1`, pupil)
	if err != nil {
		return nil, err
	}
	for _, s := range scores {
		if i, ok := index[s.classID]; ok {
			assignments[i].Scores[s.taskID] = s.score
		}
	}
	return assignments, nil
}

// TeachesAuthor reports whether viewer is a teacher whose class contains the
// author and has the task assigned.
func (r *pgRepo) TeachesAuthor(ctx context.Context, viewer, author uuid.UUID, taskID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM classes c
			JOIN users t ON t.uuid = c.teacher_uuid AND t.is_teacher
			JOIN class_members m ON m.class_id = c.id AND m.user_uuid = $2
			JOIN class_tasks ct ON ct.class_id = c.id AND ct.task_short_id = $3
			WHERE c.teacher_uuid = $1)`, viewer, author, taskID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("check class code access: %w", err)
	}
	return ok, nil
}
