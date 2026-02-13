# GoClaudeMem

A local, per-project memory and indexing system for [Claude Code](https://docs.anthropic.com/en/docs/claude-code) sessions. GoClaudeMem captures session observations, indexes project files, and provides progressive retrieval — all running locally with zero network access.

## Features

### Memory System
- **Automatic observation capture** — hooks into Claude Code lifecycle events (session start/end, user prompts, tool use, stop) and records structured observations
- **FTS5 full-text search** with composite ranking (BM25 relevance + recency decay + session affinity)
- **Progressive retrieval** — three-stage pattern: lightweight search cards → expanded timeline → full detail
- **Tombstone-based forget** — soft-delete observations while preserving auditability
- **Retention policies** — configurable max DB size (256 MiB default), max observations (100K), and TTL

### PageIndex (File Indexing)
- **Line-aware chunking** of project files into searchable pages with section anchors
- **Incremental builds** — only re-indexes changed files using `(mtime, size, content_hash)` change detection
- **Language detection** for 18+ languages with extension-based heuristics
- **Real-time updates** via file-change hints from `PostToolUse` hooks
- **Binary file exclusion** and configurable path exclusions

### Extensible Index Framework
- **Plugin architecture** — new index types implement the `Index` interface and register in the `Registry`
- **Coordinator** mediates between the engine API and index implementations
- **Concurrency rules** — concurrent reads, serialized builds, exclusive purge
- **Version migration** support via optional `Migratable` interface

### Security
- **5-stage redaction pipeline** runs synchronously before any content enters the event queue:
  1. `<private>` block stripping (case-insensitive, handles unmatched tags)
  2. Secret detection (13 regex patterns: AWS keys, GitHub tokens, OpenAI keys, JWTs, PEM keys, bearer tokens, connection strings, etc.)
  3. Path denylist filtering (sensitive paths like `~/.ssh/*`, `**/.env`, `**/credentials`)
  4. Content size truncation (word-boundary aware, UTF-8 safe)
  5. Redaction flag annotation for auditability
- **Path containment** — all storage operations validated to stay within `.goclaudemem/`
- **No network access** — strictly local operation, enforced at code level

### Crash Safety
- **SQLite WAL mode** with tuned pragmas (`synchronous=NORMAL`, 8 MiB page cache, 256 MiB mmap)
- **Atomic write pattern** for manifests (write-to-tmp → fsync → rename → fsync dir)
- **Automatic WAL recovery** on startup — no manual intervention needed
- **Batch transactions** with `BEGIN IMMEDIATE` for deadlock avoidance

### Performance
- **Bounded resource usage** — ~30-40 MiB steady-state RSS, 4-5 goroutines idle
- **Async event pipeline** — bounded ring buffer (4096 events), batch commits (64 events/500ms)
- **Sub-millisecond enqueue** — hooks never block Claude Code
- **Fast search** — memory search < 20ms, pageindex search < 50ms (10K entries)

## Architecture

```
Claude Code
  │
  ├── Hooks (async) ──► Hook Handler ──► Redaction Pipeline ──► Event Queue
  │                                                                  │
  │                                                          Batch Committer
  │                                                                  │
  ├── MCP Tools ──► MCP Adapter ──► Core Engine ──► Memory Engine ◄──┘
  │                                      │
  │                                      ├──► Index Coordinator ──► PageIndex
  │                                      │
  │                                      └──► Project Resolver
  │
  └── Slash Commands ──► Command Handler ──► (delegates to MCP tools)
```

### Package Layout

```
cmd/goclaudemem/          Entry point (serve + version subcommands)
internal/
  plugin/
    mcp/                  MCP adapter (JSON-RPC over stdio)
    hooks/                Hook event handler (with redaction)
    commands/             Slash command handler
  engine/                 Core engine orchestrator
  memory/                 Memory engine (observations, FTS5, retrieval)
  index/                  Index framework (registry, coordinator)
    pageindex/            PageIndex implementation
  pipeline/               Event pipeline (ring buffer, batcher)
  security/               Redaction pipeline (5 stages)
  project/                Project root resolution, path containment
  storage/                SQLite pragmas, atomic write, log management
  config/                 Configuration loading and validation
  domain/                 Shared types (observations, hooks, errors)
```

### Storage Layout

```
<ProjectRoot>/
  .goclaudemem/
    config.json                 # optional user configuration
    memory.db                   # observation database (SQLite WAL)
    indexes/
      pageindex/
        index.db                # page database (SQLite WAL)
        manifests/              # append-only generation manifests
        tmp/                    # atomic write staging
    logs/
      goclaudemem.log           # optional file logging
    tmp/                        # global temp directory
```

## Getting Started

### Prerequisites

- **Go 1.22+**
- **Claude Code** >= 1.0.0

### Build from Source

```bash
git clone https://github.com/your-org/GoClaudeMem.git
cd GoClaudeMem
go build -o goclaudemem ./cmd/goclaudemem/
```

### Install

Move the binary to a directory on your `$PATH`:

```bash
mv goclaudemem /usr/local/bin/
```

### Register with Claude Code

Copy the `plugin.json` manifest to your Claude Code plugins directory, or register manually:

```bash
# Verify the binary works
goclaudemem version
# Output: goclaudemem 0.1.0
```

### First Run

GoClaudeMem initializes lazily on first use:

1. Resolves project root via `git rev-parse --show-toplevel` (falls back to cwd)
2. Creates `.goclaudemem/` directory
3. Appends `.goclaudemem/` to `.gitignore`
4. Opens/creates `memory.db` with WAL mode and FTS5

No manual setup required.

## Usage

### Slash Commands

#### Memory

| Command | Description |
|---------|-------------|
| `/mem search <query>` | Search observations by text (FTS5) |
| `/mem recall [window]` | Retrieve recent observations (`1h`, `4h`, `1d`, `7d`) |
| `/mem forget <id>` | Tombstone an observation |
| `/mem status` | Memory subsystem health and statistics |
| `/mem purge --project` | Delete all memory data for the project |

#### Index Framework

| Command | Description |
|---------|-------------|
| `/index list` | List all registered index types |
| `/index status [name]` | Detailed status for an index |
| `/index build <name> [--full\|--incremental]` | Trigger an index build |
| `/index query <name> <query>` | Query an index |
| `/index get <name> <id>` | Retrieve a specific item |
| `/index compact <name>` | Run bounded compaction |
| `/index purge <name>` | Delete all data for an index |

#### PageIndex (Convenience)

| Command | Description |
|---------|-------------|
| `/pageindex build` | Incremental build of the file index |
| `/pageindex search <query>` | Search indexed project files |
| `/pageindex open <pageId>` | Retrieve full page content |
| `/pageindex status` | PageIndex health and statistics |

### MCP Tools

GoClaudeMem exposes 16 MCP tools over stdio for programmatic access:

**Memory:** `memory.search`, `memory.timeline`, `memory.get`, `memory.forget`, `memory.status`

**Index Framework:** `index.list`, `index.status`, `index.build`, `index.query`, `index.get`, `index.compact`, `index.purge`

**PageIndex:** `pageindex.build`, `pageindex.search`, `pageindex.getPage`, `pageindex.status`

### Progressive Retrieval

Memory retrieval follows a three-stage pattern to minimize token usage:

1. **`memory.search`** — returns lightweight cards (~100-200 tokens each) with relevance scores
2. **`memory.timeline`** — expands chronological context around selected observations
3. **`memory.get`** — retrieves full observation detail for a single ID

## Configuration

Create `.goclaudemem/config.json` in your project root to override defaults:

```json
{
  "memory": {
    "max_db_size_bytes": 268435456,
    "max_observations": 100000,
    "ttl_days": 0,
    "injection_max_tokens": 4096,
    "injection_max_items": 20
  },
  "index": {
    "max_concurrent_builds": 1,
    "build_timeout_seconds": 300,
    "max_scan_workers": 4
  },
  "pipeline": {
    "queue_capacity": 4096,
    "batch_size": 64,
    "flush_interval_ms": 500
  },
  "security": {
    "max_file_size_bytes": 10485760,
    "max_chunk_size_bytes": 32768,
    "path_denylist": [],
    "path_allowlist": []
  },
  "logging": {
    "level": "info",
    "file": ""
  }
}
```

All fields are optional — omitted fields use defaults.

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `GOCLAUDEMEM_LOG_LEVEL` | Log level: `debug`, `info`, `warn`, `error` | `info` |
| `GOCLAUDEMEM_LOG_FILE` | Log file name (written to `.goclaudemem/logs/`) | _(stderr only)_ |

## Uninstall

### Remove project data

```bash
# Remove memory only
/mem purge --project

# Remove a specific index
/index purge pageindex

# Remove all GoClaudeMem data
rm -rf .goclaudemem/
```

### Full uninstall

1. Remove `.goclaudemem/` from each project
2. Remove `.goclaudemem/` entry from `.gitignore`
3. Unregister the plugin from Claude Code
4. Remove the binary: `rm /usr/local/bin/goclaudemem`

## Testing

```bash
# Run all tests
go test ./... -count=1

# Run with verbose output
go test ./... -v

# Run benchmarks
go test ./... -bench=. -benchmem

# Run a specific package
go test ./internal/security/... -v
go test ./internal/memory/... -v
```

The test suite includes 278 tests and 12 benchmarks across 14 packages:
- **Unit tests** — schema, FTS5, redaction stages, config, manifest
- **Integration tests** — full pipeline from hook ingestion to retrieval
- **Isolation tests** — project boundary enforcement, path traversal prevention
- **Crash recovery tests** — WAL recovery, integrity checks, concurrent DB access
- **Adversarial tests** — secret leakage, oversized input, malformed UTF-8, concurrent redaction
- **Performance benchmarks** — redaction pipeline, ring buffer, memory search/get/timeline

## Design Principles

1. **No global state** — all state scoped to a project root
2. **Lazy initialization** — DB handles and directories created on first use
3. **Adapter isolation** — MCP layer is a thin translation shell; core engine never imports transport types
4. **Index extensibility** — new index types via `Index` interface, no coordinator changes needed
5. **Event-driven memory** — hooks feed an async pipeline; memory engine never called synchronously from hooks
6. **No network access** — strictly local operation, no outbound connections, no listeners
7. **Crash tolerance** — SQLite WAL + atomic writes ensure recoverability without manual intervention

## License

[Add your license here]
