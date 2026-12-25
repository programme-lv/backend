package srvc

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/programme-lv/backend/common/ctxlog"
	"github.com/programme-lv/backend/common/srvcerror"
	"github.com/programme-lv/backend/modules/exec"
	"github.com/programme-lv/backend/modules/plang"
	"github.com/programme-lv/backend/modules/subm/domain"
	tasksrvc "github.com/programme-lv/backend/modules/task/srvc"
	usersrvc "github.com/programme-lv/backend/modules/user"
)

type SubmitSolParams struct {
	UUID        uuid.UUID
	Submission  string
	ProgrLangID string
	TaskShortID string
	AuthorUUID  uuid.UUID
}

func (s *submSrvc) SubmitSol(ctx context.Context, p SubmitSolParams) srvcerror.E {
	log := ctxlog.FromContext(ctx).With("module", "subm", "layer", "srvc")

	now := time.Now()
	quietFor := time.Duration(0)
	notifyAfterQuiet := false
	if s.notifier != nil {
		lastSubmAt, lastSubmErr := s.submRepo.LastSubmAt(ctx)
		if lastSubmErr != nil {
			log.Warn("get last submission time", "error", lastSubmErr)
		} else if shouldNotify(lastSubmAt, now, s.quietPeriod) {
			notifyAfterQuiet = true
			if !lastSubmAt.IsZero() {
				quietFor = now.Sub(lastSubmAt)
			}
		}
	}

	submitSolCmd := submitSolCmdHandler{
		GetAuthorUsername: func(ctx context.Context, uuid uuid.UUID) (string, srvcerror.E) {
			user, err := s.userSrvc.GetUserByUUID(ctx, uuid)
			if err != nil {
				if errors.Is(err, usersrvc.ErrUserNotFound) {
					return "", nil
				}
				return "", err
			}
			return user.Username, nil
		},
		GetTask:            s.taskSrvc.GetTask,
		StoreNewSubmission: s.submRepo.StoreNewSubmission,
		BcastSubmCreated:   s.broadcastSubmCreated,
		EnqueueExec:        s.enqueueExecAndListen,
	}
	if notifyAfterQuiet {
		submitSolCmd.NotifyActivity = func(subm domain.Subm, username string) {
			s.notifySubmission(ctx, subm, username, quietFor)
		}
	}

	return submitSolCmd.Handle(ctx, p)
}

type submitSolCmdHandler struct {
	GetAuthorUsername  func(ctx context.Context, uuid uuid.UUID) (string, srvcerror.E)
	GetTask            func(ctx context.Context, shortId string) (tasksrvc.Task, srvcerror.E)
	StoreNewSubmission func(ctx context.Context, subm *domain.Subm, eval domain.Eval) error
	BcastSubmCreated   func(subm domain.Subm)
	EnqueueExec        func(ctx context.Context, eval domain.Eval, srcCode string, prLangId string) srvcerror.E

	// NotifyActivity is called after a submission is stored. It must not
	// affect submission handling.
	NotifyActivity func(subm domain.Subm, username string)
}

const MaxSubmLengthKB = 64

