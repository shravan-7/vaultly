package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/shravan-7/vaultly/internal/database"
	"github.com/shravan-7/vaultly/internal/healthcheck"
)

// healthServer answers GET /healthz for the worker (Slice 6.3): 200 when
// Postgres and Redis answer a ping, 503 otherwise.
type healthServer struct {
	srv *http.Server
	rdb *redis.Client
	log *zap.Logger
}

// startHealthServer listens on addr and serves /healthz in the background.
func startHealthServer(addr string, db *database.Pool, redisURL string, log *zap.Logger) (*healthServer, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(opts)
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		_ = rdb.Close() //nolint:errcheck // failing anyway
		return nil, fmt.Errorf("listen on WORKER_HEALTH_ADDR %q: %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		if err := pingAll(ctx, db, rdb); err != nil {
			log.Warn("worker health check failed", zap.Error(err))
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok")) //nolint:errcheck // the prober reads the status
	})
	h := &healthServer{
		srv: &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second},
		rdb: rdb,
		log: log,
	}
	go func() {
		if err := h.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("health server stopped", zap.Error(err))
		}
	}()
	log.Info("worker health check listening", zap.String("addr", ln.Addr().String()))
	return h, nil
}

func pingAll(ctx context.Context, db *database.Pool, rdb *redis.Client) error {
	if err := db.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	return nil
}

func (h *healthServer) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.srv.Shutdown(ctx); err != nil {
		h.log.Warn("stop health server", zap.Error(err))
	}
	if err := h.rdb.Close(); err != nil {
		h.log.Warn("close health redis client", zap.Error(err))
	}
}

// probeHealth runs `worker healthcheck`: it probes this container's worker
// at WORKER_HEALTH_ADDR, without loading the rest of the config.
func probeHealth() int {
	addr := os.Getenv("WORKER_HEALTH_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	url, err := healthcheck.LocalURL(addr, "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return healthcheck.Main(url)
}
