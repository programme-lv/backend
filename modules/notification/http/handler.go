// Package http serves notifications to the signed-in user.
package http

import (
	"context"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/programme-lv/backend/common/ctxlog"
	hf "github.com/programme-lv/backend/common/httpfunc"
	"github.com/programme-lv/backend/common/jsonresp"
	"github.com/programme-lv/backend/common/srvcerror"
	"github.com/programme-lv/backend/modules/notification"
	"github.com/programme-lv/backend/modules/user/auth"
)

// Handler serves the notification endpoints.
type Handler struct {
	store *notification.Store
}

// NewHandler returns a handler backed by store.
func NewHandler(store *notification.Store) *Handler {
	return &Handler{store: store}
}

// RegisterRoutes adds the notification endpoints to r.
func (h *Handler) RegisterRoutes(r *chi.Mux, jwtKey, _ []byte, cookieSecure bool, pwdChangedAt auth.PasswordChangedAtLookup) {
	r.Group(func(r chi.Router) {
		r.Use(auth.HttpJwtAuthentication(
			jwtKey,
			auth.WithSecureCookie(cookieSecure),
			auth.WithPasswordChangedAtLookup(pwdChangedAt),
		))
		r.Get("/notifications", hf.NoReqJsonResp(h.list))
		r.Post("/notifications/read", hf.JsonReqNoResp(h.markRead))
	})
}

type scoreView struct {
	ReceivedTenths int `json:"received_tenths"`
	PossibleTenths int `json:"possible_tenths"`
}

type notificationView struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
	Unread    bool      `json:"unread"`
	SubmID    string    `json:"subm_id"`
	TaskID    string    `json:"task_id"`
	TaskName  string    `json:"task_name"`
	OldScore  scoreView `json:"old_score"`
	NewScore  scoreView `json:"new_score"`
}

func (h *Handler) list(ctx context.Context) ([]notificationView, jsonresp.HttpStatusCoder) {
	user, authErr := auth.GetUserUuidFromCtx(ctx)
	if authErr != nil {
		return nil, jsonresp.ErrHttpUnauthorized
	}
	notifications, err := h.store.List(ctx, user)
	if err != nil {
		return nil, internalError(ctx, "list notifications", user, err)
	}
	views := make([]notificationView, 0, len(notifications))
	for _, n := range notifications {
		views = append(views, notificationView{
			ID:        n.ID,
			Kind:      n.Kind,
			CreatedAt: n.CreatedAt,
			Unread:    n.Unread,
			SubmID:    n.SubmShortID,
			TaskID:    n.TaskShortID,
			TaskName:  n.TaskName,
			OldScore:  scoreView(n.Old),
			NewScore:  scoreView(n.New),
		})
	}
	return views, nil
}

type markReadRequest struct {
	LastID int64 `json:"last_id"`
}

func (h *Handler) markRead(ctx context.Context, req markReadRequest) jsonresp.HttpStatusCoder {
	user, authErr := auth.GetUserUuidFromCtx(ctx)
	if authErr != nil {
		return jsonresp.ErrHttpUnauthorized
	}
	if err := h.store.MarkRead(ctx, user, req.LastID); err != nil {
		return internalError(ctx, "mark notifications read", user, err)
	}
	return nil
}

func internalError(ctx context.Context, action string, user uuid.UUID, err error) jsonresp.HttpStatusCoder {
	ctxlog.FromContext(ctx).Error(action, "module", "notification", "user_uuid", user, "error", err)
	return srvcerror.InternalServerError()
}
