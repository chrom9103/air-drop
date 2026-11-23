// Command api は、AirDrop の API サーバーを起動する。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/authadmin"
	"github.com/chrom9103/air-drop/backend/internal/config"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/server"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// shutdownTimeout は、停止の合図を受けてから処理中のリクエストを待つ時間。
// Cloud Run は SIGTERM のあと 10 秒で強制終了するので、それより短くする。
const shutdownTimeout = 8 * time.Second

func main() {
	// 設定を読む前に作り、設定の読み込みに失敗したときも JSON で出す。レベルは設定を読んでから変える。
	var level slog.LevelVar
	logger := logging.New(os.Stdout, &level)
	// 自前のコードはロガーを引数で受け取る。SetDefault は、外部のライブラリが slog の既定のロガーに出すログの受け皿にする。
	slog.SetDefault(logger)

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	level.Set(cfg.LogLevel)

	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

// run は、サーバーを起動し、停止の合図を受けたら処理中のリクエストを待って止める。
func run(cfg config.Config, logger *slog.Logger) error {
	// サーバーが動いている間続く context。JWKS のキャッシュの定期更新に使い、run を抜けると止める。
	baseCtx, baseCancel := context.WithCancel(context.Background())
	defer baseCancel()

	pool, err := database.New(baseCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	// DB と同じく、起動時に公開鍵を取得できなければ起動を止める
	verifier, err := auth.NewJWKSVerifier(baseCtx, cfg.SupabaseURL)
	if err != nil {
		return fmt.Errorf("load JWKS: %w", err)
	}

	// ぼかす幅は config.Load でも確かめているが、NewBlurrer の確認も通らなければ起動を止める
	blurrer, err := location.NewBlurrer(cfg.LocationBlurRadiusM)
	if err != nil {
		return fmt.Errorf("create blurrer: %w", err)
	}

	deps := server.Deps{
		DB:       pool,
		Profiles: profile.NewStore(pool),
		Storage: storage.New(storage.Config{
			SupabaseURL:    cfg.SupabaseURL,
			ServiceRoleKey: cfg.SupabaseServiceRoleKey,
			SignedURLTTL:   cfg.StorageSignedURLTTL,
		}),
		Location: location.NewChecker(location.Config{
			MaxAccuracyM: cfg.LocationMaxAccuracyM,
			MaxSpeedMPS:  cfg.LocationMaxSpeedMPS,
		}),
		Blurrer: blurrer,
		AuthAdmin: authadmin.New(authadmin.Config{
			SupabaseURL:    cfg.SupabaseURL,
			ServiceRoleKey: cfg.SupabaseServiceRoleKey,
		}),
	}
	if err := deps.Validate(); err != nil {
		return err
	}

	handler := server.New(logger, verifier, deps, server.Options{
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		RateLimitPerMinute: cfg.RateLimitPerMinute,
		InternalAPISecret:  cfg.InternalAPISecret,
	})
	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server started", "port", cfg.Port)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
