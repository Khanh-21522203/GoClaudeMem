package domain

// HookEvent is the base envelope for all hook events received from Claude Code.
type HookEvent struct {
	Type      HookType    `json:"type"`
	SessionID string      `json:"session_id"`
	Timestamp int64       `json:"timestamp"`
	Payload   interface{} `json:"payload"`
}

// SessionStartPayload is the payload for the SessionStart hook.
type SessionStartPayload struct {
	ProjectRoot      string `json:"project_root"`
	ClaudeCodeVersion string `json:"claude_code_version"`
}

// UserPromptSubmitPayload is the payload for the UserPromptSubmit hook.
type UserPromptSubmitPayload struct {
	PromptSummary string   `json:"prompt_summary"`
	PromptHash    string   `json:"prompt_hash"`
	Tags          []string `json:"tags"`
}

// PostToolUsePayload is the payload for the PostToolUse hook.
type PostToolUsePayload struct {
	ToolName           string   `json:"tool_name"`
	ToolInputSummary   string   `json:"tool_input_summary"`
	ToolOutputSummary  string   `json:"tool_output_summary"`
	AffectedFiles      []string `json:"affected_files"`
	DurationMs         int64    `json:"duration_ms"`
	Success            bool     `json:"success"`
}

// StopPayload is the payload for the Stop hook.
type StopPayload struct {
	Reason      string `json:"reason"`
	TurnSummary string `json:"turn_summary"`
}

// SessionEndPayload is the payload for the SessionEnd hook.
type SessionEndPayload struct {
	ObservationCount int `json:"observation_count"`
}

// Field size limits as specified in the hooks documentation.
const (
	MaxPromptSummaryLen     = 2048
	MaxToolInputSummaryLen  = 1024
	MaxToolOutputSummaryLen = 2048
	MaxTurnSummaryLen       = 2048
	MaxAffectedFiles        = 256
	MaxTags                 = 32
	MaxTagLen               = 128
)
