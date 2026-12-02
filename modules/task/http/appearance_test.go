package http

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/programme-lv/backend/modules/task/appearance"
	"github.com/programme-lv/backend/modules/task/srvc"
	"github.com/programme-lv/backend/modules/user/auth"
	"github.com/stretchr/testify/require"
)

type fakeAppearanceStore struct{ err error }

func (f *fakeAppearanceStore) Get(context.Context, string) (appearance.Assignment, error) {
	return appearance.Assignment{Appearances: []srvc.Appearance{}}, f.err
}
func (f *fakeAppearanceStore) Replace(_ context.Context, _ string, a []srvc.Appearance, revision int64) (appearance.Assignment, error) {
	return appearance.Assignment{Appearances: a, Revision: revision}, f.err
}
func TestAppearanceRoutes(t *testing.T) {
	jwt := []byte("secret")
	f := &fakeAppearanceStore{}
	h := NewTaskHttpHandler(nil, WithAppearanceStore(f))
	r := chi.NewRouter()
	h.RegisterRoutes(r, jwt, []byte("admin-key"), false, nil)
	user, err := auth.GenerateJWT("user", "", uuid.New(), jwt, time.Hour)
	require.NoError(t, err)
	call := func(method, body, authz, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/tasks/test/appearances", bytes.NewBufferString(body))
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "auth_token", Value: cookie})
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	for _, method := range []string{"GET", "PATCH"} {
		body := `{"appearances":[],"revision":0}`
		require.Equal(t, 401, call(method, body, "", "").Code)
		require.Equal(t, 403, call(method, body, "", user).Code)
		require.Equal(t, 200, call(method, body, "Bearer admin-key", "").Code)
	}
	for _, body := range []string{`{}`, `{"appearances":null,"revision":0}`, `{"appearances":[]}`, `{"appearances":[],"revision":null}`} {
		require.Equal(t, 400, call("PATCH", body, "Bearer admin-key", "").Code, body)
	}
	f.err = appearance.ErrConflict
	require.Equal(t, 409, call("PATCH", `{"appearances":[],"revision":0}`, "Bearer admin-key", "").Code)
}
