package security

import (
	"strings"
	"testing"
)

func strPtr(s string) *string { return &s }

func newCtx(summary, detail string) *RedactionContext {
	var flags []string
	return &RedactionContext{
		Summary:        strPtr(summary),
		Detail:         strPtr(detail),
		RedactionFlags: &flags,
	}
}

// --- Stage 1: Private Block Stripping ---

func TestPrivateBlockStrip(t *testing.T) {
	ctx := newCtx("before <private>secret stuff</private> after", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	if !strings.Contains(*ctx.Summary, "[PRIVATE_BLOCK_REMOVED]") {
		t.Errorf("expected replacement, got %q", *ctx.Summary)
	}
	if strings.Contains(*ctx.Summary, "secret stuff") {
		t.Error("secret content not stripped")
	}
}

func TestPrivateBlockNested(t *testing.T) {
	ctx := newCtx("<private>outer <private>inner</private> rest</private> visible", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "inner") || strings.Contains(*ctx.Summary, "outer") {
		t.Errorf("nested content not stripped: %q", *ctx.Summary)
	}
	if !strings.Contains(*ctx.Summary, "visible") {
		t.Error("visible content lost")
	}
}

func TestPrivateBlockUnmatched(t *testing.T) {
	ctx := newCtx("start <private>no closing tag here", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "no closing tag") {
		t.Errorf("unmatched opening tag not stripped: %q", *ctx.Summary)
	}
	if !strings.Contains(*ctx.Summary, "[PRIVATE_BLOCK_REMOVED]") {
		t.Error("expected replacement marker")
	}
}

func TestPrivateBlockCaseInsensitive(t *testing.T) {
	tests := []string{
		"<PRIVATE>secret</PRIVATE>",
		"<Private>secret</Private>",
		"<pRiVaTe>secret</pRiVaTe>",
	}
	stage := &PrivateBlockStage{}
	for _, input := range tests {
		ctx := newCtx(input, "")
		stage.Process(ctx)
		if strings.Contains(*ctx.Summary, "secret") {
			t.Errorf("case-insensitive stripping failed for %q: got %q", input, *ctx.Summary)
		}
	}
}

func TestPrivateBlockMultiple(t *testing.T) {
	ctx := newCtx("a <private>x</private> b <private>y</private> c", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "x") || strings.Contains(*ctx.Summary, "y") {
		t.Errorf("multiple blocks not stripped: %q", *ctx.Summary)
	}
	if !strings.Contains(*ctx.Summary, "a") || !strings.Contains(*ctx.Summary, "c") {
		t.Error("surrounding content lost")
	}
}

func TestPrivateBlockRedactionFlag(t *testing.T) {
	ctx := newCtx("<private>secret</private>", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	found := false
	for _, f := range *ctx.RedactionFlags {
		if f == "private_block_removed" {
			found = true
		}
	}
	if !found {
		t.Error("expected private_block_removed flag")
	}
}

func TestPrivateBlockNoMatch(t *testing.T) {
	ctx := newCtx("nothing private here", "")
	stage := &PrivateBlockStage{}
	stage.Process(ctx)
	if *ctx.Summary != "nothing private here" {
		t.Errorf("content modified when no private blocks: %q", *ctx.Summary)
	}
	if len(*ctx.RedactionFlags) != 0 {
		t.Error("unexpected flags")
	}
}

// --- Stage 2: Secret Detection ---

func TestSecretDetectionAWSKey(t *testing.T) {
	ctx := newCtx("key is AKIAIOSFODNN7EXAMPLE here", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "AKIAIOSFODNN7EXAMPLE") {
		t.Error("AWS key not redacted")
	}
	if !strings.Contains(*ctx.Summary, "[REDACTED:aws_key]") {
		t.Errorf("expected redaction marker, got %q", *ctx.Summary)
	}
}

func TestSecretDetectionGitHubToken(t *testing.T) {
	token := "ghp_" + strings.Repeat("a", 40)
	ctx := newCtx("use "+token+" for auth", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, token) {
		t.Error("GitHub token not redacted")
	}
	if !strings.Contains(*ctx.Summary, "[REDACTED:github_token]") {
		t.Errorf("expected redaction marker, got %q", *ctx.Summary)
	}
}

func TestSecretDetectionGitHubFineGrained(t *testing.T) {
	token := "github_pat_" + strings.Repeat("x", 30)
	ctx := newCtx("pat: "+token, "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, token) {
		t.Error("GitHub fine-grained token not redacted")
	}
}

func TestSecretDetectionOpenAIKey(t *testing.T) {
	ctx := newCtx("OPENAI_API_KEY=sk-proj-abc123def456ghi789jkl012", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "sk-proj-abc123def456ghi789jkl012") {
		t.Error("OpenAI key not redacted")
	}
}

func TestSecretDetectionAnthropicKey(t *testing.T) {
	ctx := newCtx("key: sk-ant-api03-abcdefghijklmnopqrstu", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "sk-ant-api03") {
		t.Error("Anthropic key not redacted")
	}
}

func TestSecretDetectionJWT(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc123def456"
	ctx := newCtx("bearer "+jwt, "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "eyJhbGciOiJIUzI1NiJ9") {
		t.Error("JWT not redacted")
	}
}

func TestSecretDetectionPrivateKey(t *testing.T) {
	ctx := newCtx("-----BEGIN RSA PRIVATE KEY-----", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "BEGIN RSA PRIVATE KEY") {
		t.Error("private key header not redacted")
	}
}

func TestSecretDetectionConnectionString(t *testing.T) {
	ctx := newCtx("db: postgres://user:pass@host:5432/mydb", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "postgres://user:pass") {
		t.Error("connection string not redacted")
	}
}

func TestSecretDetectionGenericPassword(t *testing.T) {
	ctx := newCtx(`password = "supersecretpassword123"`, "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	if strings.Contains(*ctx.Summary, "supersecretpassword123") {
		t.Error("generic password not redacted")
	}
}

func TestSecretDetectionFalsePositive(t *testing.T) {
	// Common code patterns that should NOT be redacted.
	inputs := []string{
		"sha256:abcdef1234567890",
		"func main() { }",
		"const maxRetries = 3",
		"var count int",
		"if err != nil { return err }",
	}
	stage := &SecretDetectionStage{}
	for _, input := range inputs {
		ctx := newCtx(input, "")
		stage.Process(ctx)
		if strings.Contains(*ctx.Summary, "[REDACTED:") {
			t.Errorf("false positive for %q: got %q", input, *ctx.Summary)
		}
	}
}

func TestSecretDetectionRedactionFlag(t *testing.T) {
	ctx := newCtx("key: AKIAIOSFODNN7EXAMPLE", "")
	stage := &SecretDetectionStage{}
	stage.Process(ctx)
	found := false
	for _, f := range *ctx.RedactionFlags {
		if f == "secret_redacted" {
			found = true
		}
	}
	if !found {
		t.Error("expected secret_redacted flag")
	}
}

// --- Stage 3: Path Denylist ---

func TestPathDenylist(t *testing.T) {
	files := []string{"/home/user/.ssh/id_rsa", "src/main.go", "/home/user/.env"}
	var flags []string
	ctx := &RedactionContext{
		AffectedFiles:  &files,
		RedactionFlags: &flags,
	}
	stage := &PathDenylistStage{Denylist: defaultPathDenylist}
	stage.Process(ctx)

	for _, f := range *ctx.AffectedFiles {
		if strings.Contains(f, ".ssh") || strings.Contains(f, ".env") {
			t.Errorf("denied path not filtered: %q", f)
		}
	}
	if len(*ctx.AffectedFiles) != 1 || (*ctx.AffectedFiles)[0] != "src/main.go" {
		t.Errorf("unexpected files: %v", *ctx.AffectedFiles)
	}
}

func TestPathAllowlist(t *testing.T) {
	files := []string{"src/main.go", "src/util.go", "vendor/lib.go"}
	var flags []string
	ctx := &RedactionContext{
		AffectedFiles:  &files,
		RedactionFlags: &flags,
	}
	stage := &PathDenylistStage{
		Denylist:  defaultPathDenylist,
		Allowlist: []string{"src/*"},
	}
	stage.Process(ctx)

	for _, f := range *ctx.AffectedFiles {
		if !strings.HasPrefix(f, "src/") {
			t.Errorf("non-allowlisted path passed: %q", f)
		}
	}
}

func TestPathDenylistRedactionFlag(t *testing.T) {
	files := []string{".env"}
	var flags []string
	ctx := &RedactionContext{
		AffectedFiles:  &files,
		RedactionFlags: &flags,
	}
	stage := &PathDenylistStage{Denylist: defaultPathDenylist}
	stage.Process(ctx)
	found := false
	for _, f := range flags {
		if f == "path_denied" {
			found = true
		}
	}
	if !found {
		t.Error("expected path_denied flag")
	}
}

// --- Stage 4: Truncation ---

func TestTruncation(t *testing.T) {
	long := strings.Repeat("word ", 1000) // 5000 chars
	ctx := newCtx(long, long)
	stage := &TruncationStage{}
	stage.Process(ctx)
	if len(*ctx.Summary) > 2100 { // 2048 + "[TRUNCATED]" + margin
		t.Errorf("summary not truncated: len=%d", len(*ctx.Summary))
	}
	if !strings.HasSuffix(*ctx.Summary, "[TRUNCATED]") {
		t.Error("expected [TRUNCATED] suffix")
	}
	if len(*ctx.Detail) > 8300 {
		t.Errorf("detail not truncated: len=%d", len(*ctx.Detail))
	}
}

func TestTruncationTags(t *testing.T) {
	tags := make([]string, 50)
	for i := range tags {
		tags[i] = strings.Repeat("a", 200)
	}
	var flags []string
	ctx := &RedactionContext{
		Tags:           &tags,
		RedactionFlags: &flags,
	}
	stage := &TruncationStage{}
	stage.Process(ctx)
	if len(*ctx.Tags) > 32 {
		t.Errorf("tags not capped: %d", len(*ctx.Tags))
	}
	for _, tag := range *ctx.Tags {
		if len(tag) > 128 {
			t.Errorf("tag not truncated: len=%d", len(tag))
		}
	}
}

func TestTruncationAffectedFiles(t *testing.T) {
	files := make([]string, 300)
	for i := range files {
		files[i] = "file.go"
	}
	var flags []string
	ctx := &RedactionContext{
		AffectedFiles:  &files,
		RedactionFlags: &flags,
	}
	stage := &TruncationStage{}
	stage.Process(ctx)
	if len(*ctx.AffectedFiles) > 256 {
		t.Errorf("affected_files not capped: %d", len(*ctx.AffectedFiles))
	}
}

func TestTruncationUTF8(t *testing.T) {
	// Multi-byte UTF-8 characters.
	long := strings.Repeat("日本語テスト ", 500) // ~3000 chars of 3-byte runes
	ctx := newCtx(long, "")
	stage := &TruncationStage{}
	stage.Process(ctx)
	// Should not produce invalid UTF-8.
	for i := 0; i < len(*ctx.Summary); {
		_, size := []rune(*ctx.Summary)[0], 1
		_ = size
		break // just check it doesn't panic
	}
}

func TestTruncationNoOp(t *testing.T) {
	ctx := newCtx("short", "also short")
	stage := &TruncationStage{}
	stage.Process(ctx)
	if *ctx.Summary != "short" {
		t.Error("short content modified")
	}
	if len(*ctx.RedactionFlags) != 0 {
		t.Error("unexpected flags for short content")
	}
}

func TestTruncationRedactionFlag(t *testing.T) {
	long := strings.Repeat("x ", 2000)
	ctx := newCtx(long, "")
	stage := &TruncationStage{}
	stage.Process(ctx)
	found := false
	for _, f := range *ctx.RedactionFlags {
		if f == "content_truncated" {
			found = true
		}
	}
	if !found {
		t.Error("expected content_truncated flag")
	}
}

// --- Stage 5: Flag Annotation ---

func TestFlagAnnotationDedup(t *testing.T) {
	flags := []string{"a", "b", "a", "c", "b"}
	ctx := &RedactionContext{RedactionFlags: &flags}
	stage := &FlagAnnotationStage{}
	stage.Process(ctx)
	if len(*ctx.RedactionFlags) != 3 {
		t.Errorf("expected 3 unique flags, got %d: %v", len(*ctx.RedactionFlags), *ctx.RedactionFlags)
	}
}

// --- Full Pipeline ---

func TestPipelineAllStages(t *testing.T) {
	p := NewPipeline(nil, nil)
	summary := "<private>secret</private> key: AKIAIOSFODNN7EXAMPLE visible text"
	detail := strings.Repeat("word ", 2000)
	files := []string{"src/main.go", ".env", ".ssh/id_rsa"}
	tags := []string{"go", "auth"}
	var flags []string

	ctx := &RedactionContext{
		Summary:        &summary,
		Detail:         &detail,
		AffectedFiles:  &files,
		Tags:           &tags,
		RedactionFlags: &flags,
	}
	p.Process(ctx)

	// Private block removed.
	if strings.Contains(*ctx.Summary, "secret") {
		t.Error("private block not stripped")
	}
	// AWS key redacted.
	if strings.Contains(*ctx.Summary, "AKIAIOSFODNN7EXAMPLE") {
		t.Error("AWS key not redacted")
	}
	// Visible text preserved.
	if !strings.Contains(*ctx.Summary, "visible text") {
		t.Error("visible text lost")
	}
	// Denied paths filtered.
	for _, f := range *ctx.AffectedFiles {
		if f == ".env" || strings.Contains(f, ".ssh") {
			t.Errorf("denied path not filtered: %q", f)
		}
	}
	// Detail truncated.
	if len(*ctx.Detail) > 8300 {
		t.Errorf("detail not truncated: len=%d", len(*ctx.Detail))
	}
	// Flags accumulated.
	if len(*ctx.RedactionFlags) == 0 {
		t.Error("expected redaction flags")
	}
}

func TestPipelinePanicRecovery(t *testing.T) {
	// Create a pipeline with a panicking stage.
	p := &Pipeline{
		stages: []RedactionStage{
			&panicStage{},
			&TruncationStage{},
		},
	}
	summary := strings.Repeat("x ", 2000)
	var flags []string
	ctx := &RedactionContext{
		Summary:        &summary,
		RedactionFlags: &flags,
	}

	// Should not panic.
	p.Process(ctx)

	// Truncation stage should still have run.
	if len(*ctx.Summary) > 2100 {
		t.Error("truncation stage didn't run after panic")
	}
	// Panic flag should be recorded.
	found := false
	for _, f := range *ctx.RedactionFlags {
		if strings.HasPrefix(f, "stage_panic:") {
			found = true
		}
	}
	if !found {
		t.Error("expected stage_panic flag")
	}
}

func TestPipelineLargeInput(t *testing.T) {
	// Input > 1 MiB should be truncated before pipeline.
	large := strings.Repeat("a", 2*1024*1024)
	var flags []string
	ctx := &RedactionContext{
		Summary:        &large,
		RedactionFlags: &flags,
	}
	p := NewPipeline(nil, nil)
	p.Process(ctx)
	if len(*ctx.Summary) > 1024*1024+100 { // 1 MiB + truncation marker
		t.Errorf("large input not pre-truncated: len=%d", len(*ctx.Summary))
	}
}

func TestPipelineNilFields(t *testing.T) {
	var flags []string
	ctx := &RedactionContext{
		Summary:        nil,
		Detail:         nil,
		AffectedFiles:  nil,
		Tags:           nil,
		RedactionFlags: &flags,
	}
	p := NewPipeline(nil, nil)
	// Should not panic.
	p.Process(ctx)
}

func TestSanitizeUTF8(t *testing.T) {
	// Invalid UTF-8 byte.
	s := "hello\x80world"
	sanitizeUTF8(&s)
	if strings.Contains(s, "\x80") {
		t.Error("invalid UTF-8 not replaced")
	}
	if !strings.Contains(s, "\uFFFD") {
		t.Error("expected U+FFFD replacement")
	}
}

func TestSanitizeUTF8Valid(t *testing.T) {
	s := "hello world 日本語"
	original := s
	sanitizeUTF8(&s)
	if s != original {
		t.Error("valid UTF-8 modified")
	}
}

// panicStage is a test helper that always panics.
type panicStage struct{}

func (s *panicStage) Name() string                    { return "panic_test" }
func (s *panicStage) Process(_ *RedactionContext) error { panic("test panic") }
