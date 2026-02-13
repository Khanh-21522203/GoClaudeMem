package domain

// HookType identifies the Claude Code lifecycle hook that produced an observation.
type HookType string

const (
	HookSessionStart     HookType = "session_start"
	HookUserPromptSubmit HookType = "user_prompt"
	HookPostToolUse      HookType = "post_tool_use"
	HookStop             HookType = "stop"
	HookSessionEnd       HookType = "session_end"
)

// Observation is the core memory unit stored in the append-only SQLite DB.
type Observation struct {
	ObservationID  string   `json:"observation_id"`
	SessionID      string   `json:"session_id"`
	Timestamp      int64    `json:"timestamp"`
	HookType       HookType `json:"hook_type"`
	Summary        string   `json:"summary"`
	Detail         string   `json:"detail"`
	Tags           []string `json:"tags"`
	RedactionFlags []string `json:"redaction_flags"`
	Provenance     string   `json:"provenance"`
	Forgotten      bool     `json:"forgotten"`
	ForgottenAt    int64    `json:"forgotten_at,omitempty"`
	CreatedAt      int64    `json:"created_at"`
}
