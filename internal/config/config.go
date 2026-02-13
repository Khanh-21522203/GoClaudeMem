package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds all GoClaudeMem configuration. Read-only after load.
type Config struct {
	Memory   MemoryConfig   `json:"memory"`
	Index    IndexConfig    `json:"index"`
	Pipeline PipelineConfig `json:"pipeline"`
	Security SecurityConfig `json:"security"`
	Logging  LoggingConfig  `json:"logging"`
}

type MemoryConfig struct {
	MaxDBSizeBytes     int64 `json:"max_db_size_bytes"`
	MaxObservations    int   `json:"max_observations"`
	TTLDays            int   `json:"ttl_days"`
	InjectionMaxTokens int   `json:"injection_max_tokens"`
	InjectionMaxItems  int   `json:"injection_max_items"`
}

type IndexConfig struct {
	MaxConcurrentBuilds int `json:"max_concurrent_builds"`
	BuildTimeoutSeconds int `json:"build_timeout_seconds"`
	MaxScanWorkers      int `json:"max_scan_workers"`
}

type PipelineConfig struct {
	QueueCapacity   int `json:"queue_capacity"`
	BatchSize       int `json:"batch_size"`
	FlushIntervalMs int `json:"flush_interval_ms"`
}

type SecurityConfig struct {
	MaxFileSizeBytes  int64    `json:"max_file_size_bytes"`
	MaxChunkSizeBytes int      `json:"max_chunk_size_bytes"`
	PathDenylist      []string `json:"path_denylist"`
	PathAllowlist     []string `json:"path_allowlist"`
}

type LoggingConfig struct {
	Level string `json:"level"`
	File  string `json:"file"`
}

// Default returns a Config with sane defaults.
func Default() Config {
	return Config{
		Memory: MemoryConfig{
			MaxDBSizeBytes:     256 * 1024 * 1024, // 256 MiB
			MaxObservations:    100_000,
			TTLDays:            0, // disabled
			InjectionMaxTokens: 4096,
			InjectionMaxItems:  20,
		},
		Index: IndexConfig{
			MaxConcurrentBuilds: 1,
			BuildTimeoutSeconds: 300,
			MaxScanWorkers:      4,
		},
		Pipeline: PipelineConfig{
			QueueCapacity:   4096,
			BatchSize:       64,
			FlushIntervalMs: 500,
		},
		Security: SecurityConfig{
			MaxFileSizeBytes:  10 * 1024 * 1024, // 10 MiB
			MaxChunkSizeBytes: 32 * 1024,        // 32 KiB
			PathDenylist:      []string{},
			PathAllowlist:     []string{},
		},
		Logging: LoggingConfig{
			Level: "info",
			File:  "", // stderr only
		},
	}
}

// Load reads config from the given path. If the file does not exist,
// returns defaults. The returned config is merged: file values override defaults.
func Load(storageDir string) (Config, error) {
	cfg := Default()
	path := filepath.Join(storageDir, "config.json")

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}

	cfg = clamp(cfg)
	return cfg, nil
}

// clamp enforces min/max bounds on configurable values.
func clamp(cfg Config) Config {
	if cfg.Pipeline.QueueCapacity < 256 {
		cfg.Pipeline.QueueCapacity = 256
	}
	if cfg.Pipeline.QueueCapacity > 65536 {
		cfg.Pipeline.QueueCapacity = 65536
	}
	if cfg.Pipeline.BatchSize < 1 {
		cfg.Pipeline.BatchSize = 1
	}
	if cfg.Pipeline.BatchSize > 1024 {
		cfg.Pipeline.BatchSize = 1024
	}
	if cfg.Pipeline.FlushIntervalMs < 50 {
		cfg.Pipeline.FlushIntervalMs = 50
	}
	if cfg.Pipeline.FlushIntervalMs > 10000 {
		cfg.Pipeline.FlushIntervalMs = 10000
	}
	if cfg.Index.MaxConcurrentBuilds < 1 {
		cfg.Index.MaxConcurrentBuilds = 1
	}
	if cfg.Index.MaxScanWorkers < 1 {
		cfg.Index.MaxScanWorkers = 1
	}
	if cfg.Index.MaxScanWorkers > 16 {
		cfg.Index.MaxScanWorkers = 16
	}
	if cfg.Index.BuildTimeoutSeconds < 10 {
		cfg.Index.BuildTimeoutSeconds = 10
	}
	return cfg
}
