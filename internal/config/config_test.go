package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Memory.MaxDBSizeBytes != 256*1024*1024 {
		t.Errorf("MaxDBSizeBytes = %d", cfg.Memory.MaxDBSizeBytes)
	}
	if cfg.Memory.MaxObservations != 100_000 {
		t.Errorf("MaxObservations = %d", cfg.Memory.MaxObservations)
	}
	if cfg.Pipeline.QueueCapacity != 4096 {
		t.Errorf("QueueCapacity = %d", cfg.Pipeline.QueueCapacity)
	}
	if cfg.Pipeline.BatchSize != 64 {
		t.Errorf("BatchSize = %d", cfg.Pipeline.BatchSize)
	}
	if cfg.Pipeline.FlushIntervalMs != 500 {
		t.Errorf("FlushIntervalMs = %d", cfg.Pipeline.FlushIntervalMs)
	}
	if cfg.Index.MaxConcurrentBuilds != 1 {
		t.Errorf("MaxConcurrentBuilds = %d", cfg.Index.MaxConcurrentBuilds)
	}
	if cfg.Index.BuildTimeoutSeconds != 300 {
		t.Errorf("BuildTimeoutSeconds = %d", cfg.Index.BuildTimeoutSeconds)
	}
	if cfg.Index.MaxScanWorkers != 4 {
		t.Errorf("MaxScanWorkers = %d", cfg.Index.MaxScanWorkers)
	}
	if cfg.Security.MaxFileSizeBytes != 10*1024*1024 {
		t.Errorf("MaxFileSizeBytes = %d", cfg.Security.MaxFileSizeBytes)
	}
	if cfg.Logging.Level != "info" {
		t.Errorf("Level = %q", cfg.Logging.Level)
	}
}

func TestLoad_NoFile(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Should return defaults.
	if cfg.Pipeline.QueueCapacity != 4096 {
		t.Errorf("QueueCapacity = %d, want 4096", cfg.Pipeline.QueueCapacity)
	}
}

func TestLoad_ValidFile(t *testing.T) {
	dir := t.TempDir()
	data := `{"pipeline":{"queue_capacity":8192,"batch_size":128},"logging":{"level":"debug"}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Pipeline.QueueCapacity != 8192 {
		t.Errorf("QueueCapacity = %d, want 8192", cfg.Pipeline.QueueCapacity)
	}
	if cfg.Pipeline.BatchSize != 128 {
		t.Errorf("BatchSize = %d, want 128", cfg.Pipeline.BatchSize)
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("Level = %q, want debug", cfg.Logging.Level)
	}
}

func TestLoad_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{invalid`), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestClamp_MinValues(t *testing.T) {
	cfg := Config{
		Pipeline: PipelineConfig{QueueCapacity: 10, BatchSize: 0, FlushIntervalMs: 1},
		Index:    IndexConfig{MaxConcurrentBuilds: 0, MaxScanWorkers: 0, BuildTimeoutSeconds: 1},
	}
	cfg = clamp(cfg)
	if cfg.Pipeline.QueueCapacity != 256 {
		t.Errorf("QueueCapacity = %d, want 256", cfg.Pipeline.QueueCapacity)
	}
	if cfg.Pipeline.BatchSize != 1 {
		t.Errorf("BatchSize = %d, want 1", cfg.Pipeline.BatchSize)
	}
	if cfg.Pipeline.FlushIntervalMs != 50 {
		t.Errorf("FlushIntervalMs = %d, want 50", cfg.Pipeline.FlushIntervalMs)
	}
	if cfg.Index.MaxConcurrentBuilds != 1 {
		t.Errorf("MaxConcurrentBuilds = %d, want 1", cfg.Index.MaxConcurrentBuilds)
	}
	if cfg.Index.MaxScanWorkers != 1 {
		t.Errorf("MaxScanWorkers = %d, want 1", cfg.Index.MaxScanWorkers)
	}
	if cfg.Index.BuildTimeoutSeconds != 10 {
		t.Errorf("BuildTimeoutSeconds = %d, want 10", cfg.Index.BuildTimeoutSeconds)
	}
}

func TestClamp_MaxValues(t *testing.T) {
	cfg := Config{
		Pipeline: PipelineConfig{QueueCapacity: 999999, BatchSize: 9999, FlushIntervalMs: 99999},
		Index:    IndexConfig{MaxScanWorkers: 100},
	}
	cfg = clamp(cfg)
	if cfg.Pipeline.QueueCapacity != 65536 {
		t.Errorf("QueueCapacity = %d, want 65536", cfg.Pipeline.QueueCapacity)
	}
	if cfg.Pipeline.BatchSize != 1024 {
		t.Errorf("BatchSize = %d, want 1024", cfg.Pipeline.BatchSize)
	}
	if cfg.Pipeline.FlushIntervalMs != 10000 {
		t.Errorf("FlushIntervalMs = %d, want 10000", cfg.Pipeline.FlushIntervalMs)
	}
	if cfg.Index.MaxScanWorkers != 16 {
		t.Errorf("MaxScanWorkers = %d, want 16", cfg.Index.MaxScanWorkers)
	}
}
