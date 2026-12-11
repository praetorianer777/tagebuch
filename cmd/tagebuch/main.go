// Command tagebuch runs the voice diary: the JSON API, the embedded web app
// and the background worker that transcribes and classifies recordings.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	// Reminders need the users' time zones even where the system has no
	// zone database.
	_ "time/tzdata"

	"github.com/praetorianer777/tagebuch/internal/api"
	"github.com/praetorianer777/tagebuch/internal/archive"
	"github.com/praetorianer777/tagebuch/internal/config"
	"github.com/praetorianer777/tagebuch/internal/db"
	"github.com/praetorianer777/tagebuch/internal/push"
	"github.com/praetorianer777/tagebuch/internal/services"
	"github.com/praetorianer777/tagebuch/internal/store"
	"github.com/praetorianer777/tagebuch/internal/worker"
	"github.com/praetorianer777/tagebuch/web"
)

// version is set at build time from the release tag.
var version = "dev"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.JournalDir(), 0o750); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	conn, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	st := store.New(conn)
	if err := bootstrapAdmin(ctx, st, cfg, log); err != nil {
		return err
	}
	if err := st.PruneSessions(ctx); err != nil {
		return err
	}

	arch := archive.Archive{Root: cfg.JournalDir()}
	// Generous timeouts: on a CPU-only server a long recording can take
	// many minutes to transcribe.
	client := &http.Client{Timeout: time.Hour}
	svc := &services.Manager{Store: st, Client: client, Defaults: map[string]string{
		services.STTURL: cfg.STTURL, services.STTModel: cfg.STTModel, services.STTLanguage: cfg.STTLanguage,
		services.STTKey: cfg.STTKey, services.LLMAPI: cfg.LLMAPI, services.LLMURL: cfg.LLMURL,
		services.LLMModel: cfg.LLMModel, services.LLMKey: cfg.LLMKey,
	}}
	w := worker.New(st, arch.Path, svc, svc, log)
	go w.Run(ctx)

	generated, err := push.GenerateKeys()
	if err != nil {
		return fmt.Errorf("generate VAPID keys: %w", err)
	}
	vapid, err := st.EnsureVAPIDKeys(ctx, generated)
	if err != nil {
		return fmt.Errorf("VAPID keys: %w", err)
	}
	reminders := &push.Reminders{Store: st, Keys: vapid, Client: &http.Client{Timeout: 30 * time.Second}, Log: log,
		Now: time.Now, Interval: 30 * time.Second}
	go reminders.Run(ctx)

	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: (&api.Server{
			Store:          st,
			Archive:        arch,
			Services:       svc,
			MaxUpload:      int64(cfg.MaxUploadMB) << 20,
			Frontend:       web.Dist(),
			Log:            log,
			Wake:           w.Wake,
			VAPIDPublicKey: vapid.Public,
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("tagebuch listening", "version", version, "addr", cfg.ListenAddr, "data", cfg.DataDir)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func bootstrapAdmin(ctx context.Context, st *store.Store, cfg config.Config, log *slog.Logger) error {
	n, err := st.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	if cfg.AdminPassword == "" {
		return errors.New("there is no account yet: set TAGEBUCH_ADMIN_PASSWORD (and optionally " +
			"TAGEBUCH_ADMIN_USER) to create the first admin")
	}
	if _, err := st.CreateFirstAdmin(ctx, cfg.AdminUser, cfg.AdminPassword); err != nil {
		return fmt.Errorf("create first admin: %w", err)
	}
	log.Info("created first admin account", "user", cfg.AdminUser)
	return nil
}
