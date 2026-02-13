package hooks

import (
	"context"
	"encoding/json"
	"log/slog"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/engine"
	"GoClaudeMem/internal/security"
)

// Handler receives raw hook events from Claude Code, validates and routes them.
// Hooks MUST be non-blocking; failures MUST NOT break Claude Code.
type Handler struct {
	memory   engine.MemoryEngine
	redactor *security.Pipeline
	logger   *slog.Logger
}

// NewHandler creates a hook handler backed by the given memory engine.
func NewHandler(memory engine.MemoryEngine, logger *slog.Logger) *Handler {
	return &Handler{
		memory:   memory,
		redactor: security.NewPipeline(nil, nil),
		logger:   logger,
	}
}

// NewHandlerWithRedactor creates a hook handler with a custom redaction pipeline.
func NewHandlerWithRedactor(memory engine.MemoryEngine, redactor *security.Pipeline, logger *slog.Logger) *Handler {
	return &Handler{
		memory:   memory,
		redactor: redactor,
		logger:   logger,
	}
}

// Handle dispatches a hook event. It recovers from panics and never returns
// an error to the caller — failures are logged and the event is dropped.
func (h *Handler) Handle(ctx context.Context, event domain.HookEvent) {
	defer func() {
		if r := recover(); r != nil {
			h.logger.Error("panic in hook handler", "hook", event.Type, "recover", r)
		}
	}()

	if err := h.validate(event); err != nil {
		h.logger.Warn("invalid hook event, dropping", "hook", event.Type, "error", err)
		return
	}

	// Apply redaction pipeline before entering the event queue.
	event = h.redact(event)

	if err := h.memory.HandleHook(ctx, event); err != nil {
		h.logger.Warn("hook handling failed, dropping event", "hook", event.Type, "error", err)
	}
}

// HandleRaw parses a raw JSON hook payload and dispatches it.
func (h *Handler) HandleRaw(ctx context.Context, hookType string, rawPayload json.RawMessage) {
	event, err := h.parseEvent(hookType, rawPayload)
	if err != nil {
		h.logger.Warn("failed to parse hook event", "hook", hookType, "error", err)
		return
	}
	h.Handle(ctx, event)
}

func (h *Handler) parseEvent(hookType string, rawPayload json.RawMessage) (domain.HookEvent, error) {
	ht := domain.HookType(hookType)
	event := domain.HookEvent{
		Type: ht,
	}

	// Unmarshal common fields from the raw payload envelope.
	var envelope struct {
		SessionID string `json:"session_id"`
		Timestamp int64  `json:"timestamp"`
	}
	if err := json.Unmarshal(rawPayload, &envelope); err != nil {
		return event, err
	}
	event.SessionID = envelope.SessionID
	event.Timestamp = envelope.Timestamp

	// Unmarshal type-specific payload.
	var payload interface{}
	var err error

	switch ht {
	case domain.HookSessionStart:
		var p domain.SessionStartPayload
		err = json.Unmarshal(rawPayload, &p)
		payload = p
	case domain.HookUserPromptSubmit:
		var p domain.UserPromptSubmitPayload
		err = json.Unmarshal(rawPayload, &p)
		p.PromptSummary = truncate(p.PromptSummary, domain.MaxPromptSummaryLen)
		p.Tags = truncateTags(p.Tags)
		payload = p
	case domain.HookPostToolUse:
		var p domain.PostToolUsePayload
		err = json.Unmarshal(rawPayload, &p)
		p.ToolInputSummary = truncate(p.ToolInputSummary, domain.MaxToolInputSummaryLen)
		p.ToolOutputSummary = truncate(p.ToolOutputSummary, domain.MaxToolOutputSummaryLen)
		p.AffectedFiles = truncateStringSlice(p.AffectedFiles, domain.MaxAffectedFiles)
		payload = p
	case domain.HookStop:
		var p domain.StopPayload
		err = json.Unmarshal(rawPayload, &p)
		p.TurnSummary = truncate(p.TurnSummary, domain.MaxTurnSummaryLen)
		payload = p
	case domain.HookSessionEnd:
		var p domain.SessionEndPayload
		err = json.Unmarshal(rawPayload, &p)
		payload = p
	default:
		return event, domain.ErrInvalidParams("unknown hook type: " + hookType)
	}

	if err != nil {
		return event, err
	}
	event.Payload = payload
	return event, nil
}

func (h *Handler) validate(event domain.HookEvent) error {
	if event.SessionID == "" {
		return domain.ErrInvalidParams("session_id is required")
	}
	if event.Timestamp <= 0 {
		return domain.ErrInvalidParams("timestamp must be positive")
	}
	return nil
}

// redact applies the redaction pipeline to the event's payload fields.
func (h *Handler) redact(event domain.HookEvent) domain.HookEvent {
	if h.redactor == nil {
		return event
	}

	var flags []string
	ctx := &security.RedactionContext{RedactionFlags: &flags}

	switch p := event.Payload.(type) {
	case domain.UserPromptSubmitPayload:
		ctx.Summary = &p.PromptSummary
		ctx.Tags = &p.Tags
		h.redactor.Process(ctx)
		p.PromptSummary = *ctx.Summary
		p.Tags = *ctx.Tags
		event.Payload = p
	case domain.PostToolUsePayload:
		ctx.Summary = &p.ToolInputSummary
		ctx.Detail = &p.ToolOutputSummary
		ctx.AffectedFiles = &p.AffectedFiles
		h.redactor.Process(ctx)
		p.ToolInputSummary = *ctx.Summary
		p.ToolOutputSummary = *ctx.Detail
		p.AffectedFiles = *ctx.AffectedFiles
		event.Payload = p
	case domain.StopPayload:
		ctx.Detail = &p.TurnSummary
		h.redactor.Process(ctx)
		p.TurnSummary = *ctx.Detail
		event.Payload = p
	}

	return event
}

// truncate limits a string to maxLen runes.
func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) > maxLen {
		return string(runes[:maxLen])
	}
	return s
}

// truncateTags enforces MaxTags count and MaxTagLen per tag.
func truncateTags(tags []string) []string {
	if len(tags) > domain.MaxTags {
		tags = tags[:domain.MaxTags]
	}
	for i, t := range tags {
		tags[i] = truncate(t, domain.MaxTagLen)
	}
	return tags
}

// truncateStringSlice limits a slice to maxLen entries.
func truncateStringSlice(s []string, maxLen int) []string {
	if len(s) > maxLen {
		return s[:maxLen]
	}
	return s
}
