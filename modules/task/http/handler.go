// Package http is the HTTP gateway for the task module.
//
// It marshals JSON, enforces JWT and admin auth, caches GET responses,
// and maps service errors to HTTP status codes.
// Construct a handler with [NewTaskHttpHandler] and mount it with RegisterRoutes.
package http

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/programme-lv/backend/common/cache"
	"github.com/programme-lv/backend/common/ctxlog"
	"github.com/programme-lv/backend/common/filestore"
	hf "github.com/programme-lv/backend/common/httpfunc"
	submsrvc "github.com/programme-lv/backend/modules/subm/srvc"
	"github.com/programme-lv/backend/modules/task/srvc"
	"github.com/programme-lv/backend/modules/user/auth"
)

// taskHttpHandler serves the task HTTP API.
type taskHttpHandler struct {
	taskSrvc srvc.TaskService

	getTaskViewCache    *cache.LruCache[string, Task]
	getTaskListCache    *cache.LruCache[string, []TaskPreview]
	getTaskFiltersCache *cache.LruCache[string, TaskFilterTree]

	// communityStats is optional. When nil or when its query fails, the task
	// list is still served without the community_stats field.
	communityStats submsrvc.CommunityStatsService
	highlights     highlightStore
	appearances    appearanceStore

	publicAssetStore           *filestore.Store
	testfileStore              *filestore.Store
	testfileDownloadSigningKey []byte
}

// A HandlerOption configures a task HTTP handler.
type HandlerOption func(*taskHttpHandler)

// WithFileStores sets the public asset store, the test-file store,
// and the HMAC key used to sign test-file download URLs.
func WithFileStores(publicAssetStore, testfileStore *filestore.Store, testfileDownloadSigningKey []byte) HandlerOption {
	return func(h *taskHttpHandler) {
		h.publicAssetStore = publicAssetStore
		h.testfileStore = testfileStore
		h.testfileDownloadSigningKey = testfileDownloadSigningKey
	}
}

// WithCommunityStats adds aggregate community statistics to GET /tasks
// previews. It is optional; the field is omitted when the reader is absent or
// when a stats query fails.
func WithCommunityStats(stats submsrvc.CommunityStatsService) HandlerOption {
	return func(h *taskHttpHandler) {
		h.communityStats = stats
	}
}

// NewTaskHttpHandler returns a task HTTP handler that uses taskSrvc.
func NewTaskHttpHandler(taskSrvc srvc.TaskService, opts ...HandlerOption) *taskHttpHandler {
	h := &taskHttpHandler{
		taskSrvc:            taskSrvc,
		getTaskViewCache:    cache.NewLruCache[string, Task](1000),
		getTaskListCache:    cache.NewLruCache[string, []TaskPreview](1000),
		getTaskFiltersCache: cache.NewLruCache[string, TaskFilterTree](8),
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// RegisterRoutes mounts task HTTP routes on r.
// GET /task-filters, GET /tasks, and GET /tasks/{taskId} require a JWT and
// are throttled to one in-flight request to avoid a cache stampede.
// Admin routes require an admin API key.
// Upload and export are throttled separately because they are expensive.
func (h *taskHttpHandler) RegisterRoutes(r *chi.Mux, jwtKey, adminAPIKey []byte, cookieSecure bool, pwdChangedAt auth.PasswordChangedAtLookup) {
	if h.publicAssetStore != nil {
		r.Get("/assets/*", h.ServePublicAsset)
	}
	if h.testfileStore != nil && len(h.testfileDownloadSigningKey) > 0 {
		r.Get("/testfiles/{filename}", h.ServeTestfile)
	}

	r.Group(func(r chi.Router) {
		r.Use(auth.HttpJwtAuthentication(
			jwtKey,
			auth.WithSecureCookie(cookieSecure),
			auth.WithPasswordChangedAtLookup(pwdChangedAt),
		))

		r.Group(func(r chi.Router) {
			r.Use(middleware.ThrottleBacklog(1, 100, 30*time.Second))
			r.Get("/task-filters", hf.NoReqJsonResp(h.GetTaskFilters))
			r.Get("/tasks/{taskId}", hf.NoReqJsonResp(h.GetTaskView))
			r.Get("/tasks", hf.NoReqJsonResp(h.GetTaskList))
		})

		r.Group(func(r chi.Router) {
			r.Use(auth.HttpAllowOnlyAdmins(adminAPIKey))

			r.Group(func(r chi.Router) {
				r.Use(middleware.ThrottleBacklog(1, 2, 30*time.Second))
				r.Get("/tasks/{taskId}/export", h.ExportTask)
				r.Post("/tasks/upload", h.UploadTask)
				r.Patch("/tasks/{taskId}", h.UpdateTask)
			})

			r.Get("/task-highlight-tags", hf.NoReqJsonResp(h.listHighlights))
			r.Post("/task-highlight-tags", hf.JsonReqJsonResp(h.createHighlight))
			r.Patch("/task-highlight-tags/{tagId}", hf.JsonReqJsonResp(h.editHighlight))
			r.Get("/tasks/{taskId}/highlighted-tags", hf.NoReqJsonResp(h.getHighlights))
			r.Patch("/tasks/{taskId}/highlighted-tags", hf.JsonReqJsonResp(h.replaceHighlights))
			r.Get("/tasks/{taskId}/appearances", hf.NoReqJsonResp(h.getAppearances))
			r.Patch("/tasks/{taskId}/appearances", hf.JsonReqJsonResp(h.replaceAppearances))

			r.Delete("/tasks/{taskId}", hf.NoReqNoResp(h.DeleteTask))
			r.Get("/tasks/{taskId}/manifest", hf.NoReqJsonResp(h.GetTaskManifest))
			r.Patch("/tasks/{taskId}/limits", hf.JsonReqJsonResp(h.UpdateTaskLimits))
			r.Patch("/tasks/{taskId}/solutions/{fname}", hf.JsonReqJsonResp(h.UpdateTaskSolution))
			r.Get("/tasks/{taskId}/solutions/{fname}", hf.NoReqJsonResp(h.GetTaskSolution))

			r.Patch("/tasks/{taskId}/statements/{langIso639}", hf.JsonReqNoResp(h.PutStatement))
			r.Post("/tasks/{taskId}/images", h.UploadStatementImage)
			r.Delete("/tasks/{taskId}/images/{filename}", hf.NoReqNoResp(h.DeleteStatementImage))

			r.Post("/tasks/{taskId}/illustration", h.UploadIllustration)
			r.Delete("/tasks/{taskId}/illustration", hf.NoReqNoResp(h.DeleteIllustration))

			r.Get("/tasks/{taskId}/archive", h.ListTaskArchive)
			r.Post("/tasks/{taskId}/archive", h.UploadTaskArchiveFile)
			r.Get("/tasks/{taskId}/archive/*", h.DownloadTaskArchiveFile)
			r.Delete("/tasks/{taskId}/archive/*", h.DeleteTaskArchiveFile)
		})
	})
}

func (h *taskHttpHandler) logger(ctx context.Context) *slog.Logger {
	return ctxlog.FromContext(ctx).With("module", "task", "layer", "http")
}
