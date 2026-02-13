package pipeline

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"GoClaudeMem/internal/domain"
)

// EventWriter is the interface the pipeline uses to persist batches of observations.
// Implemented by the Memory Engine.
type EventWriter interface {
	WriteBatch(ctx context.Context, events []domain.HookEvent) error
}

// FileChangeHint is emitted when PostToolUse events contain affected_files.
type FileChangeHint struct {
	Paths  []string
	Source string // "hook:PostToolUse"
}

// Stats exposes pipeline metrics for backpressure monitoring.
type Stats struct {
	QueueDepth       int   `json:"queue_depth"`
	QueueCapacity    int   `json:"queue_capacity"`
	EventsDropped    int64 `json:"events_dropped"`
	BatchesCommitted int64 `json:"batches_committed"`
	BatchesFailed    int64 `json:"batches_failed"`
	LastCommitMs     int64 `json:"last_commit_ms"`
	LastCommitAt     int64 `json:"last_commit_at"`
}

// Pipeline is the asynchronous event pipeline that bridges hook handlers
// and persistent storage. It buffers events in a ring buffer and commits
// them to SQLite in batches via a background goroutine.
type Pipeline struct {
	buffer    *RingBuffer
	writer    EventWriter
	hintCh    chan FileChangeHint
	logger    *slog.Logger
	batchSize int
	flushMs   int

	batchesCommitted atomic.Int64
	batchesFailed    atomic.Int64
	lastCommitMs     atomic.Int64
	lastCommitAt     atomic.Int64

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewPipeline creates an event pipeline. Call Start to begin the batcher goroutine.
func NewPipeline(writer EventWriter, queueCapacity, batchSize, flushIntervalMs int, logger *slog.Logger) *Pipeline {
	return &Pipeline{
		buffer:    NewRingBuffer(queueCapacity),
		writer:    writer,
		hintCh:    make(chan FileChangeHint, 64),
		logger:    logger,
		batchSize: batchSize,
		flushMs:   flushIntervalMs,
	}
}

// Start launches the batcher goroutine. The pipeline runs until Shutdown is called.
func (p *Pipeline) Start(ctx context.Context) {
	batcherCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.wg.Add(1)
	go p.batcherLoop(batcherCtx)
}

// Enqueue adds an event to the pipeline. Never blocks (<1ms).
func (p *Pipeline) Enqueue(event domain.HookEvent) {
	p.buffer.Enqueue(event)
}

// HintChannel returns the channel for receiving file-change hints.
// The Index Coordinator reads from this channel.
func (p *Pipeline) HintChannel() <-chan FileChangeHint {
	return p.hintCh
}

// Stats returns current pipeline metrics.
func (p *Pipeline) Stats() Stats {
	return Stats{
		QueueDepth:       p.buffer.Len(),
		QueueCapacity:    p.buffer.Capacity(),
		EventsDropped:    p.buffer.Dropped(),
		BatchesCommitted: p.batchesCommitted.Load(),
		BatchesFailed:    p.batchesFailed.Load(),
		LastCommitMs:     p.lastCommitMs.Load(),
		LastCommitAt:     p.lastCommitAt.Load(),
	}
}

// Shutdown signals the batcher to drain and waits up to 2 seconds.
func (p *Pipeline) Shutdown() {
	if p.cancel != nil {
		p.cancel()
	}
	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		p.logger.Warn("pipeline shutdown: drain timeout exceeded")
	}
}

func (p *Pipeline) batcherLoop(ctx context.Context) {
	defer p.wg.Done()

	ticker := time.NewTicker(time.Duration(p.flushMs) * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Drain remaining events with 2s deadline.
			p.drainRemaining()
			return
		case <-ticker.C:
			p.commitBatch(ctx)
		default:
			if p.buffer.Len() >= p.batchSize {
				p.commitBatch(ctx)
			} else {
				// Avoid busy-spinning: wait for ticker or cancellation.
				select {
				case <-ctx.Done():
					p.drainRemaining()
					return
				case <-ticker.C:
					p.commitBatch(ctx)
				}
			}
		}
	}
}

func (p *Pipeline) commitBatch(ctx context.Context) {
	events := p.buffer.Drain(p.batchSize)
	if len(events) == 0 {
		return
	}

	start := time.Now()
	err := p.writer.WriteBatch(ctx, events)
	durationMs := time.Since(start).Milliseconds()

	p.lastCommitMs.Store(durationMs)
	p.lastCommitAt.Store(time.Now().UnixMilli())

	if err != nil {
		p.batchesFailed.Add(1)
		p.logger.Error("pipeline batch commit failed", "error", err, "events", len(events))
		// Retry once after 100ms.
		time.Sleep(100 * time.Millisecond)
		if retryErr := p.writer.WriteBatch(ctx, events); retryErr != nil {
			p.logger.Error("pipeline batch retry failed, dropping batch", "error", retryErr, "events", len(events))
		} else {
			p.batchesCommitted.Add(1)
		}
		return
	}

	p.batchesCommitted.Add(1)

	// Extract and route file-change hints from PostToolUse events.
	p.routeFileChangeHints(events)
}

func (p *Pipeline) drainRemaining() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	for {
		events := p.buffer.Drain(p.batchSize)
		if len(events) == 0 {
			return
		}
		if err := p.writer.WriteBatch(ctx, events); err != nil {
			p.logger.Warn("pipeline drain: batch write failed", "error", err, "events", len(events))
			return
		}
		p.batchesCommitted.Add(1)
		p.routeFileChangeHints(events)
	}
}

func (p *Pipeline) routeFileChangeHints(events []domain.HookEvent) {
	for _, event := range events {
		if event.Type != domain.HookPostToolUse {
			continue
		}
		payload, ok := event.Payload.(domain.PostToolUsePayload)
		if !ok || len(payload.AffectedFiles) == 0 {
			continue
		}
		hint := FileChangeHint{
			Paths:  payload.AffectedFiles,
			Source: "hook:PostToolUse",
		}
		select {
		case p.hintCh <- hint:
		default:
			p.logger.Warn("file-change hint channel full, dropping hint", "paths", len(hint.Paths))
		}
	}
}
