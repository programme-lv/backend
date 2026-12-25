package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lmittmann/tint"
	"github.com/programme-lv/backend/common/ctxlog"
	"github.com/programme-lv/backend/conf"
	"github.com/programme-lv/backend/modules/class"
	classhttp "github.com/programme-lv/backend/modules/class/http"
	"github.com/programme-lv/backend/modules/exec"
	exechttp "github.com/programme-lv/backend/modules/exec/http"
	"github.com/programme-lv/backend/modules/notification"
	notificationhttp "github.com/programme-lv/backend/modules/notification/http"
	planghttp "github.com/programme-lv/backend/modules/plang/http"
	"github.com/programme-lv/backend/modules/subm/domain"
	submhttp "github.com/programme-lv/backend/modules/subm/http"
	"github.com/programme-lv/backend/modules/subm/notify"
	submpgrepo "github.com/programme-lv/backend/modules/subm/pgrepo"
	"github.com/programme-lv/backend/modules/subm/srvc"
	"github.com/programme-lv/backend/modules/task/appearance"
	"github.com/programme-lv/backend/modules/task/highlight"
	taskhttp "github.com/programme-lv/backend/modules/task/http"
	"github.com/programme-lv/backend/modules/task/repo"
	tasksrvc "github.com/programme-lv/backend/modules/task/srvc"
	"github.com/programme-lv/backend/modules/task/storage"
	usersrvc "github.com/programme-lv/backend/modules/user"
	userhttp "github.com/programme-lv/backend/modules/user/http"
	"github.com/programme-lv/backend/modules/user/mail"
	"github.com/schollz/progressbar/v3"
)

