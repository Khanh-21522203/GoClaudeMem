package engine

import (
	"bytes"
	"log/slog"
	"testing"

	"GoClaudeMem/internal/config"
	"GoClaudeMem/internal/project"
)

func TestBootstrap(t *testing.T) {
	dir := t.TempDir()
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	eng, lc, err := Bootstrap(dir, logger)
	if err != nil {
		t.Fatal(err)
	}
	if eng == nil {
		t.Fatal("engine is nil")
	}
	if lc == nil {
		t.Fatal("lifecycle is nil")
	}
	if eng.Resolver().Root() == "" {
		t.Error("root is empty")
	}
}

func TestBootstrap_NonexistentDir(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	_, _, err := Bootstrap("/nonexistent/path/xyz", logger)
	if err == nil {
		t.Error("expected error for nonexistent directory")
	}
}

func TestLifecycle_StartAndShutdown(t *testing.T) {
	dir := t.TempDir()
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	resolver, err := project.NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Pipeline.FlushIntervalMs = 50
	eng := NewCoreEngine(resolver, cfg, logger)
	lc := NewLifecycle(eng, logger)

	lc.Start()

	ctx := lc.Context()
	if ctx == nil {
		t.Fatal("context is nil")
	}

	exitCode := lc.Shutdown()
	if exitCode != ExitClean {
		t.Errorf("exit code = %d, want %d", exitCode, ExitClean)
	}
}

func TestLifecycle_ContextCancelledOnShutdown(t *testing.T) {
	dir := t.TempDir()
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	resolver, err := project.NewResolver(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng := NewCoreEngine(resolver, config.Default(), logger)
	lc := NewLifecycle(eng, logger)

	lc.Start()
	ctx := lc.Context()

	lc.Shutdown()

	select {
	case <-ctx.Done():
		// Expected.
	default:
		t.Error("context should be cancelled after shutdown")
	}
}

func TestExitCodes(t *testing.T) {
	if ExitClean != 0 {
		t.Errorf("ExitClean = %d", ExitClean)
	}
	if ExitWithWarnings != 1 {
		t.Errorf("ExitWithWarnings = %d", ExitWithWarnings)
	}
	if ExitWithErrors != 2 {
		t.Errorf("ExitWithErrors = %d", ExitWithErrors)
	}
	if ExitPanic != 3 {
		t.Errorf("ExitPanic = %d", ExitPanic)
	}
}
