package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"GoClaudeMem/internal/engine"
	"GoClaudeMem/internal/plugin/hooks"
	"GoClaudeMem/internal/plugin/mcp"
	"GoClaudeMem/internal/storage"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: goclaudemem <serve|version>\n")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "version":
		fmt.Printf("goclaudemem %s\n", version)
		os.Exit(0)
	case "serve":
		// continue below
	default:
		fmt.Fprintf(os.Stderr, "Usage: goclaudemem <serve|version>\n")
		os.Exit(1)
	}

	logLevel := slog.LevelInfo
	if lvl := os.Getenv("GOCLAUDEMEM_LOG_LEVEL"); lvl != "" {
		switch strings.ToLower(lvl) {
		case "debug":
			logLevel = slog.LevelDebug
		case "warn":
			logLevel = slog.LevelWarn
		case "error":
			logLevel = slog.LevelError
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: logLevel,
	}))

	// Phase 1: Bootstrap (<100ms). Resolve project root, load config, create engine.
	cwd, err := os.Getwd()
	if err != nil {
		logger.Error("failed to get working directory", "error", err)
		os.Exit(1)
	}

	coreEngine, lifecycle, err := engine.Bootstrap(cwd, logger)
	if err != nil {
		logger.Error("bootstrap failed", "error", err)
		os.Exit(1)
	}

	// Set up file logging if configured.
	logFileName := os.Getenv("GOCLAUDEMEM_LOG_FILE")
	if logFileName != "" {
		logPath, err := storage.ManageLogFile(coreEngine.Resolver().LogDir(), logFileName)
		if err != nil {
			logger.Warn("failed to manage log file", "error", err)
		} else if logPath != "" {
			logFile, err := storage.OpenLogFile(logPath)
			if err != nil {
				logger.Warn("failed to open log file", "error", err)
			} else {
				defer logFile.Close()
				logger = slog.New(slog.NewJSONHandler(logFile, &slog.HandlerOptions{Level: logLevel}))
			}
		}
	}

	// Top-level panic recovery.
	defer engine.RecoverPanic(coreEngine, logger)

	// Start lifecycle (signal handling).
	lifecycle.Start()

	// Create adapters that bridge CoreEngine → MCP adapter interfaces.
	memAdapter := engine.NewCoreMemoryAdapter(coreEngine)
	idxAdapter := engine.NewCoreIndexAdapter(coreEngine)
	pgAdapter := engine.NewCorePageIndexAdapter(coreEngine)

	mcpAdapter := mcp.NewAdapter(memAdapter, idxAdapter, pgAdapter)
	hookHandler := hooks.NewHandler(memAdapter, logger)
	server := mcp.NewServer(mcpAdapter, hookHandler, logger)

	logger.Info("goclaudemem starting", "version", version,
		"project_root", coreEngine.Resolver().Root())

	// Serve MCP over stdio. Blocks until stdin closes or context is cancelled.
	if err := server.Serve(lifecycle.Context(), os.Stdin, os.Stdout); err != nil {
		logger.Error("server exited with error", "error", err)
	}

	// Graceful shutdown.
	exitCode := lifecycle.Shutdown()
	logger.Info("goclaudemem shutdown complete")
	os.Exit(int(exitCode))
}
