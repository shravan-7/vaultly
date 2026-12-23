package logger

import (
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
)

// ToggleDebugOnHUP switches the level between the configured one and debug on
// each SIGHUP, so debug logs can be had without a restart: `docker compose kill
// -s HUP api`.
func ToggleDebugOnHUP(atom *zap.AtomicLevel, log *zap.Logger) {
	configured := atom.Level()
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	go func() {
		for range hup {
			next := zap.DebugLevel
			if atom.Level() == zap.DebugLevel {
				next = configured
			}
			atom.SetLevel(next)
			log.Info("log level changed", zap.String("level", next.String()))
		}
	}()
}
