// Command api は、AirDrop の API サーバーを起動する。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/config"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/server"
)

// shutdownTimeout は、停止の合図を受けてから処理中のリクエストを待つ時間。
// Cloud Run は SIGTERM のあと 10 秒で強制終了するので、それより短くする。
const shutdownTimeout = 8 * time.Second

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		logging.New(os.Stdout, slog.LevelInfo).Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, cfg.LogLevel)
	// 自前のコードはロガーを引数で受け取る。SetDefault は、外部のライブラリが slog の既定のロガーに出すログの受け皿にする。
	slog.SetDefault(logger)

	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

// run は、サーバーを起動し、停止の合図を受けたら処理中のリクエストを待って止める。
func run(cfg config.Config, logger *slog.Logger) error {
	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           server.New(logger),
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
