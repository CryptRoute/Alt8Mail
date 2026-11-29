package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/CryptRoute/Alt8Mail/backend/internal/config"
	"github.com/CryptRoute/Alt8Mail/backend/internal/flowd"
	"github.com/emersion/go-milter"
	"github.com/jackc/pgx/v5/pgxpool"
)

var version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error", "err", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		logger.Error("database configuration error", "err", err)
		cancel()
		os.Exit(1)
	}
	if poolConfig.MaxConns > 4 {
		poolConfig.MaxConns = 4
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		logger.Error("transport rule database connection failed", "err", err)
		cancel()
		os.Exit(1)
	}
	if err := pool.Ping(ctx); err != nil {
		logger.Error("transport rule database ping failed", "err", err)
		pool.Close()
		cancel()
		os.Exit(1)
	}
	cancel()
	defer pool.Close()

	workerCtx, stopWorkers := context.WithCancel(context.Background())
	defer stopWorkers()
	cache := flowd.NewCache(pool, logger)
	cache.Start(workerCtx)
	engine := flowd.NewEngine(cache, logger, cfg.FlowdMaxBodyMB)
	server := engine.Server()

	listener, err := net.Listen("tcp", cfg.FlowdListen)
	if err != nil {
		logger.Error("transport rule milter listen failed", "addr", cfg.FlowdListen, "err", err)
		os.Exit(1)
	}
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-shutdown
		stopWorkers()
		_ = server.Close()
	}()
	logger.Info("transport rule milter listening", "addr", cfg.FlowdListen, "version", version)
	if err := server.Serve(listener); err != nil && !errors.Is(err, milter.ErrServerClosed) && !errors.Is(err, context.Canceled) {
		logger.Error("transport rule milter stopped", "err", err)
		os.Exit(1)
	}
}
