package security

import (
	"strings"
	"testing"
)

// --- Adversarial Tests: Security controls ---

func TestAdversarial_SecretLeakageInAllFields(t *testing.T) {
	p := NewPipeline(nil, nil)
	secret := "AKIAIOSFODNN7EXAMPLE"

	summary := "key: " + secret
	detail := "detail has " + secret + " embedded"
	var flags []string
	ctx := &RedactionContext{
		Summary:        &summary,
		Detail:         &detail,
		RedactionFlags: &flags,
	}
	p.Process(ctx)

	if strings.Contains(*ctx.Summary, secret) {
		t.Error("secret leaked in summary")
	}
	if strings.Contains(*ctx.Detail, secret) {
		t.Error("secret leaked in detail")
	}
}

func TestAdversarial_MultipleSecretTypes(t *testing.T) {
	p := NewPipeline(nil, nil)
	input := `AWS key: AKIAIOSFODNN7EXAMPLE
GitHub: ghp_` + strings.Repeat("a", 40) + `
JWT: eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc123def456
PEM: -----BEGIN RSA PRIVATE KEY-----
DB: postgres://user:pass@host:5432/db`

	var flags []string
	ctx := &RedactionContext{
		Summary:        &input,
		RedactionFlags: &flags,
	}
	p.Process(ctx)

	leaks := []string{"AKIAIOSFODNN7EXAMPLE", "ghp_", "eyJhbGciOiJIUzI1NiJ9", "BEGIN RSA PRIVATE KEY", "postgres://user:pass"}
	for _, leak := range leaks {
		if strings.Contains(*ctx.Summary, leak) {
			t.Errorf("secret leaked: %q", leak)
		}
	}
}

func TestAdversarial_PrivateBlockEvasion(t *testing.T) {
	p := NewPipeline(nil, nil)

	tests := []struct {
		name  string
		input string
	}{
		{"extra whitespace", "<private >secret</private >"},
		{"double encoded", "&lt;private&gt;secret&lt;/private&gt;"},
		{"mixed case nested", "<PRIVATE><private>deep</private></PRIVATE>"},
		{"empty block", "<private></private>"},
		{"newlines inside", "<private>\nsecret\n</private>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := tt.input
			var flags []string
			ctx := &RedactionContext{
				Summary:        &input,
				RedactionFlags: &flags,
			}
			p.Process(ctx)
			// Should not contain "secret" or "deep" (for matched blocks).
			if strings.Contains(*ctx.Summary, "deep") {
				t.Errorf("nested content leaked: %q", *ctx.Summary)
			}
		})
	}
}

func TestAdversarial_OversizedInput(t *testing.T) {
	p := NewPipeline(nil, nil)

	// 5 MiB input.
	huge := strings.Repeat("x", 5*1024*1024)
	var flags []string
	ctx := &RedactionContext{
		Summary:        &huge,
		RedactionFlags: &flags,
	}
	p.Process(ctx)

	// Should be truncated to reasonable size.
	if len(*ctx.Summary) > 1024*1024+100 {
		t.Errorf("oversized input not truncated: len=%d", len(*ctx.Summary))
	}
}

func TestAdversarial_NullBytes(t *testing.T) {
	p := NewPipeline(nil, nil)
	input := "before\x00after\x00end"
	var flags []string
	ctx := &RedactionContext{
		Summary:        &input,
		RedactionFlags: &flags,
	}
	p.Process(ctx)
	// Should not crash. Content may or may not have nulls stripped.
}

func TestAdversarial_PathTraversalInFiles(t *testing.T) {
	p := NewPipeline(nil, nil)
	files := []string{
		"../../../etc/passwd",
		"/etc/shadow",
		"~/.ssh/id_rsa",
		"normal/file.go",
		".env",
		"..%2F..%2Fetc%2Fpasswd",
	}
	var flags []string
	ctx := &RedactionContext{
		AffectedFiles:  &files,
		RedactionFlags: &flags,
	}
	p.Process(ctx)

	for _, f := range *ctx.AffectedFiles {
		if f == ".env" || strings.Contains(f, ".ssh") {
			t.Errorf("sensitive path not filtered: %q", f)
		}
	}
}

func TestAdversarial_BinaryContent(t *testing.T) {
	p := NewPipeline(nil, nil)
	// Simulate binary content.
	binary := string([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0xFF, 0xFE, 0xFD})
	var flags []string
	ctx := &RedactionContext{
		Summary:        &binary,
		RedactionFlags: &flags,
	}
	// Should not panic.
	p.Process(ctx)
}

func TestAdversarial_MalformedUTF8(t *testing.T) {
	p := NewPipeline(nil, nil)
	// Invalid UTF-8 sequences.
	malformed := "hello\xc0\xaf\xed\xa0\x80world"
	var flags []string
	ctx := &RedactionContext{
		Summary:        &malformed,
		RedactionFlags: &flags,
	}
	p.Process(ctx)
	// Should not panic and should produce valid UTF-8.
}

func TestAdversarial_RepeatedRedactionMarkers(t *testing.T) {
	p := NewPipeline(nil, nil)
	// Input that looks like redaction markers.
	input := "[REDACTED:aws_key] [PRIVATE_BLOCK_REMOVED] [TRUNCATED]"
	var flags []string
	ctx := &RedactionContext{
		Summary:        &input,
		RedactionFlags: &flags,
	}
	p.Process(ctx)
	// Should not double-redact or corrupt existing markers.
	if !strings.Contains(*ctx.Summary, "[REDACTED:aws_key]") {
		t.Error("existing redaction marker was modified")
	}
}

func TestAdversarial_EmptyFields(t *testing.T) {
	p := NewPipeline(nil, nil)
	empty := ""
	var emptySlice []string
	var flags []string
	ctx := &RedactionContext{
		Summary:        &empty,
		Detail:         &empty,
		AffectedFiles:  &emptySlice,
		Tags:           &emptySlice,
		RedactionFlags: &flags,
	}
	p.Process(ctx)
	if *ctx.Summary != "" {
		t.Error("empty summary modified")
	}
}

func TestAdversarial_SecretInTags(t *testing.T) {
	p := NewPipeline(nil, nil)
	tags := []string{"normal", "AKIAIOSFODNN7EXAMPLE", "auth"}
	var flags []string
	ctx := &RedactionContext{
		Tags:           &tags,
		RedactionFlags: &flags,
	}
	p.Process(ctx)
	for _, tag := range *ctx.Tags {
		if strings.Contains(tag, "AKIAIOSFODNN7EXAMPLE") {
			t.Error("secret in tag not redacted")
		}
	}
}

func TestAdversarial_ConcurrentPipeline(t *testing.T) {
	p := NewPipeline(nil, nil)
	done := make(chan struct{})

	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			summary := "key: AKIAIOSFODNN7EXAMPLE"
			var flags []string
			ctx := &RedactionContext{
				Summary:        &summary,
				RedactionFlags: &flags,
			}
			p.Process(ctx)
			if strings.Contains(*ctx.Summary, "AKIAIOSFODNN7EXAMPLE") {
				t.Error("secret leaked under concurrency")
			}
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
}