func main() {
	setupLogger()

	listenResults := flag.Bool("listen-sqs", true, "Whether to listen for NATS execution results")
	flag.Parse()

	address := conf.GetListenAddrFromEnv()

	jwtKey := conf.MustGetJwtKeyFromEnv()
	adminAPIKey := conf.MustGetAdminAPIKeyFromEnv()
	cookieDomain := conf.MustGetCookieDomainFromEnv()
	cookieSecure := conf.MustGetCookieSecureFromEnv()

	storageRoot := conf.MustGetFileStorageRootFromEnv()
	storageLock, lockErr := storage.Lock(storageRoot)
	if lockErr != nil {
		slog.Error("lock task storage", "error", lockErr)
		os.Exit(1)
	}
	defer storageLock.Close()
	pgPool := conf.MustGetPgxPoolFromEnv()
	dbUnlock, dbLockErr := storage.LockDatabase(context.Background(), pgPool)
	if dbLockErr != nil {
		slog.Error("lock task database", "error", dbLockErr)
		os.Exit(1)
	}
	defer dbUnlock()
	conf.MustRunPostgresMigrationsFromEnv()
	if err := (storage.Maintenance{DB: pgPool, Root: storageRoot}).Prepare(context.Background()); err != nil {
		slog.Error("prepare task storage", "error", err)
		os.Exit(1)
	}
	slog.Debug("file storage root", "path", storageRoot)
	apiPublicBaseURL := conf.MustGetPublicAPIBaseURLFromEnv()
	testfileSigningKey := conf.MustGetTestfileDownloadSigningKeyFromEnv()
	// Task assets, admin archives and derived cache share the root store but
	// live under separate top-level prefixes (assets/, archive/, cache/).
	publicStore := conf.MustGetFileStore(storageRoot, "")
	testfileStore := conf.MustGetFileStore(storageRoot, "testfiles")
	execStore := conf.MustGetFileStore(storageRoot, "exec")

	execCtx := context.Background()
	execCtx = ctxlog.WithLogger(execCtx, slog.Default().With("module", "exec"))
	execRepo := exec.NewFileExecRepo(execCtx, execStore)
	natsConn := conf.MustGetNatsConnFromEnv(execCtx)
	execSrvc := exec.NewExecSrvc(execCtx, execRepo, natsConn, testfileStore)
	if *listenResults {
		err := execSrvc.StartPollingResultQueue(execCtx)
		if err != nil {
			slog.Error("listen for NATS execution results", "error", err)
			os.Exit(1)
		}
	} else {
		slog.Info("NATS execution result listener disabled")
	}

	// Initialize user service
	emailCfg := conf.MustGetEmailConfigFromEnv()
	var userMailer mail.Mailer = mail.NewNoopMailer()
	if emailCfg.Enabled {
		userMailer = mail.NewSMTPMailer(mail.SMTPConfig{
			Host:     emailCfg.Host,
			Port:     emailCfg.Port,
			Username: emailCfg.Username,
			Password: emailCfg.Password,
			From:     emailCfg.From,
			FromName: emailCfg.FromName,
		})
	}
	userMailer = mail.NewRateLimitedMailer(userMailer, emailCfg.GlobalHourlyLimit)
	userSrvc := usersrvc.NewUserService(pgPool, userMailer, usersrvc.EmailFlowConfig{
		WebsiteBaseURL:  emailCfg.WebsiteBaseURL,
		ResetTokenTTL:   emailCfg.ResetTokenTTL,
		VerifyTokenTTL:  emailCfg.VerifyTokenTTL,
		PerUserCooldown: emailCfg.PerUserCooldown,
	})

	// Initialize task service
	taskRepo := repo.NewTaskPgRepo(pgPool)
	taskSrvc := tasksrvc.NewTaskSrvc(
		taskRepo,
		publicStore,
		testfileStore,
		tasksrvc.WithPublicAPIBaseURL(apiPublicBaseURL),
		tasksrvc.WithTestfileDownloadSigningKey(testfileSigningKey),
	)
	taskSrvc.MigrateLegacyArchiveZips(context.Background())

	// Initialize HTTP handlers
	ntfyCfg := conf.MustGetNtfyConfigFromEnv()
	var submNotifier notify.SubmissionNotifier
	if ntfyCfg.Enabled {
		submNotifier = notify.NewNtfyNotifier(notify.NtfyConfig{
			ServerURL:  ntfyCfg.ServerURL,
			Topic:      ntfyCfg.Topic,
			Token:      ntfyCfg.Token,
			WebsiteURL: ntfyCfg.WebsiteURL,
		})
		slog.Info("submission notifications enabled",
			"server", ntfyCfg.ServerURL,
			"quiet_period", ntfyCfg.QuietPeriod,
		)
	}

	classRepo := class.NewPgRepo(pgPool)
	classHttpHandler := classhttp.NewHandler(class.NewService(classRepo))

	notificationStore := notification.NewStore(pgPool)

	submHttpHandler := newSubmHttpHandler(userSrvc, taskSrvc, execSrvc, submNotifier, ntfyCfg.QuietPeriod, classRepo.TeachesAuthor, notificationStore.NotifyIfScoreChanged)
	communityStatsSrvc := srvc.NewCommunityStatsService(submpgrepo.NewPgCommunityStatsRepo(pgPool))
	taskHttpHandler := taskhttp.NewTaskHttpHandler(
		taskSrvc,
		taskhttp.WithFileStores(publicStore, testfileStore, testfileSigningKey),
		taskhttp.WithCommunityStats(communityStatsSrvc),
		taskhttp.WithHighlightStore(highlight.NewStore(pgPool)),
		taskhttp.WithAppearanceStore(appearance.NewStore(pgPool)),
	)
	aliases, aliasErr := newTaskAliasResolver(context.Background(), pgPool)
	if aliasErr != nil {
		slog.Error("load task aliases", "error", aliasErr)
		os.Exit(1)
	}
	userHttpHandler := userhttp.NewUserHttpHandler(
		userSrvc,
		jwtKey,
		userhttp.WithCookieDomain(cookieDomain),
		userhttp.WithSecureCookie(cookieSecure),
	)
	execHttpHandler := exechttp.NewExecHttpHandler(execSrvc, adminAPIKey)
	plangHttpHandler := planghttp.NewPlangHttpHandler()

	// Start HTTP server
	httpServer := newHTTPServer(
		submHttpHandler,
		taskHttpHandler,
		userHttpHandler,
		execHttpHandler,
		plangHttpHandler,
		classHttpHandler,
		notificationhttp.NewHandler(notificationStore),
		jwtKey,
		adminAPIKey,
		cookieSecure,
		userSrvc.PasswordChangedAt,
		taskAliases(aliases.Resolve),
	)

	slog.Info("starting server", "address", address)
	err := httpServer.start(address)
	slog.Info("server stopped", "error", err)
}

func setupLogger() {
	slog.SetDefault(slog.New(
		tint.NewHandler(os.Stdout, &tint.Options{
			Level:      conf.MustGetLogLevelFromEnv(),
			TimeFormat: time.Kitchen,
			AddSource:  true,
		}),
	))
}

func newSubmHttpHandler(
	userSrvc usersrvc.UserService,
	taskSrvc tasksrvc.TaskService,
	execSrvc exec.CodeExecutionService,
	notifier notify.SubmissionNotifier,
	quietPeriod time.Duration,
	codeAccess srvc.CodeAccess,
	evalFinished func(ctx context.Context, evalUUID uuid.UUID) error,
) *submhttp.SubmHttpHandler {
	pgPool, err := conf.GetPgxPoolFromEnv()
	if err != nil {
		slog.Error("create pg pool", "error", err)
		os.Exit(1)
	}

	submPgRepo := submpgrepo.NewPgSubmRepo(pgPool)
	evalPgRepo := submpgrepo.NewPgEvalRepo(pgPool)
	submSrvc := srvc.NewSubmSrvc(
		userSrvc,
		taskSrvc,
		execSrvc,
		submPgRepo,
		evalPgRepo,
		srvc.WithSubmissionNotifier(notifier, quietPeriod),
		srvc.WithCodeAccess(codeAccess),
		srvc.WithEvalFinished(evalFinished),
	)

	profilePgRepo := submpgrepo.NewPgProfileRepo(pgPool)
	profileSrvc := srvc.NewProfileSrvc(taskSrvc, execSrvc, profilePgRepo)

	// Check if migration is needed and run it
	runScoreMigrationIfNeeded(pgPool, submSrvc, evalPgRepo)

	// In-flight evaluations live in backend memory. After a restart nothing
	// will ever finish them, so enqueue them again before serving requests.
	recoverPendingEvals(context.Background(), pgPool, submSrvc)

	return submhttp.NewSubmHttpHandler(submSrvc, profileSrvc, taskSrvc, userSrvc)
}

