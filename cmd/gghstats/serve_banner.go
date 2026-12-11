package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"strings"

	"github.com/hrodrig/gghstats/internal/server"
	"github.com/hrodrig/gghstats/internal/version"
)

func writeServeStartupBanner(w io.Writer, cfg serveConfig) {
	addr := cfg.Host + ":" + cfg.Port
	fmt.Fprintf(w, "gghstats %s | build %s | platform %s/%s | listen %s\n",
		version.Version,
		version.BuildDate,
		runtime.GOOS, runtime.GOARCH,
		addr,
	)
}

func serveLogLevel() slog.Level {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GGHSTATS_LOG_LEVEL"))) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func initServeLogging() {
	h := server.NewFormatLogHandler(os.Stderr, serveLogLevel())
	slog.SetDefault(slog.New(h))
}
