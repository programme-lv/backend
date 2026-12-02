package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/programme-lv/backend/common/jsonresp"
	"github.com/programme-lv/backend/modules/task/appearance"
	"github.com/programme-lv/backend/modules/task/srvc"
)

type appearanceStore interface {
	Get(context.Context, string) (appearance.Assignment, error)
	Replace(context.Context, string, []srvc.Appearance, int64) (appearance.Assignment, error)
}

// WithAppearanceStore enables administrative appearance management.
func WithAppearanceStore(s appearanceStore) HandlerOption {
	return func(h *taskHttpHandler) { h.appearances = s }
}

type replaceAppearancesRequest struct {
	Appearances []srvc.Appearance `json:"appearances"`
	Revision    *int64            `json:"revision"`
}

func (h *taskHttpHandler) appearanceError(ctx context.Context, err error) jsonresp.HttpStatusCoder {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, appearance.ErrInvalid):
		return jsonresp.ErrHttpBadRequest.WithMsg("invalid appearance input")
	case errors.Is(err, appearance.ErrConflict):
		return jsonresp.HttpError{ErrCode: "conflict", ErrMsg: "task revision conflict", HttpStatus: http.StatusConflict}
	case errors.Is(err, appearance.ErrNotFound):
		return jsonresp.HttpError{ErrCode: "not_found", ErrMsg: "task not found", HttpStatus: http.StatusNotFound}
	default:
		h.logger(ctx).Error("appearance database operation", "error", err)
		return jsonresp.ErrInternalServerError
	}
}
func (h *taskHttpHandler) getAppearances(ctx context.Context) (appearance.Assignment, jsonresp.HttpStatusCoder) {
	if h.appearances == nil {
		return appearance.Assignment{}, jsonresp.ErrInternalServerError
	}
	v, err := h.appearances.Get(ctx, chi.URLParamFromCtx(ctx, "taskId"))
	return v, h.appearanceError(ctx, err)
}
func (h *taskHttpHandler) replaceAppearances(ctx context.Context, r replaceAppearancesRequest) (appearance.Assignment, jsonresp.HttpStatusCoder) {
	if h.appearances == nil {
		return appearance.Assignment{}, jsonresp.ErrInternalServerError
	}
	if r.Appearances == nil || r.Revision == nil {
		return appearance.Assignment{}, jsonresp.ErrHttpBadRequest
	}
	id := chi.URLParamFromCtx(ctx, "taskId")
	v, err := h.appearances.Replace(ctx, id, r.Appearances, *r.Revision)
	if err == nil {
		h.invalidateTaskCaches(id)
		// Detail cache keys include aliases; clear all of them after an edit.
		h.getTaskViewCache.Clear()
	}
	return v, h.appearanceError(ctx, err)
}