func (h submitSolCmdHandler) Handle(ctx context.Context, p SubmitSolParams) srvcerror.E {
	log := ctxlog.FromContext(ctx).With("handler", "submit solution")

	if len(p.Submission) > MaxSubmLengthKB*1024 {
		reason := "submission too long"
		log.Warn(reason, "size", len(p.Submission))
		return ErrSubmTooLong
	}

	username, err := h.GetAuthorUsername(ctx, p.AuthorUUID)
	if err != nil {
		action := "get submission author"
		log.Error(action, "author_uuid", p.AuthorUUID, "error", err)
		return srvcerror.InternalServerError()
	}

	if username == "" {
		log.Warn("user not found", "author_uuid", p.AuthorUUID)
		return ErrUserNotFound
	}

	l, getProgrLangErr := plang.GetProgrLangById(p.ProgrLangID)
	if getProgrLangErr != nil {
		action := "get progr lang"
		log.Error(action, "prog_lang_id", p.ProgrLangID, "error", getProgrLangErr)
		return getProgrLangErr
	}

	t, getTaskErr := h.GetTask(ctx, p.TaskShortID)
	if getTaskErr != nil {
		action := "get task"
		log.Error(action, "task_id", p.TaskShortID, "error", getTaskErr)
		return getTaskErr
	}

	evalUuid := uuid.New()
	submEntity := domain.Subm{
		UUID:         p.UUID,
		Content:      p.Submission,
		AuthorUUID:   p.AuthorUUID,
		TaskShortID:  t.ShortId,
		LangShortID:  l.ID,
		CurrEvalUUID: evalUuid,
		CreatedAt:    time.Now(),
	}
	eval := domain.NewEval(evalUuid, submEntity.UUID, t)
	eval.AddExamples(t)

	storeSubmErr := h.StoreNewSubmission(ctx, &submEntity, eval)
	if storeSubmErr != nil {
		if errors.Is(storeSubmErr, domain.ErrDuplicateSubmission) {
			return ErrDuplicateSubmission
		}
		action := "store submission"
		log.Error(action, "subm_uuid", p.UUID, "error", storeSubmErr)
		return srvcerror.InternalServerError()
	}

	if h.NotifyActivity != nil {
		h.NotifyActivity(submEntity, username)
	}

	h.BcastSubmCreated(submEntity)

	enqueueErr := h.EnqueueExec(ctx, eval, submEntity.Content, l.ID)
	if enqueueErr != nil {
		action := "enqueue execution"
		log.Error(action, "eval_uuid", evalUuid, "error", enqueueErr)
		return srvcerror.InternalServerError()
	}

	return nil
}

func (s *submSrvc) ReEvalSubm(ctx context.Context, submUuid uuid.UUID) srvcerror.E {
	reevalSubmCmd := reEvalSubmHandler{
		GetSubm:     s.submRepo.GetSubm,
		GetTask:     s.taskSrvc.GetTask,
		StoreEval:   s.evalRepo.StoreEval,
		AssignEval:  s.submRepo.AssignEval,
		EnqueueExec: s.enqueueExecAndListen,
	}
	return reevalSubmCmd.Handle(ctx, submUuid)
}

type reEvalSubmHandler struct {
	// get persisted submission entity by uuid
	GetSubm func(ctx context.Context, submUuid uuid.UUID) (domain.Subm, error)

	// get persisted task entity by short id
	GetTask func(ctx context.Context, shortId string) (tasksrvc.Task, srvcerror.E)

	// persist evaluation entity
	StoreEval func(ctx context.Context, eval domain.Eval) error

	// assign evaluation to submission
	AssignEval func(ctx context.Context, submUuid uuid.UUID, evalUuid uuid.UUID) error

	// enqueue evaluation for corresponding submission execution by tester
	EnqueueExec func(ctx context.Context, eval domain.Eval, srcCode string, prLangId string) srvcerror.E
}

