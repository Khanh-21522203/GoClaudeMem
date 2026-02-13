package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/engine"
)

func newTestHandler() *Handler {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	return NewHandler(&engine.StubMemoryEngine{}, logger)
}

func TestHandle_SessionStart(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookSessionStart,
		SessionID: "sess-1",
		Timestamp: 1700000000000,
		Payload: domain.SessionStartPayload{
			ProjectRoot:       "/home/user/project",
			ClaudeCodeVersion: "1.0.0",
		},
	}
	// Should not panic or error.
	h.Handle(context.Background(), event)
}

func TestHandle_UserPromptSubmit(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookUserPromptSubmit,
		SessionID: "sess-1",
		Timestamp: 1700000000000,
		Payload: domain.UserPromptSubmitPayload{
			PromptSummary: "fix the auth bug",
			PromptHash:    "abc123",
			Tags:          []string{"auth", "bug"},
		},
	}
	h.Handle(context.Background(), event)
}

func TestHandle_PostToolUse(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookPostToolUse,
		SessionID: "sess-1",
		Timestamp: 1700000000000,
		Payload: domain.PostToolUsePayload{
			ToolName:          "read_file",
			ToolInputSummary:  "path: /src/main.go",
			ToolOutputSummary: "package main...",
			AffectedFiles:     []string{"/src/main.go"},
			DurationMs:        50,
			Success:           true,
		},
	}
	h.Handle(context.Background(), event)
}

func TestHandle_Stop(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookStop,
		SessionID: "sess-1",
		Timestamp: 1700000000000,
		Payload: domain.StopPayload{
			Reason:      "end_turn",
			TurnSummary: "Fixed the authentication bug in handler.go",
		},
	}
	h.Handle(context.Background(), event)
}

func TestHandle_SessionEnd(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookSessionEnd,
		SessionID: "sess-1",
		Timestamp: 1700000000000,
		Payload: domain.SessionEndPayload{
			ObservationCount: 42,
		},
	}
	h.Handle(context.Background(), event)
}

func TestHandle_InvalidEvent_MissingSessionID(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookSessionStart,
		SessionID: "",
		Timestamp: 1700000000000,
	}
	// Should not panic — just logs and drops.
	h.Handle(context.Background(), event)
}

func TestHandle_InvalidEvent_ZeroTimestamp(t *testing.T) {
	h := newTestHandler()
	event := domain.HookEvent{
		Type:      domain.HookSessionStart,
		SessionID: "sess-1",
		Timestamp: 0,
	}
	h.Handle(context.Background(), event)
}

func TestHandleRaw_SessionStart(t *testing.T) {
	h := newTestHandler()
	payload := map[string]interface{}{
		"session_id":         "sess-1",
		"timestamp":          1700000000000,
		"project_root":       "/home/user/project",
		"claude_code_version": "1.0.0",
	}
	raw, _ := json.Marshal(payload)
	h.HandleRaw(context.Background(), "session_start", raw)
}

func TestHandleRaw_UnknownHookType(t *testing.T) {
	h := newTestHandler()
	raw := json.RawMessage(`{"session_id": "sess-1", "timestamp": 1700000000000}`)
	// Should not panic — logs warning and drops.
	h.HandleRaw(context.Background(), "unknown_hook", raw)
}

func TestHandleRaw_InvalidJSON(t *testing.T) {
	h := newTestHandler()
	// Should not panic — logs warning and drops.
	h.HandleRaw(context.Background(), "session_start", json.RawMessage(`{invalid`))
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		input  string
		maxLen int
		want   string
	}{
		{"hello", 10, "hello"},
		{"hello world", 5, "hello"},
		{"", 5, ""},
		{"abc", 3, "abc"},
		{"abcd", 3, "abc"},
	}
	for _, tt := range tests {
		got := truncate(tt.input, tt.maxLen)
		if got != tt.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tt.input, tt.maxLen, got, tt.want)
		}
	}
}

func TestTruncateTags(t *testing.T) {
	tags := make([]string, 50)
	for i := range tags {
		tags[i] = "tag"
	}
	result := truncateTags(tags)
	if len(result) != domain.MaxTags {
		t.Errorf("len = %d, want %d", len(result), domain.MaxTags)
	}
}

func TestTruncateStringSlice(t *testing.T) {
	s := make([]string, 300)
	result := truncateStringSlice(s, domain.MaxAffectedFiles)
	if len(result) != domain.MaxAffectedFiles {
		t.Errorf("len = %d, want %d", len(result), domain.MaxAffectedFiles)
	}
}
