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
	"github.com/praetorianer777/tagebuch/internal/backup"
	"github.com/praetorianer777/tagebuch/internal/bridge"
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

const usage = `Usage:
  tagebuch                            run the server
  tagebuch reset-password <username>  give an account a new random password
  tagebuch backup <file.zip>          write database and recordings to a new ZIP file
  tagebuch version                    print the version

Settings come from TAGEBUCH_* environment variables, see README.md.
`

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 0:
		err = run(log)
	case args[0] == "reset-password" && len(args) == 2:
		err = resetPassword(args[1])
	case args[0] == "backup" && len(args) == 2:
		err = runBackup(args[1])
	case args[0] == "version" && len(args) == 1:
		fmt.Println(version)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// resetPassword is the way back in for an admin who forgot their password;
// it needs access to the server, which is what makes it safe.
func resetPassword(username string) error {
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("no database at %s: %w", cfg.DBPath(), err)
	}
	ctx := context.Background()
	conn, err := db.Open(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()
	password, err := store.New(conn).ResetPassword(ctx, username)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("there is no account %q", username)
	}
	if err != nil {
		return err
	}
	fmt.Printf("New password for %s: %s\nAll devices of this account are logged out. Change the password in the app (⚙).\n",
		username, password)
	return nil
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
	if err := arch.UpgradeMarkdown(ctx, st, log); err != nil {
		return fmt.Errorf("upgrade markdown files: %w", err)
	}
	// Generous timeouts: on a CPU-only server a long recording can take
	// many minutes to transcribe.
	client := &http.Client{Timeout: time.Hour}
	svc := &services.Manager{Store: st, Client: client, Defaults: map[string]string{
		services.STTURL: cfg.STTURL, services.STTModel: cfg.STTModel, services.STTLanguage: cfg.STTLanguage,
		services.STTKey: cfg.STTKey, services.LLMAPI: cfg.LLMAPI, services.LLMURL: cfg.LLMURL,
		services.LLMModel: cfg.LLMModel, services.LLMKey: cfg.LLMKey,
		services.GoTreeURL: cfg.GoTreeURL, services.GoTreeToken: cfg.GoTreeToken, services.ImmichURL: cfg.ImmichURL,
	}}
	// Entry dates go to GoTree as the day in the server's time zone (TZ).
	gt := &bridge.Bridge{Store: st, Settings: svc.Current, AudioPath: arch.Path, Location: time.Local,
		HTTP: &http.Client{Timeout: 20 * time.Minute}}
	w := worker.New(st, arch.Path, svc, svc, log)
	w.Reviewer, w.Location = svc, time.Local
	go w.Run(ctx)

	generated, err := push.GenerateKeys()
	if err != nil {
		return fmt.Errorf("generate VAPID keys: %w", err)
	}
	vapid, err := st.EnsureVAPIDKeys(ctx, generated)
	if err != nil {
		return fmt.Errorf("VAPID keys: %w", err)
	}
	reminders := &push.Reminders{Store: st, Keys: vapid, Client: push.NewClient(), Log: log,
		Now: time.Now, Interval: 30 * time.Second}
	go reminders.Run(ctx)

	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: (&api.Server{
			Store:          st,
			Archive:        arch,
			DataDir:        cfg.DataDir,
			Services:       svc,
			Bridge:         gt,
			MaxUpload:      int64(cfg.MaxUploadMB) << 20,
			Frontend:       web.Dist(),
			Version:        version,
			Location:       time.Local,
			Log:            log,
			Wake:           w.Wake,
			VAPIDPublicKey: vapid.Public,
			Asked:          reminders.Asked,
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

// runBackup writes the same ZIP as the admin download in the app. It opens
// the database next to a running server; SQLite's WAL mode lets both work.
func runBackup(target string) error {
	cfg, err := config.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := db.OpenExisting(ctx, cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()

	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = backup.Write(ctx, f, store.New(conn), cfg.JournalDir(), cfg.DataDir)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(target)
		return fmt.Errorf("backup: %w", err)
	}
	return nil
}