func (h reEvalSubmHandler) Handle(ctx context.Context, submUuid uuid.UUID) srvcerror.E {
	log := ctxlog.FromContext(ctx).With("handler", "re eval subm")
	ctx = ctxlog.WithLogger(ctx, log)

	subm, getSubmErr := h.GetSubm(ctx, submUuid)
	if getSubmErr != nil {
		action := "get subm"
		log.Error(action, "subm_uuid", submUuid, "error", getSubmErr)
		return srvcerror.InternalServerError()
	}

	t, getTaskErr := h.GetTask(ctx, subm.TaskShortID)
	if getTaskErr != nil {
		action := "get task"
		log.Error(action, "task_short_id", subm.TaskShortID, "error", getTaskErr)
		return srvcerror.InternalServerError()
	}

	evalUuid := uuid.New()
	eval := domain.NewEval(evalUuid, subm.UUID, t)
	eval.AddExamples(t)

	storeEvalErr := h.StoreEval(ctx, eval)
	if storeEvalErr != nil {
		action := "store eval"
		log.Error(action, "eval_uuid", evalUuid, "error", storeEvalErr)
		return srvcerror.InternalServerError()
	}

	assignEvalErr := h.AssignEval(ctx, subm.UUID, evalUuid)
	if assignEvalErr != nil {
		action := "assign eval to subm"
		log.Error(action, "subm_uuid", subm.UUID, "eval_uuid", evalUuid, "error", assignEvalErr)
		return srvcerror.InternalServerError()
	}

	enqueueExecErr := h.EnqueueExec(ctx, eval, subm.Content, subm.LangShortID)
	if enqueueExecErr != nil {
		action := "enqueue execution"
		log.Error(action, "eval_uuid", evalUuid, "error", enqueueExecErr)
		return srvcerror.InternalServerError()
	}

	return nil
}

func (s *submSrvc) enqueueExecAndListen(ctx context.Context, eval domain.Eval, srcCode string, prLangId string) srvcerror.E {
	log := ctxlog.FromContext(ctx)

	// Add eval to in-progress map before enqueueing
	s.inProgrEval.set(eval)

	err := s.execSrvc.Enqueue(
		ctx,
		eval.UUID,
		srcCode,
		prLangId,
		constructExecEnqueueTests(ctx, eval, s.taskSrvc.GetTestDownlUrl),
		exec.TestingParams{
			CpuMs:      eval.CpuLimMs,
			MemKiB:     eval.MemLimKiB,
			Checker:    eval.Checker,
			Interactor: eval.Interactor,
			Groups:     scoringGroups(eval),
		},
	)
	if err != nil {
		action := "enqueue execution"
		log.Error(action, "eval_uuid", eval.UUID, "error", err)
		s.recordDispatchFailure(ctx, eval)
		return srvcerror.InternalServerError()
	}

	ch, listenErr := s.execSrvc.Listen(ctx, eval.UUID)
	if listenErr != nil {
		action := "subscribe to execution"
		log.Error(action, "eval_uuid", eval.UUID, "error", listenErr)
		s.recordDispatchFailure(ctx, eval)
		return srvcerror.InternalServerError()
	}

	// create a new background context for the event processing goroutine
	processCtx := context.Background()
	go func(execEvCh <-chan exec.Event) {
		for ev := range execEvCh {
			err := procExecEvCmdHandler{
				StoreEval:     s.evalRepo.StoreEval,
				BcastEvalUpd:  s.broadcastEvalUpdate,
				GetEvalByUuid: s.evalRepo.GetEval,
				InProgrEval:   s.inProgrEval,
				EvalFinished:  s.evalFinished,
			}.Handle(processCtx, procExecEvParams{
				Eval:  eval,
				Event: ev,
			})
			if err != nil {
				action := "process execution event"
				log.Error(action, "eval_uuid", eval.UUID, "error", err)
				continue
			}
		}
	}(ch)

	return nil
}

func (s *submSrvc) recordDispatchFailure(ctx context.Context, eval domain.Eval) {
	s.inProgrEval.delete(eval.UUID)
	eval.Stage = domain.EvalStageFinished
	eval.Error = &domain.EvalError{Type: domain.ErrorTypeInternal}

	// A cancelled submit request must still leave a retryable evaluation.
	storeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.evalRepo.StoreEval(storeCtx, eval); err != nil {
		ctxlog.FromContext(ctx).Error("store dispatch failure", "eval_uuid", eval.UUID, "error", err)
		return
	}
	s.broadcastEvalUpdate(eval)
}

