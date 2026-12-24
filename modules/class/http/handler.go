// Package http serves classes to teachers and their pupils.
package http

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	hf "github.com/programme-lv/backend/common/httpfunc"
	"github.com/programme-lv/backend/common/jsonresp"
	"github.com/programme-lv/backend/modules/class"
	"github.com/programme-lv/backend/modules/user/auth"
)

// maxBodyBytes fits 100 task IDs with room to spare.
const maxBodyBytes = 64 << 10

// Handler serves the class endpoints.
type Handler struct {
	srvc class.Service
}

// NewHandler returns a handler backed by srvc.
func NewHandler(srvc class.Service) *Handler {
	return &Handler{srvc: srvc}
}

// RegisterRoutes adds the class endpoints to r.
func (h *Handler) RegisterRoutes(r *chi.Mux, jwtKey, adminAPIKey []byte, cookieSecure bool, pwdChangedAt auth.PasswordChangedAtLookup) {
	r.Group(func(r chi.Router) {
		r.Use(auth.HttpJwtAuthentication(
			jwtKey,
			auth.WithSecureCookie(cookieSecure),
			auth.WithPasswordChangedAtLookup(pwdChangedAt),
		))
		r.Use(limitBody)

		r.Get("/classes", hf.NoReqJsonResp(h.listClasses))
		r.Post("/classes", hf.JsonReqJsonResp(h.createClass))
		r.Get("/classes/{class-id}", hf.NoReqJsonResp(h.getClass))
		r.Patch("/classes/{class-id}", hf.JsonReqNoResp(h.renameClass))
		r.Delete("/classes/{class-id}", hf.NoReqNoResp(h.deleteClass))
		r.Post("/classes/{class-id}/tasks", hf.JsonReqNoResp(h.assignTasks))
		r.Delete("/classes/{class-id}/tasks/{task-id}", hf.NoReqNoResp(h.unassignTask))
		r.Delete("/classes/{class-id}/members/me", hf.NoReqNoResp(h.leave))
		r.Delete("/classes/{class-id}/members/{user-uuid}", hf.NoReqNoResp(h.removeMember))

		r.Get("/class-invites/{code}", hf.NoReqJsonResp(h.getInvite))
		r.Post("/class-invites/{code}/join", hf.NoReqJsonResp(h.join))
		r.Get("/assignments", hf.NoReqJsonResp(h.listAssignments))

		r.Group(func(r chi.Router) {
			r.Use(auth.HttpAllowOnlyAdmins(adminAPIKey))
			r.Get("/teachers", hf.NoReqJsonResp(h.listTeachers))
			r.Post("/teachers", hf.JsonReqNoResp(h.setTeacher))
		})
	})
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

type taskView struct {
	ID       string  `json:"id"`
	FullName string  `json:"full_name"`
	DueOn    *string `json:"due_on"` // YYYY-MM-DD
}

type scoreView struct {
	SubmID         string `json:"subm_id"`
	ReceivedTenths int    `json:"received_tenths"`
	PossibleTenths int    `json:"possible_tenths"`
	Solved         bool   `json:"solved"`
	Late           bool   `json:"late"`
}

type classView struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	JoinCode    string   `json:"join_code"`
	MemberCount int      `json:"member_count"`
	TaskCount   int      `json:"task_count"`
	TaskIDs     []string `json:"task_ids"`
}

type memberView struct {
	UUID      uuid.UUID            `json:"uuid"`
	Username  string               `json:"username"`
	Firstname string               `json:"firstname"`
	Lastname  string               `json:"lastname"`
	Scores    map[string]scoreView `json:"scores"`
}

type classDetailsView struct {
	classView
	Tasks   []taskView   `json:"tasks"`
	Members []memberView `json:"members"`
}

type assignmentView struct {
	ClassID     int64                `json:"class_id"`
	ClassName   string               `json:"class_name"`
	TeacherName string               `json:"teacher_name"`
	Tasks       []taskView           `json:"tasks"`
	Scores      map[string]scoreView `json:"scores"`
}

type inviteView struct {
	ClassID     int64  `json:"class_id"`
	ClassName   string `json:"class_name"`
	TeacherName string `json:"teacher_name"`
	Joined      bool   `json:"joined"`
	Own         bool   `json:"own"`
}

