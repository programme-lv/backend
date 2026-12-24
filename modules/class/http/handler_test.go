//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/programme-lv/backend/common/testutil"
	"github.com/programme-lv/backend/modules/class"
	classhttp "github.com/programme-lv/backend/modules/class/http"
	"github.com/programme-lv/backend/modules/user/auth"
	"github.com/stretchr/testify/require"
)

var (
	jwtKey   = []byte("test")
	adminKey = []byte("admin-key")
)

type env struct {
	t    *testing.T
	db   *pgxpool.Pool
	repo interface {
		TeachesAuthor(ctx context.Context, viewer, author uuid.UUID, taskID string) (bool, error)
	}
	router *chi.Mux
	names  map[uuid.UUID]string
	subms  int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := testutil.MustGetMigratedTestPostgresDb(t)
	repo := class.NewPgRepo(db)
	router := chi.NewRouter()
	classhttp.NewHandler(class.NewService(repo)).RegisterRoutes(router, jwtKey, adminKey, false, nil)
	return &env{t: t, db: db, repo: repo, router: router, names: map[uuid.UUID]string{}}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.db.Exec(context.Background(), sql, args...)
	require.NoError(e.t, err)
}

func (e *env) user(username, firstname, lastname string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO users (uuid, firstname, lastname, username, email, bcrypt_pwd)
		VALUES ($1, $2, $3, $4, $5, 'x')`, id, firstname, lastname, username, username+"@example.com")
	e.names[id] = username
	return id
}

func (e *env) teacher(username string) uuid.UUID {
	e.t.Helper()
	id := e.user(username, "Anna", "Skolotāja")
	e.exec(`UPDATE users SET is_teacher = TRUE WHERE uuid = $1`, id)
	return id
}

func (e *env) task(id, name string) {
	e.t.Helper()
	e.exec(`INSERT INTO tasks (short_id, full_name_dict, orig_lang, readme, mem_lim_megabytes, cpu_time_lim_secs)
		VALUES ($1, jsonb_build_object('lv', $2::text), 'lv', '', 256, 1)`, id, name)
}

func (e *env) subm(author uuid.UUID, task, stage string, received, possible int, at string) string {
	e.t.Helper()
	e.subms++
	shortID := fmt.Sprintf("s%05d", e.subms)
	submUUID, evalUUID := uuid.New(), uuid.New()
	e.exec(`INSERT INTO evaluations (uuid, stage, score_unit, cpu_lim_ms, mem_lim_kib, subm_uuid, received_score_tenths, possible_score_tenths)
		VALUES ($1, $2, 'test', 1000, 1000, $3, $4, $5)`, evalUUID, stage, submUUID, received, possible)
	e.exec(`INSERT INTO submissions (uuid, content, author_uuid, task_shortid, lang_shortid, curr_eval_uuid, created_at, short_id)
		VALUES ($1, 'code', $2, $3, 'cpp17', $4, $5, $6)`, submUUID, author, task, evalUUID, at, shortID)
	return shortID
}

// call sends a request as user (uuid.Nil for a guest) and decodes the data.
func (e *env) call(user uuid.UUID, method, path string, body, data any) (int, string) {
	e.t.Helper()
	var payload bytes.Buffer
	if body != nil {
		require.NoError(e.t, json.NewEncoder(&payload).Encode(body))
	}
	req := httptest.NewRequest(method, path, &payload)
	if user != uuid.Nil {
		token, err := auth.GenerateJWT(e.names[user], "", user, jwtKey, time.Hour)
		require.NoError(e.t, err)
		req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var response struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	require.NoError(e.t, json.Unmarshal(w.Body.Bytes(), &response), w.Body.String())
	if data != nil {
		require.Equal(e.t, http.StatusOK, w.Code, w.Body.String())
		require.NoError(e.t, json.Unmarshal(response.Data, data))
	}
	return w.Code, response.Code
}

func (e *env) requireError(user uuid.UUID, method, path string, body any, status int, code string) {
	e.t.Helper()
	gotStatus, gotCode := e.call(user, method, path, body, nil)
	require.Equal(e.t, status, gotStatus, "%s %s", method, path)
	require.Equal(e.t, code, gotCode, "%s %s", method, path)
}

func (e *env) ok(user uuid.UUID, method, path string, body any) {
	e.t.Helper()
	e.call(user, method, path, body, &json.RawMessage{})
}

type score struct {
	SubmID         string `json:"subm_id"`
	ReceivedTenths int    `json:"received_tenths"`
	PossibleTenths int    `json:"possible_tenths"`
	Solved         bool   `json:"solved"`
	Late           bool   `json:"late"`
}

type task struct {
	ID       string  `json:"id"`
	FullName string  `json:"full_name"`
	DueOn    *string `json:"due_on"`
}

type classData struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	JoinCode  string   `json:"join_code"`
	TaskCount int      `json:"task_count"`
	TaskIDs   []string `json:"task_ids"`
	Tasks     []task   `json:"tasks"`
	Members   []struct {
		UUID      uuid.UUID        `json:"uuid"`
		Username  string           `json:"username"`
		Firstname string           `json:"firstname"`
		Lastname  string           `json:"lastname"`
		Scores    map[string]score `json:"scores"`
	} `json:"members"`
}

type assignment struct {
	ClassID     int64            `json:"class_id"`
	ClassName   string           `json:"class_name"`
	TeacherName string           `json:"teacher_name"`
	Tasks       []task           `json:"tasks"`
	Scores      map[string]score `json:"scores"`
}

type invite struct {
	ClassID     int64  `json:"class_id"`
	ClassName   string `json:"class_name"`
	TeacherName string `json:"teacher_name"`
	Joined      bool   `json:"joined"`
	Own         bool   `json:"own"`
}

func (e *env) createClass(teacher uuid.UUID, name string) (classData, string) {
	e.t.Helper()
	var c classData
	e.call(teacher, http.MethodPost, "/classes", map[string]string{"name": name}, &c)
	require.Len(e.t, c.JoinCode, 6)
	return c, fmt.Sprintf("/classes/%d", c.ID)
}

func assign(due string, ids ...string) map[string]any {
	return map[string]any{"task_ids": ids, "due_on": due}
}

func TestTeacherAccounts(t *testing.T) {
	e := newEnv(t)
	admin := e.user("admin", "", "")
	anna := e.user("anna", "Anna", "Kalna")

	e.requireError(uuid.Nil, http.MethodGet, "/classes", nil, http.StatusUnauthorized, "http_unauthorized")
	e.requireError(anna, http.MethodGet, "/classes", nil, http.StatusForbidden, "teacher_only")
	e.requireError(anna, http.MethodPost, "/classes", map[string]string{"name": "10.a"}, http.StatusForbidden, "teacher_only")

	grant := map[string]any{"username": "anna", "is_teacher": true}
	e.requireError(uuid.Nil, http.MethodPost, "/teachers", grant, http.StatusUnauthorized, "http_unauthorized")
	e.requireError(anna, http.MethodPost, "/teachers", grant, http.StatusForbidden, "http_forbidden")
	e.requireError(anna, http.MethodGet, "/teachers", nil, http.StatusForbidden, "http_forbidden")
	e.requireError(admin, http.MethodPost, "/teachers", map[string]any{"username": "nobody", "is_teacher": true}, http.StatusNotFound, "user_not_found")
	e.ok(admin, http.MethodPost, "/teachers", grant)
	_, path := e.createClass(anna, "  10.a  ")

	var teachers []struct {
		Username   string `json:"username"`
		ClassCount int    `json:"class_count"`
	}
	e.call(admin, http.MethodGet, "/teachers", nil, &teachers)
	require.Len(t, teachers, 1)
	require.Equal(t, "anna", teachers[0].Username)
	require.Equal(t, 1, teachers[0].ClassCount)

	// Withdrawing the flag closes the classes and restoring it brings them back.
	grant["is_teacher"] = false
	e.ok(admin, http.MethodPost, "/teachers", grant)
	e.requireError(anna, http.MethodGet, path, nil, http.StatusNotFound, "class_not_found")
	grant["is_teacher"] = true
	e.ok(admin, http.MethodPost, "/teachers", grant)
	var c classData
	e.call(anna, http.MethodGet, path, nil, &c)
	require.Equal(t, "10.a", c.Name)
}

func TestClassValidation(t *testing.T) {
	e := newEnv(t)
	anna := e.teacher("anna")
	e.task("summa", "Summa")
	_, path := e.createClass(anna, "10.a")

	for _, name := range []string{"", "   ", strings.Repeat("ā", 61)} {
		body := map[string]string{"name": name}
		e.requireError(anna, http.MethodPost, "/classes", body, http.StatusBadRequest, "class_name_invalid")
		e.requireError(anna, http.MethodPatch, path, body, http.StatusBadRequest, "class_name_invalid")
	}
	e.ok(anna, http.MethodPatch, path, map[string]string{"name": strings.Repeat("ā", 60)})

	e.requireError(anna, http.MethodPost, path+"/tasks", assign(""), http.StatusBadRequest, "class_no_tasks")
	e.requireError(anna, http.MethodPost, path+"/tasks", assign("2026-02-30", "summa"), http.StatusBadRequest, "due_date_invalid")
	e.requireError(anna, http.MethodPost, path+"/tasks", assign("", "summa", "nav-tada"), http.StatusNotFound, "task_not_found")
	var many []string
	for i := range 101 {
		many = append(many, fmt.Sprintf("task%d", i))
	}
	e.requireError(anna, http.MethodPost, path+"/tasks", assign("", many...), http.StatusBadRequest, "class_too_many_tasks")
	e.requireError(anna, http.MethodGet, "/classes/abc", nil, http.StatusNotFound, "class_not_found")

	var c classData
	e.call(anna, http.MethodGet, path, nil, &c)
	require.Empty(t, c.Tasks, "a rejected request must not assign anything")
}

func TestClassListNamesAssignedTasks(t *testing.T) {
	e := newEnv(t)
	anna := e.teacher("anna")
	e.task("summa", "Summa")
	e.task("cikls", "Cikls")
	c, path := e.createClass(anna, "10.a")
	require.Equal(t, []string{}, c.TaskIDs)
	e.createClass(anna, "10.b")
	e.ok(anna, http.MethodPost, path+"/tasks", assign("2026-12-31", "summa", "cikls"))

	var classes []classData
	e.call(anna, http.MethodGet, "/classes", nil, &classes)
	require.Len(t, classes, 2)
	require.Equal(t, []string{"cikls", "summa"}, classes[0].TaskIDs)
	require.Equal(t, 2, classes[0].TaskCount)
	require.Equal(t, []string{}, classes[1].TaskIDs)
}

func TestClassIsVisibleOnlyToItsTeacher(t *testing.T) {
	e := newEnv(t)
	anna, other := e.teacher("anna"), e.teacher("other")
	pupil := e.user("pupil", "Jānis", "Bērziņš")
	e.task("summa", "Summa")
	c, path := e.createClass(anna, "10.a")
	e.ok(pupil, http.MethodPost, "/class-invites/"+c.JoinCode+"/join", nil)

	for _, user := range []uuid.UUID{other, pupil} {
		for _, request := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, path, nil},
			{http.MethodPatch, path, map[string]string{"name": "x"}},
			{http.MethodDelete, path, nil},
			{http.MethodPost, path + "/tasks", assign("", "summa")},
			{http.MethodDelete, path + "/tasks/summa", nil},
			{http.MethodDelete, path + "/members/" + pupil.String(), nil},
		} {
			e.requireError(user, request.method, request.path, request.body, http.StatusNotFound, "class_not_found")
		}
	}
	var classes []classData
	e.call(other, http.MethodGet, "/classes", nil, &classes)
	require.Empty(t, classes)
}

func TestJoinAndLeave(t *testing.T) {
	e := newEnv(t)
	anna := e.teacher("anna")
	pupil := e.user("pupil", "Jānis", "Bērziņš")
	c, path := e.createClass(anna, "10.a")
	invitePath := "/class-invites/" + strings.ToUpper(c.JoinCode)

	var i invite
	e.call(uuid.Nil, http.MethodGet, invitePath, nil, &i)
	require.Equal(t, invite{ClassID: c.ID, ClassName: "10.a", TeacherName: "Anna Skolotāja"}, i)
	e.requireError(uuid.Nil, http.MethodPost, invitePath+"/join", nil, http.StatusUnauthorized, "http_unauthorized")
	e.requireError(uuid.Nil, http.MethodGet, "/class-invites/aaaaaa", nil, http.StatusNotFound, "class_not_found")

	e.call(anna, http.MethodGet, invitePath, nil, &i)
	require.True(t, i.Own)
	e.requireError(anna, http.MethodPost, invitePath+"/join", nil, http.StatusConflict, "own_class")

	for range 2 { // joining twice is harmless
		e.call(pupil, http.MethodPost, invitePath+"/join", nil, &i)
		require.True(t, i.Joined)
	}
	e.call(anna, http.MethodGet, path, nil, &c)
	require.Len(t, c.Members, 1)
	require.Equal(t, "Bērziņš", c.Members[0].Lastname)

	e.ok(pupil, http.MethodDelete, path+"/members/me", nil)
	e.requireError(pupil, http.MethodDelete, path+"/members/me", nil, http.StatusNotFound, "class_member_not_found")
	e.ok(pupil, http.MethodPost, invitePath+"/join", nil)
	e.ok(anna, http.MethodDelete, path+"/members/"+pupil.String(), nil)
	var assignments []assignment
	e.call(pupil, http.MethodGet, "/assignments", nil, &assignments)
	require.Empty(t, assignments)
}

func TestScoresAndCodeAccess(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	anna, other := e.teacher("anna"), e.teacher("other")
	pupil := e.user("pupil", "Jānis", "Bērziņš")
	idle := e.user("idle", "Zane", "Ābola")
	for id, name := range map[string]string{"zeta": "Pirmais", "alfa": "Otrais", "beta": "Trešais", "extra": "Neuzdots"} {
		e.task(id, name)
	}
	c, path := e.createClass(anna, "10.a")
	for _, user := range []uuid.UUID{pupil, idle} {
		e.ok(user, http.MethodPost, "/class-invites/"+c.JoinCode+"/join", nil)
	}
	e.ok(anna, http.MethodPost, path+"/tasks", assign("2026-12-29", "zeta", "zeta"))
	e.ok(anna, http.MethodPost, path+"/tasks", assign("2026-12-20", "alfa"))
	e.ok(anna, http.MethodPost, path+"/tasks", assign("", "beta"))

	// Solved before the class existed: it counts, and the earliest best wins.
	e.subm(pupil, "zeta", "finished", 400, 1000, "2026-09-01T10:00:00Z")
	best := e.subm(pupil, "zeta", "finished", 1000, 1000, "2026-09-02T10:00:00Z")
	e.subm(pupil, "zeta", "finished", 1000, 1000, "2026-12-31T10:00:00Z")
	// 22:30 UTC on the due date is already the next day in Latvia.
	late := e.subm(pupil, "alfa", "finished", 300, 1000, "2026-12-20T22:30:00Z")
	e.subm(pupil, "alfa", "testing", 1000, 1000, "2026-12-19T10:00:00Z")
	e.subm(pupil, "extra", "finished", 1000, 1000, "2026-09-02T10:00:00Z")

	want := map[string]score{
		"zeta": {SubmID: best, ReceivedTenths: 1000, PossibleTenths: 1000, Solved: true},
		"alfa": {SubmID: late, ReceivedTenths: 300, PossibleTenths: 1000, Late: true},
	}
	first, second := "2026-12-20", "2026-12-29"
	wantTasks := []task{{"alfa", "Otrais", &first}, {"zeta", "Pirmais", &second}, {"beta", "Trešais", nil}}

	e.call(anna, http.MethodGet, path, nil, &c)
	require.Equal(t, wantTasks, c.Tasks)
	require.Len(t, c.Members, 2)
	for _, m := range c.Members {
		if m.UUID == pupil {
			require.Equal(t, want, m.Scores)
		} else {
			require.Empty(t, m.Scores)
		}
	}
	var assignments []assignment
	e.call(pupil, http.MethodGet, "/assignments", nil, &assignments)
	require.Equal(t, []assignment{{c.ID, "10.a", "Anna Skolotāja", wantTasks, want}}, assignments)

	access := func(viewer, author uuid.UUID, taskID string, want bool) {
		t.Helper()
		got, err := e.repo.TeachesAuthor(ctx, viewer, author, taskID)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	access(anna, pupil, "zeta", true)
	access(anna, pupil, "extra", false)
	access(other, pupil, "zeta", false)
	access(idle, pupil, "zeta", false)
	access(pupil, anna, "zeta", false)

	// A renamed task stays assigned.
	e.exec(`UPDATE tasks SET short_id = 'omega' WHERE short_id = 'zeta'`)
	access(anna, pupil, "omega", true)
	// Moving the due date updates the existing assignment.
	e.ok(anna, http.MethodPost, path+"/tasks", assign("2026-12-21", "alfa"))
	c = classData{}
	e.call(anna, http.MethodGet, path, nil, &c)
	require.Len(t, c.Tasks, 3)
	require.Equal(t, "2026-12-21", *c.Tasks[0].DueOn)

	e.ok(anna, http.MethodDelete, path+"/tasks/omega", nil)
	access(anna, pupil, "omega", false)
	e.exec(`UPDATE users SET is_teacher = FALSE WHERE uuid = $1`, anna)
	access(anna, pupil, "alfa", false)
	e.exec(`UPDATE users SET is_teacher = TRUE WHERE uuid = $1`, anna)
	access(anna, pupil, "alfa", true)
	e.ok(pupil, http.MethodDelete, path+"/members/me", nil)
	access(anna, pupil, "alfa", false)

	e.ok(anna, http.MethodDelete, path, nil)
	e.requireError(anna, http.MethodGet, path, nil, http.StatusNotFound, "class_not_found")
}