func constructExecEnqueueTests(
	ctx context.Context,
	eval domain.Eval,
	getTestDownlUrl func(ctx context.Context, testFileSha256 string) (string, srvcerror.E),
) []exec.TestFile {
	log := ctxlog.FromContext(ctx)

	evalReqTests := make([]exec.TestFile, len(eval.Tests))
	for i, test := range eval.Tests {
		if test.Example {
			input := test.Input
			answer := test.Answer
			evalReqTests[i] = exec.TestFile{
				InContent:  &input,
				AnsContent: &answer,
			}
			continue
		}
		inputS3Url, err := getTestDownlUrl(ctx, test.InpSha256)
		if err != nil {
			action := "get download URL for input"
			log.Error(action, "sha256", test.InpSha256, "error", err)
		}
		answerS3Url, err := getTestDownlUrl(ctx, test.AnsSha256)
		if err != nil {
			action := "get download URL for answer"
			log.Error(action, "sha256", test.AnsSha256, "error", err)
		}
		evalReqTests[i] = exec.TestFile{
			InSha256:    &test.InpSha256,
			AnsSha256:   &test.AnsSha256,
			InDownlUrl:  &inputS3Url,
			AnsDownlUrl: &answerS3Url,
		}
	}
	return evalReqTests
}

func scoringGroups(eval domain.Eval) [][]int {
	switch eval.ScoreUnit {
	case domain.ScoreUnitTestGroup:
		groups := make([][]int, 0, len(eval.Groups))
		for _, g := range eval.Groups {
			groups = append(groups, g.TgTests)
		}
		return groups
	case domain.ScoreUnitSubtask:
		groups := make([][]int, 0, len(eval.Subtasks))
		for _, st := range eval.Subtasks {
			groups = append(groups, st.StTests)
		}
		return groups
	default:
		return nil
	}
}

type procExecEvParams struct {
	Eval  domain.Eval
	Event exec.Event
}

type procExecEvCmdHandler struct {
	StoreEval     func(ctx context.Context, eval domain.Eval) error
	BcastEvalUpd  func(eval domain.Eval)
	GetEvalByUuid func(ctx context.Context, uuid uuid.UUID) (domain.Eval, error)
	InProgrEval   *evalCache

	// EvalFinished is called after a finished evaluation is stored. It must
	// not affect the evaluation. It may be nil.
	EvalFinished func(ctx context.Context, evalUUID uuid.UUID) error
}

func (h procExecEvCmdHandler) Handle(ctx context.Context, p procExecEvParams) error {
	log := ctxlog.FromContext(ctx)

	latestEval, ok := h.InProgrEval.get(p.Eval.UUID)
	if !ok {
		action := "eval not found in in-memory cache"
		log.Error(action, "eval_uuid", p.Eval.UUID)
		return srvcerror.InternalServerError()
	}
	log.Debug("received event", "event", p.Event.Type())

	eval := applyExecEventToEval(latestEval, p.Event)

	final := false
	final = final || p.Event.Type() == exec.InternalServerErrorType
	final = final || p.Event.Type() == exec.TesterUnavailableType
	final = final || p.Event.Type() == exec.CompilationErrorType
	final = final || p.Event.Type() == exec.FinishedTestingType

	if final {
		err := h.StoreEval(ctx, eval)
		if err != nil {
			log.Error("store evaluation", "error", err)
			return srvcerror.InternalServerError()
		}
		h.InProgrEval.delete(p.Eval.UUID)
		if h.EvalFinished != nil {
			if err := h.EvalFinished(ctx, eval.UUID); err != nil {
				log.Error("handle finished evaluation", "eval_uuid", eval.UUID, "error", err)
			}
		}
	} else {
		finishedTests := 0
		for _, test := range eval.Tests {
			if test.Finished || test.Ig {
				finishedTests++
			}
		}
		log.Debug("test progress", "finished", finishedTests, "total", len(eval.Tests))
		h.InProgrEval.set(eval)
	}

	h.BcastEvalUpd(eval)
	return nil
}