type teacherView struct {
	Username   string `json:"username"`
	Firstname  string `json:"firstname"`
	Lastname   string `json:"lastname"`
	ClassCount int    `json:"class_count"`
}

func toClassView(c class.Class) classView {
	return classView{
		ID:          c.ID,
		Name:        c.Name,
		JoinCode:    c.JoinCode,
		MemberCount: c.MemberCount,
		TaskCount:   len(c.TaskIDs),
		TaskIDs:     c.TaskIDs,
	}
}

func toTaskViews(tasks []class.Task) []taskView {
	views := make([]taskView, 0, len(tasks))
	for _, t := range tasks {
		view := taskView{ID: t.ShortID, FullName: t.FullName}
		if t.DueOn != nil {
			due := t.DueOn.Format(time.DateOnly)
			view.DueOn = &due
		}
		views = append(views, view)
	}
	return views
}

func toScoreViews(scores map[string]class.Score) map[string]scoreView {
	views := make(map[string]scoreView, len(scores))
	for taskID, s := range scores {
		views[taskID] = scoreView{
			SubmID:         s.SubmShortID,
			ReceivedTenths: s.ReceivedTenths,
			PossibleTenths: s.PossibleTenths,
			Solved:         s.Solved(),
			Late:           s.Late,
		}
	}
	return views
}

func toInviteView(i class.Invite, viewer uuid.UUID) inviteView {
	return inviteView{
		ClassID:     i.ClassID,
		ClassName:   i.ClassName,
		TeacherName: i.TeacherName,
		Joined:      i.Joined,
		Own:         viewer != uuid.Nil && viewer == i.TeacherUUID,
	}
}

func signedIn(ctx context.Context) (uuid.UUID, jsonresp.HttpStatusCoder) {
	userUUID, err := auth.GetUserUuidFromCtx(ctx)
	if err != nil {
		return uuid.Nil, jsonresp.ErrHttpUnauthorized
	}
	return userUUID, nil
}

// signedInAndClass reads the session and the class ID. An ID that is not a
// number cannot exist, so it is reported as a missing class.
func signedInAndClass(ctx context.Context) (uuid.UUID, int64, jsonresp.HttpStatusCoder) {
	userUUID, authErr := signedIn(ctx)
	if authErr != nil {
		return uuid.Nil, 0, authErr
	}
	classID, err := strconv.ParseInt(chi.URLParamFromCtx(ctx, "class-id"), 10, 64)
	if err != nil {
		return uuid.Nil, 0, class.ErrClassNotFound
	}
	return userUUID, classID, nil
}

func (h *Handler) listClasses(ctx context.Context) ([]classView, jsonresp.HttpStatusCoder) {
	teacher, authErr := signedIn(ctx)
	if authErr != nil {
		return nil, authErr
	}
	classes, err := h.srvc.ListClasses(ctx, teacher)
	if err != nil {
		return nil, err
	}
	views := make([]classView, 0, len(classes))
	for _, c := range classes {
		views = append(views, toClassView(c))
	}
	return views, nil
}

type classNameRequest struct {
	Name string `json:"name"`
}

func (h *Handler) createClass(ctx context.Context, req classNameRequest) (classView, jsonresp.HttpStatusCoder) {
	teacher, authErr := signedIn(ctx)
	if authErr != nil {
		return classView{}, authErr
	}
	c, err := h.srvc.CreateClass(ctx, teacher, req.Name)
	if err != nil {
		return classView{}, err
	}
	return toClassView(c), nil
}

func (h *Handler) getClass(ctx context.Context) (classDetailsView, jsonresp.HttpStatusCoder) {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return classDetailsView{}, reqErr
	}
	details, err := h.srvc.GetClass(ctx, teacher, classID)
	if err != nil {
		return classDetailsView{}, err
	}
	members := make([]memberView, 0, len(details.Members))
	for _, m := range details.Members {
		members = append(members, memberView{
			UUID:      m.UserUUID,
			Username:  m.Username,
			Firstname: m.Firstname,
			Lastname:  m.Lastname,
			Scores:    toScoreViews(m.Scores),
		})
	}
	return classDetailsView{
		classView: toClassView(details.Class),
		Tasks:     toTaskViews(details.Tasks),
		Members:   members,
	}, nil
}

func (h *Handler) renameClass(ctx context.Context, req classNameRequest) jsonresp.HttpStatusCoder {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	if err := h.srvc.RenameClass(ctx, teacher, classID, req.Name); err != nil {
		return err
	}
	return nil
}

