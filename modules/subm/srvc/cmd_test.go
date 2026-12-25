package srvc

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/programme-lv/backend/common/srvcerror"
	"github.com/programme-lv/backend/modules/exec"
	"github.com/programme-lv/backend/modules/subm/domain"
	tasksrvc "github.com/programme-lv/backend/modules/task/srvc"
	"github.com/stretchr/testify/require"
)

func TestSubmitSolRejectsDuplicateBeforeDispatch(t *testing.T) {
	handler := submitSolCmdHandler{
		GetAuthorUsername: func(context.Context, uuid.UUID) (string, srvcerror.E) {
			return "user", nil
		},
		GetTask: func(context.Context, string) (tasksrvc.Task, srvcerror.E) {
			return tasksrvc.Task{ShortId: "task"}, nil
		},
		StoreNewSubmission: func(context.Context, *domain.Subm, domain.Eval) error {
			return domain.ErrDuplicateSubmission
		},
		BcastSubmCreated: func(domain.Subm) {
			t.Fatal("duplicate submission broadcast")
		},
		EnqueueExec: func(context.Context, domain.Eval, string, string) srvcerror.E {
			t.Fatal("duplicate submission enqueued")
			return nil
		},
	}
	err := handler.Handle(context.Background(), SubmitSolParams{
		UUID:        uuid.New(),
		AuthorUUID:  uuid.New(),
		TaskShortID: "task",
		ProgrLangID: "cpp17",
		Submission:  "int main() {}",
	})
	require.ErrorIs(t, err, ErrDuplicateSubmission)
	require.Equal(t, http.StatusConflict, err.HttpStatusCode())
}

type dispatchEvalRepo struct {
	EvalRepo
	stored domain.Eval
	ctxErr error
}

func (r *dispatchEvalRepo) StoreEval(ctx context.Context, eval domain.Eval) error {
	r.ctxErr = ctx.Err()
	r.stored = eval
	return nil
}

func TestDispatchFailurePersistsAfterRequestCancellation(t *testing.T) {
	repo := &dispatchEvalRepo{}
	s := NewSubmSrvc(nil, nil, nil, nil, repo)
	eval := domain.Eval{UUID: uuid.New()}
	s.inProgrEval.set(eval)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s.recordDispatchFailure(ctx, eval)
	require.NoError(t, repo.ctxErr)
	require.Equal(t, domain.EvalStageFinished, repo.stored.Stage)
	require.Equal(t, domain.ErrorTypeInternal, repo.stored.Error.Type)
	_, ok := s.inProgrEval.get(eval.UUID)
	require.False(t, ok)
}

func TestTesterUnavailablePersistsAndFinishes(t *testing.T) {
	eval := domain.Eval{UUID: uuid.New()}
	cache := newEvalCache()
	cache.set(eval)
	var stored, broadcast domain.Eval
	h := procExecEvCmdHandler{
		InProgrEval: cache,
		StoreEval: func(_ context.Context, e domain.Eval) error {
			stored = e
			return nil
		},
		BcastEvalUpd: func(e domain.Eval) { broadcast = e },
	}
	require.NoError(t, h.Handle(context.Background(), procExecEvParams{Eval: eval, Event: exec.TesterUnavailable{}}))
	require.Equal(t, domain.EvalStageFinished, stored.Stage)
	require.Equal(t, domain.ErrorTypeTesterUnavailable, stored.Error.Type)
	require.Equal(t, stored, broadcast)
	_, ok := cache.get(eval.UUID)
	require.False(t, ok)
}

func TestEvalFinishedRunsOnceAfterStoring(t *testing.T) {
	eval := domain.Eval{UUID: uuid.New()}
	cache := newEvalCache()
	cache.set(eval)
	stored := false
	var finished []uuid.UUID
	h := procExecEvCmdHandler{
		InProgrEval:  cache,
		StoreEval:    func(context.Context, domain.Eval) error { stored = true; return nil },
		BcastEvalUpd: func(domain.Eval) {},
		EvalFinished: func(_ context.Context, id uuid.UUID) error {
			require.True(t, stored)
			finished = append(finished, id)
			return errors.New("a failure must not affect the evaluation")
		},
	}
	require.NoError(t, h.Handle(context.Background(), procExecEvParams{Eval: eval, Event: exec.ReceivedSubmission{}}))
	require.Empty(t, finished)
	require.NoError(t, h.Handle(context.Background(), procExecEvParams{Eval: eval, Event: exec.FinishedTesting{}}))
	require.Equal(t, []uuid.UUID{eval.UUID}, finished)
}
