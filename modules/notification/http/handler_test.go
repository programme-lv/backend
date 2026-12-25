//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/programme-lv/backend/common/testutil"
	"github.com/programme-lv/backend/modules/notification"
	notificationhttp "github.com/programme-lv/backend/modules/notification/http"
	"github.com/programme-lv/backend/modules/user/auth"
	"github.com/stretchr/testify/require"
)

var jwtKey = []byte("test")

type env struct {
	t      *testing.T
	db     *pgxpool.Pool
	store  *notification.Store
	router *chi.Mux
	clock  time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := testutil.MustGetMigratedTestPostgresDb(t)
	store := notification.NewStore(db)
	router := chi.NewRouter()
	notificationhttp.NewHandler(store).RegisterRoutes(router, jwtKey, nil, false, nil)
	return &env{t: t, db: db, store: store, router: router, clock: time.Now().Add(-time.Hour)}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.db.Exec(context.Background(), sql, args...)
	require.NoError(e.t, err)
}

func (e *env) user(username string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO users (uuid, firstname, lastname, username, email, bcrypt_pwd)
		VALUES ($1, '', '', $2, $3, 'x')`, id, username, username+"@example.com")
	return id
}

func (e *env) subm(author uuid.UUID, shortID string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO submissions (uuid, content, author_uuid, task_shortid, lang_shortid, created_at, short_id)
		VALUES ($1, 'code', $2, 'summa', 'cpp17', now(), $3)`, id, author, shortID)
	return id
}

// judge stores a finished evaluation of subm, as a submit or a rejudge does.
func (e *env) judge(subm uuid.UUID, tenths int, errorType *string) {
	e.t.Helper()
	id := uuid.New()
	e.clock = e.clock.Add(time.Minute)
	e.exec(`INSERT INTO evaluations (uuid, stage, score_unit, cpu_lim_ms, mem_lim_kib, subm_uuid, received_score_tenths, possible_score_tenths, error_type, created_at)
		VALUES ($1, 'finished', 'test', 1000, 1000, $2, $3, 1000, $4, $5)`, id, subm, tenths, errorType, e.clock)
	e.exec(`UPDATE submissions SET curr_eval_uuid = $1 WHERE uuid = $2`, id, subm)
	require.NoError(e.t, e.store.NotifyIfScoreChanged(context.Background(), id))
}

type item struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Unread   bool   `json:"unread"`
	SubmID   string `json:"subm_id"`
	TaskID   string `json:"task_id"`
	TaskName string `json:"task_name"`
	OldScore struct {
		Received int `json:"received_tenths"`
	} `json:"old_score"`
	NewScore struct {
		Received int `json:"received_tenths"`
		Possible int `json:"possible_tenths"`
	} `json:"new_score"`
}

