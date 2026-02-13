package engine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/project"
)

// ExitCode represents the worker exit status.
type ExitCode int

const (
	ExitClean        ExitCode = 0
	ExitWithWarnings ExitCode = 1
	ExitWithErrors   ExitCode = 2
	ExitPanic        ExitCode = 3
)

// Lifecycle manages the worker process lifecycle: startup, signal handling,
// and shutdown sequencing per the process model spec.
type Lifecycle struct {
	engine  *CoreEngine
	logger  *slog.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	sigCh   chan os.Signal
	wg      sync.WaitGroup
	exitMu  sync.Mutex
	exitErr error
}

// NewLifecycle creates a lifecycle manager for the given engine.
func NewLifecycle(engine *CoreEngine, logger *slog.Logger) *Lifecycle {
	ctx, cancel := context.WithCancel(context.Background())
	return &Lifecycle{
		engine: engine,
		logger: logger,
		ctx:    ctx,
		cancel: cancel,
		sigCh:  make(chan os.Signal, 1),
	}
}

// Context returns the lifecycle's root context. Use this for the MCP server.
func (l *Lifecycle) Context() context.Context {
	return l.ctx
}

// Start begins signal handling. Call this after bootstrap (Phase 1).
func (l *Lifecycle) Start() {
	signal.Notify(l.sigCh, syscall.SIGINT, syscall.SIGTERM)
	l.wg.Add(1)
	go l.signalHandler()
}

// Shutdown performs the graceful shutdown sequence (max 3s).
func (l *Lifecycle) Shutdown() ExitCode {
	l.logger.Info("lifecycle: shutdown initiated")
	l.cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shutdownCancel()

	var exitCode ExitCode

	// 1. Shutdown engine (drains pipeline, closes DBs).
	if err := l.engine.Shutdown(shutdownCtx); err != nil {
		l.logger.Error("lifecycle: engine shutdown error", "error", err)
		exitCode = ExitWithErrors
	}

	// 2. Stop signal handler.
	signal.Stop(l.sigCh)
	close(l.sigCh)

	// 3. Wait for goroutines.
	done := make(chan struct{})
	go func() {
		l.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		l.logger.Warn("lifecycle: goroutine wait timeout")
		if exitCode < ExitWithWarnings {
			exitCode = ExitWithWarnings
		}
	}

	l.logger.Info("lifecycle: shutdown complete", "exit_code", exitCode)
	return exitCode
}

func (l *Lifecycle) signalHandler() {
	defer l.wg.Done()
	for sig := range l.sigCh {
		l.logger.Info("lifecycle: received signal", "signal", sig)
		l.cancel()
		return
	}
}

// Bootstrap performs Phase 1 startup: resolve project root, create engine.
// This must complete in <100ms. No DB opens, no file I/O beyond root resolution.
func Bootstrap(cwd string, logger *slog.Logger) (*CoreEngine, *Lifecycle, error) {
	// 1. Resolve project root.
	resolver, err := project.NewResolver(cwd)
	if err != nil {
		return nil, nil, fmt.Errorf("bootstrap: %w", err)
	}

	// 2. Load config (from storage dir, which may not exist yet — returns defaults).
	cfg, err := config.Load(resolver.StorageDir())
	if err != nil {
		logger.Warn("failed to load config, using defaults", "error", err)
		cfg = config.Default()
	}

	// 3. Create engine (no I/O yet — lazy init on first use).
	engine := NewCoreEngine(resolver, cfg, logger)

	// 4. Create lifecycle manager.
	lifecycle := NewLifecycle(engine, logger)

	return engine, lifecycle, nil
}

// RecoverPanic is the top-level panic recovery wrapper for main.
// It logs the panic and attempts best-effort DB close.
func RecoverPanic(engine *CoreEngine, logger *slog.Logger) {
	if r := recover(); r != nil {
		logger.Error("PANIC", "recover", fmt.Sprintf("%v", r))
		// Best-effort DB close (no WAL checkpoint).
		if engine != nil && engine.memory != nil {
			_ = engine.memory.Close()
		}
		os.Exit(int(ExitPanic))
	}
}
