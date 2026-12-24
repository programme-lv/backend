package class

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/programme-lv/backend/common/ctxlog"
	"github.com/programme-lv/backend/common/srvcerror"
)

const (
	maxClassNameLength = 60
	maxClassTasks      = 100
)

// Service is the contract of the class module. Methods taking a teacher
// return ErrClassNotFound for a class the teacher does not own.
type Service interface {
	ListTeachers(ctx context.Context) ([]Teacher, srvcerror.E)
	SetTeacher(ctx context.Context, username string, isTeacher bool) srvcerror.E

	ListClasses(ctx context.Context, teacher uuid.UUID) ([]Class, srvcerror.E)
	CreateClass(ctx context.Context, teacher uuid.UUID, name string) (Class, srvcerror.E)
	GetClass(ctx context.Context, teacher uuid.UUID, classID int64) (Details, srvcerror.E)
	RenameClass(ctx context.Context, teacher uuid.UUID, classID int64, name string) srvcerror.E
	DeleteClass(ctx context.Context, teacher uuid.UUID, classID int64) srvcerror.E
	AssignTasks(ctx context.Context, teacher uuid.UUID, classID int64, taskIDs []string, dueOn string) srvcerror.E
	UnassignTask(ctx context.Context, teacher uuid.UUID, classID int64, taskID string) srvcerror.E
	RemoveMember(ctx context.Context, teacher uuid.UUID, classID int64, pupil uuid.UUID) srvcerror.E

	GetInvite(ctx context.Context, viewer uuid.UUID, joinCode string) (Invite, srvcerror.E)
	Join(ctx context.Context, pupil uuid.UUID, joinCode string) (Invite, srvcerror.E)
	Leave(ctx context.Context, pupil uuid.UUID, classID int64) srvcerror.E
	ListAssignments(ctx context.Context, pupil uuid.UUID) ([]Assignment, srvcerror.E)
}

type classSrvc struct {
	repo *pgRepo
}

var _ Service = &classSrvc{}

// NewService returns the class service.
func NewService(repo *pgRepo) *classSrvc {
	return &classSrvc{repo: repo}
}

// internal logs an unexpected failure and returns the sanitized error.
func internal(ctx context.Context, op string, err error) srvcerror.E {
	ctxlog.FromContext(ctx).Error(op, "module", "class", "layer", "srvc", "error", err)
	return srvcerror.InternalServerError()
}

func (s *classSrvc) ListTeachers(ctx context.Context) ([]Teacher, srvcerror.E) {
	teachers, err := s.repo.ListTeachers(ctx)
	if err != nil {
		return nil, internal(ctx, "list teachers", err)
	}
	return teachers, nil
}

func (s *classSrvc) SetTeacher(ctx context.Context, username string, isTeacher bool) srvcerror.E {
	err := s.repo.SetTeacher(ctx, strings.TrimSpace(username), isTeacher)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return internal(ctx, "set teacher", err)
	}
	return nil
}

func (s *classSrvc) requireTeacher(ctx context.Context, userUUID uuid.UUID) srvcerror.E {
	ok, err := s.repo.IsTeacher(ctx, userUUID)
	if err != nil {
		return internal(ctx, "check teacher", err)
	}
	if !ok {
		return ErrTeacherOnly
	}
	return nil
}

func (s *classSrvc) ownedClass(ctx context.Context, teacher uuid.UUID, classID int64) (Class, srvcerror.E) {
	c, err := s.repo.GetClass(ctx, teacher, classID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Class{}, ErrClassNotFound
	}
	if err != nil {
		return Class{}, internal(ctx, "get class", err)
	}
	return c, nil
}

func (s *classSrvc) ListClasses(ctx context.Context, teacher uuid.UUID) ([]Class, srvcerror.E) {
	if err := s.requireTeacher(ctx, teacher); err != nil {
		return nil, err
	}
	classes, err := s.repo.ListClasses(ctx, teacher)
	if err != nil {
		return nil, internal(ctx, "list classes", err)
	}
	return classes, nil
}

func cleanClassName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	length := utf8.RuneCountInString(name)
	valid := utf8.ValidString(name) && !strings.ContainsRune(name, 0) &&
		length > 0 && length <= maxClassNameLength
	return name, valid
}

func (s *classSrvc) CreateClass(ctx context.Context, teacher uuid.UUID, name string) (Class, srvcerror.E) {
	if err := s.requireTeacher(ctx, teacher); err != nil {
		return Class{}, err
	}
	name, ok := cleanClassName(name)
	if !ok {
		return Class{}, ErrClassNameInvalid
	}
	for range 5 {
		code, err := randomJoinCode()
		if err != nil {
			return Class{}, internal(ctx, "create class", err)
		}
		c, err := s.repo.CreateClass(ctx, teacher, name, code)
		if errors.Is(err, errJoinCodeTaken) {
			continue
		}
		if err != nil {
			return Class{}, internal(ctx, "create class", err)
		}
		return c, nil
	}
	return Class{}, internal(ctx, "create class", errJoinCodeTaken)
}