// runScoreMigrationIfNeeded checks if there are evaluations without score info
// and recalculates/stores them. This is a one-time migration.
func runScoreMigrationIfNeeded(pgPool *pgxpool.Pool, submSrvc srvc.SubmissionService, evalPgRepo srvc.EvalRepo) {
	ctx := context.Background()

	// Check if there are evaluations missing score info
	var count int
	err := pgPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM submissions s 
		LEFT OUTER JOIN evaluations e ON s.curr_eval_uuid = e.uuid 
		WHERE e.received_score IS NULL
	`).Scan(&count)
	if err != nil {
		slog.Error("check for missing scores", "error", err)
		return
	}

	if count == 0 {
		slog.Info("no evaluations missing score info, skipping migration")
		return
	}

	slog.Warn("found evaluations missing score info, running migration", "count", count)

	subms, err := submSrvc.ListSubms(ctx, srvc.ListSubmsParams{
		Limit:  10000000,
		Offset: 0,
		Search: "",
		Author: nil,
	})
	if err != nil {
		slog.Error("list submissions", "error", err)
		return
	}

	slog.Info("processing submissions", "total", len(subms))
	bar := progressbar.Default(int64(len(subms)), "recalculating scores")

	failed := 0
	for _, subm := range subms {
		bar.Add(1)

		if subm.CurrEvalUUID == uuid.Nil {
			reEvalErr := submSrvc.ReEvalSubm(ctx, subm.UUID)
			slog.Info("re-evaluating submission", "subm_uuid", subm.UUID)
			if reEvalErr != nil {
				slog.Error("re-evaluate submission", "error", reEvalErr, "subm_uuid", subm.UUID)
				failed++
				continue
			}

			subm, err = submSrvc.ViewSubm(ctx, subm.UUID)
			if err != nil {
				slog.Error("get submission after re-eval", "error", err, "subm_uuid", subm.UUID)
				failed++
				continue
			}

			evalFinished := false
			for {
				eval, err := submSrvc.GetEval(ctx, subm.CurrEvalUUID)
				if err != nil {
					slog.Error("get eval during re-eval wait", "error", err, "eval_uuid", subm.CurrEvalUUID)
					break
				}
				if eval.Stage == domain.EvalStageFinished {
					evalFinished = true
					break
				}
				time.Sleep(1 * time.Second)
			}
			if !evalFinished {
				failed++
				continue
			}
			slog.Info("eval finished", "eval_uuid", subm.CurrEvalUUID)
		}

		eval, err := submSrvc.GetEval(ctx, subm.CurrEvalUUID)
		if err != nil {
			slog.Error("get eval", "error", err, "eval_uuid", subm.CurrEvalUUID)
			failed++
			continue
		}

		storeEvalErr := evalPgRepo.StoreEval(ctx, eval)
		if storeEvalErr != nil {
			slog.Error("store eval", "error", storeEvalErr, "eval_uuid", eval.UUID)
			failed++
			continue
		}
	}

	if failed > 0 {
		slog.Error("score migration finished with failures", "failed", failed, "total", len(subms))
		return
	}
	slog.Info("score migration completed")
}

// recoverPendingEvals re-enqueues submissions whose current evaluation never
// finished. Result inboxes and execution state are process-local, so a
// backend restart orphans everything that was in flight.
func recoverPendingEvals(ctx context.Context, pgPool *pgxpool.Pool, submSrvc srvc.SubmissionService) {
	rows, err := pgPool.Query(ctx, `
		SELECT s.uuid
		FROM submissions s
		INNER JOIN evaluations e ON s.curr_eval_uuid = e.uuid
		WHERE e.stage <> 'finished'
		ORDER BY s.created_at
		LIMIT 1000
	`)
	if err != nil {
		slog.Error("list unfinished evaluations", "error", err)
		return
	}
	defer rows.Close()

	var submUUIDs []uuid.UUID
	for rows.Next() {
		var submUUID uuid.UUID
		if err := rows.Scan(&submUUID); err != nil {
			slog.Error("scan unfinished evaluation", "error", err)
			return
		}
		submUUIDs = append(submUUIDs, submUUID)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate unfinished evaluations", "error", err)
		return
	}
	if len(submUUIDs) == 0 {
		return
	}

	slog.Warn("re-enqueueing unfinished evaluations", "count", len(submUUIDs))
	for _, submUUID := range submUUIDs {
		if err := submSrvc.ReEvalSubm(ctx, submUUID); err != nil {
			slog.Error("re-enqueue unfinished evaluation", "subm_uuid", submUUID, "error", err)
		}
	}
}