func (e *env) call(user uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(e.t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if user != uuid.Nil {
		token, err := auth.GenerateJWT("user", "", user, jwtKey, time.Hour)
		require.NoError(e.t, err)
		req.AddCookie(&http.Cookie{Name: "auth_token", Value: token})
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return w
}

func (e *env) list(user uuid.UUID) []item {
	e.t.Helper()
	w := e.call(user, http.MethodGet, "/notifications", nil)
	require.Equal(e.t, http.StatusOK, w.Code, w.Body.String())
	var response struct {
		Data []item `json:"data"`
	}
	require.NoError(e.t, json.Unmarshal(w.Body.Bytes(), &response))
	require.NotNil(e.t, response.Data)
	return response.Data
}

func TestRejudgeNotifiesAuthorAboutChangedScore(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO tasks (short_id, full_name_dict, orig_lang, readme, mem_lim_megabytes, cpu_time_lim_secs)
		VALUES ('summa', '{"lv": "Summa"}', 'lv', '', 256, 1)`)
	author, other := e.user("author"), e.user("other")
	subm := e.subm(author, "aaaaaa")

	e.judge(subm, 420, nil)
	require.Empty(t, e.list(author), "the first evaluation is not news")
	e.judge(subm, 420, nil)
	require.Empty(t, e.list(author), "the score did not change")

	e.judge(subm, 680, nil)
	got := e.list(author)
	require.Len(t, got, 1)
	require.Equal(t, "score_changed", got[0].Kind)
	require.True(t, got[0].Unread)
	require.Equal(t, "aaaaaa", got[0].SubmID)
	require.Equal(t, "summa", got[0].TaskID)
	require.Equal(t, "Summa", got[0].TaskName)
	require.Equal(t, 420, got[0].OldScore.Received)
	require.Equal(t, 680, got[0].NewScore.Received)
	require.Equal(t, 1000, got[0].NewScore.Possible)
	require.Empty(t, e.list(other))
}

func TestUnreadNotificationFollowsLaterRejudges(t *testing.T) {
	e := newEnv(t)
	author := e.user("author")
	subm := e.subm(author, "aaaaaa")
	e.judge(subm, 420, nil)
	e.judge(subm, 680, nil)

	e.judge(subm, 1000, nil)
	got := e.list(author)
	require.Len(t, got, 1, "one unread notification per submission")
	require.Equal(t, 420, got[0].OldScore.Received, "the score the author last knew")
	require.Equal(t, 1000, got[0].NewScore.Received)

	e.judge(subm, 420, nil)
	require.Empty(t, e.list(author), "the score is back to what the author knew")

	e.judge(subm, 1000, nil)
	require.Equal(t, http.StatusOK, e.call(author, http.MethodPost, "/notifications/read", map[string]any{"last_id": e.list(author)[0].ID}).Code)
	e.judge(subm, 420, nil)
	got = e.list(author)
	require.Len(t, got, 2)
	require.True(t, got[0].Unread)
	require.Equal(t, 1000, got[0].OldScore.Received)
	require.Equal(t, 420, got[0].NewScore.Received)
	require.False(t, got[1].Unread)
}

func TestJudgeFailureIsNotAScoreChange(t *testing.T) {
	e := newEnv(t)
	author := e.user("author")
	subm := e.subm(author, "aaaaaa")
	internal, compilation := "internal", "compilation"
	e.judge(subm, 420, nil)
	e.judge(subm, 0, &internal)
	require.Empty(t, e.list(author))
	e.judge(subm, 420, nil)
	require.Empty(t, e.list(author), "compared with the last real result")
	e.judge(subm, 0, &compilation)
	require.Len(t, e.list(author), 1)
}

func TestMarkRead(t *testing.T) {
	e := newEnv(t)
	author, other := e.user("author"), e.user("other")
	for _, id := range []string{"aaaaaa", "bbbbbb"} {
		subm := e.subm(author, id)
		e.judge(subm, 0, nil)
		e.judge(subm, 500, nil)
	}
	got := e.list(author)
	require.Len(t, got, 2)
	require.Equal(t, "bbbbbb", got[0].SubmID, "newest first")

	older := map[string]any{"last_id": got[1].ID}
	require.Equal(t, http.StatusOK, e.call(other, http.MethodPost, "/notifications/read", older).Code)
	require.True(t, e.list(author)[1].Unread, "another user cannot mark it as read")
	require.Equal(t, http.StatusOK, e.call(author, http.MethodPost, "/notifications/read", older).Code)
	got = e.list(author)
	require.True(t, got[0].Unread, "a notification the page has not shown stays unread")
	require.False(t, got[1].Unread)

	e.exec(`UPDATE notifications SET read_at = now() - interval '31 days' WHERE read_at IS NOT NULL`)
	require.Len(t, e.list(author), 1, "read notifications disappear after 30 days")
}

func TestGuestHasNoNotifications(t *testing.T) {
	e := newEnv(t)
	require.Equal(t, http.StatusUnauthorized, e.call(uuid.Nil, http.MethodGet, "/notifications", nil).Code)
	require.Equal(t, http.StatusUnauthorized, e.call(uuid.Nil, http.MethodPost, "/notifications/read", map[string]any{"last_id": 1}).Code)
}