func (s *classSrvc) GetClass(ctx context.Context, teacher uuid.UUID, classID int64) (Details, srvcerror.E) {
	c, ownErr := s.ownedClass(ctx, teacher, classID)
	if ownErr != nil {
		return Details{}, ownErr
	}
	tasks, err := s.repo.ListTasks(ctx, classID)
	if err != nil {
		return Details{}, internal(ctx, "list class tasks", err)
	}
	members, err := s.repo.ListMembers(ctx, classID)
	if err != nil {
		return Details{}, internal(ctx, "list class members", err)
	}
	return Details{Class: c, Tasks: tasks, Members: members}, nil
}

func (s *classSrvc) RenameClass(ctx context.Context, teacher uuid.UUID, classID int64, name string) srvcerror.E {
	name, ok := cleanClassName(name)
	if !ok {
		return ErrClassNameInvalid
	}
	if _, err := s.ownedClass(ctx, teacher, classID); err != nil {
		return err
	}
	if err := s.repo.RenameClass(ctx, classID, name); err != nil {
		return internal(ctx, "rename class", err)
	}
	return nil
}

func (s *classSrvc) DeleteClass(ctx context.Context, teacher uuid.UUID, classID int64) srvcerror.E {
	if _, err := s.ownedClass(ctx, teacher, classID); err != nil {
		return err
	}
	if err := s.repo.DeleteClass(ctx, classID); err != nil {
		return internal(ctx, "delete class", err)
	}
	return nil
}

// AssignTasks adds tasks with an optional due date (YYYY-MM-DD, empty for
// none). Tasks already in the class get the new due date.
func (s *classSrvc) AssignTasks(ctx context.Context, teacher uuid.UUID, classID int64, taskIDs []string, dueOn string) srvcerror.E {
	if len(taskIDs) == 0 {
		return ErrNoTasks
	}
	var due *time.Time
	if dueOn != "" {
		parsed, err := time.Parse(time.DateOnly, dueOn)
		if err != nil {
			return ErrDueDateInvalid
		}
		due = &parsed
	}
	if _, err := s.ownedClass(ctx, teacher, classID); err != nil {
		return err
	}

	assigned, err := s.repo.ListTasks(ctx, classID)
	if err != nil {
		return internal(ctx, "list class tasks", err)
	}
	all := make(map[string]struct{}, len(assigned)+len(taskIDs))
	for _, t := range assigned {
		all[t.ShortID] = struct{}{}
	}
	requested := make(map[string]struct{}, len(taskIDs))
	unique := make([]string, 0, len(taskIDs))
	for _, id := range taskIDs {
		if _, ok := requested[id]; ok {
			continue
		}
		requested[id] = struct{}{}
		all[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(all) > maxClassTasks {
		return ErrTooManyTasks
	}
	err = s.repo.AssignTasks(ctx, classID, unique, due)
	if errors.Is(err, errTaskMissing) {
		return ErrTaskNotFound
	}
	if err != nil {
		return internal(ctx, "assign tasks", err)
	}
	return nil
}

func (s *classSrvc) UnassignTask(ctx context.Context, teacher uuid.UUID, classID int64, taskID string) srvcerror.E {
	if _, err := s.ownedClass(ctx, teacher, classID); err != nil {
		return err
	}
	if err := s.repo.UnassignTask(ctx, classID, taskID); err != nil {
		return internal(ctx, "unassign task", err)
	}
	return nil
}

func (s *classSrvc) RemoveMember(ctx context.Context, teacher uuid.UUID, classID int64, pupil uuid.UUID) srvcerror.E {
	if _, err := s.ownedClass(ctx, teacher, classID); err != nil {
		return err
	}
	return s.removeMember(ctx, classID, pupil)
}

func (s *classSrvc) removeMember(ctx context.Context, classID int64, pupil uuid.UUID) srvcerror.E {
	err := s.repo.RemoveMember(ctx, classID, pupil)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMemberNotFound
	}
	if err != nil {
		return internal(ctx, "remove class member", err)
	}
	return nil
}

// GetInvite describes the class behind a join code. viewer is uuid.Nil for
// guests.
func (s *classSrvc) GetInvite(ctx context.Context, viewer uuid.UUID, joinCode string) (Invite, srvcerror.E) {
	invite, err := s.repo.GetInvite(ctx, normalizeJoinCode(joinCode), viewer)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invite{}, ErrClassNotFound
	}
	if err != nil {
		return Invite{}, internal(ctx, "get class invite", err)
	}
	return invite, nil
}

// Join adds the pupil to the class. Joining twice is not an error.
func (s *classSrvc) Join(ctx context.Context, pupil uuid.UUID, joinCode string) (Invite, srvcerror.E) {
	invite, inviteErr := s.GetInvite(ctx, pupil, joinCode)
	if inviteErr != nil {
		return Invite{}, inviteErr
	}
	if invite.TeacherUUID == pupil {
		return Invite{}, ErrOwnClass
	}
	if err := s.repo.AddMember(ctx, invite.ClassID, pupil); err != nil {
		return Invite{}, internal(ctx, "join class", err)
	}
	invite.Joined = true
	return invite, nil
}

func (s *classSrvc) Leave(ctx context.Context, pupil uuid.UUID, classID int64) srvcerror.E {
	return s.removeMember(ctx, classID, pupil)
}

func (s *classSrvc) ListAssignments(ctx context.Context, pupil uuid.UUID) ([]Assignment, srvcerror.E) {
	assignments, err := s.repo.ListAssignments(ctx, pupil)
	if err != nil {
		return nil, internal(ctx, "list assignments", err)
	}
	return assignments, nil
}