func (h *Handler) deleteClass(ctx context.Context) jsonresp.HttpStatusCoder {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	if err := h.srvc.DeleteClass(ctx, teacher, classID); err != nil {
		return err
	}
	return nil
}

type assignTasksRequest struct {
	TaskIDs []string `json:"task_ids"`
	DueOn   string   `json:"due_on"` // YYYY-MM-DD, empty for no due date
}

func (h *Handler) assignTasks(ctx context.Context, req assignTasksRequest) jsonresp.HttpStatusCoder {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	if err := h.srvc.AssignTasks(ctx, teacher, classID, req.TaskIDs, req.DueOn); err != nil {
		return err
	}
	return nil
}

func (h *Handler) unassignTask(ctx context.Context) jsonresp.HttpStatusCoder {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	if err := h.srvc.UnassignTask(ctx, teacher, classID, chi.URLParamFromCtx(ctx, "task-id")); err != nil {
		return err
	}
	return nil
}

func (h *Handler) removeMember(ctx context.Context) jsonresp.HttpStatusCoder {
	teacher, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	pupil, parseErr := uuid.Parse(chi.URLParamFromCtx(ctx, "user-uuid"))
	if parseErr != nil {
		return class.ErrMemberNotFound
	}
	if err := h.srvc.RemoveMember(ctx, teacher, classID, pupil); err != nil {
		return err
	}
	return nil
}

func (h *Handler) leave(ctx context.Context) jsonresp.HttpStatusCoder {
	pupil, classID, reqErr := signedInAndClass(ctx)
	if reqErr != nil {
		return reqErr
	}
	if err := h.srvc.Leave(ctx, pupil, classID); err != nil {
		return err
	}
	return nil
}

func (h *Handler) getInvite(ctx context.Context) (inviteView, jsonresp.HttpStatusCoder) {
	viewer, authErr := auth.GetUserUuidFromCtx(ctx)
	if authErr != nil {
		viewer = uuid.Nil // guests see the invite before signing in
	}
	invite, err := h.srvc.GetInvite(ctx, viewer, chi.URLParamFromCtx(ctx, "code"))
	if err != nil {
		return inviteView{}, err
	}
	return toInviteView(invite, viewer), nil
}

func (h *Handler) join(ctx context.Context) (inviteView, jsonresp.HttpStatusCoder) {
	pupil, authErr := signedIn(ctx)
	if authErr != nil {
		return inviteView{}, authErr
	}
	invite, err := h.srvc.Join(ctx, pupil, chi.URLParamFromCtx(ctx, "code"))
	if err != nil {
		return inviteView{}, err
	}
	return toInviteView(invite, pupil), nil
}

func (h *Handler) listAssignments(ctx context.Context) ([]assignmentView, jsonresp.HttpStatusCoder) {
	pupil, authErr := signedIn(ctx)
	if authErr != nil {
		return nil, authErr
	}
	assignments, err := h.srvc.ListAssignments(ctx, pupil)
	if err != nil {
		return nil, err
	}
	views := make([]assignmentView, 0, len(assignments))
	for _, a := range assignments {
		views = append(views, assignmentView{
			ClassID:     a.ClassID,
			ClassName:   a.ClassName,
			TeacherName: a.TeacherName,
			Tasks:       toTaskViews(a.Tasks),
			Scores:      toScoreViews(a.Scores),
		})
	}
	return views, nil
}

func (h *Handler) listTeachers(ctx context.Context) ([]teacherView, jsonresp.HttpStatusCoder) {
	teachers, err := h.srvc.ListTeachers(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]teacherView, 0, len(teachers))
	for _, t := range teachers {
		views = append(views, teacherView{
			Username:   t.Username,
			Firstname:  t.Firstname,
			Lastname:   t.Lastname,
			ClassCount: t.ClassCount,
		})
	}
	return views, nil
}

type setTeacherRequest struct {
	Username  string `json:"username"`
	IsTeacher bool   `json:"is_teacher"`
}

func (h *Handler) setTeacher(ctx context.Context, req setTeacherRequest) jsonresp.HttpStatusCoder {
	if err := h.srvc.SetTeacher(ctx, req.Username, req.IsTeacher); err != nil {
		return err
	}
	return nil
}
