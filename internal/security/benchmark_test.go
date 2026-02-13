package security

import (
	"strings"
	"testing"
)

func BenchmarkRedactionPipeline_Small(b *testing.B) {
	p := NewPipeline(nil, nil)
	for i := 0; i < b.N; i++ {
		summary := "implement authentication middleware for JWT validation"
		detail := "added JWT token verification in auth.go"
		files := []string{"src/auth.go", "src/middleware.go"}
		tags := []string{"auth", "jwt"}
		var flags []string
		ctx := &RedactionContext{
			Summary:        &summary,
			Detail:         &detail,
			AffectedFiles:  &files,
			Tags:           &tags,
			RedactionFlags: &flags,
		}
		p.Process(ctx)
	}
}

func BenchmarkRedactionPipeline_WithSecrets(b *testing.B) {
	p := NewPipeline(nil, nil)
	for i := 0; i < b.N; i++ {
		summary := "key AKIAIOSFODNN7EXAMPLE and password = \"secret123\" found"
		detail := "postgres://user:pass@host:5432/db connection string"
		var flags []string
		ctx := &RedactionContext{
			Summary:        &summary,
			Detail:         &detail,
			RedactionFlags: &flags,
		}
		p.Process(ctx)
	}
}

func BenchmarkRedactionPipeline_Large(b *testing.B) {
	p := NewPipeline(nil, nil)
	large := strings.Repeat("word ", 2000)
	for i := 0; i < b.N; i++ {
		summary := large
		detail := large
		var flags []string
		ctx := &RedactionContext{
			Summary:        &summary,
			Detail:         &detail,
			RedactionFlags: &flags,
		}
		p.Process(ctx)
	}
}

func BenchmarkRedactionPipeline_PrivateBlocks(b *testing.B) {
	p := NewPipeline(nil, nil)
	for i := 0; i < b.N; i++ {
		summary := "before <private>secret data here</private> middle <private>more secrets</private> after"
		var flags []string
		ctx := &RedactionContext{
			Summary:        &summary,
			RedactionFlags: &flags,
		}
		p.Process(ctx)
	}
}

func BenchmarkSecretDetection(b *testing.B) {
	stage := &SecretDetectionStage{}
	for i := 0; i < b.N; i++ {
		summary := "AWS key AKIAIOSFODNN7EXAMPLE and token ghp_" + strings.Repeat("a", 40)
		var flags []string
		ctx := &RedactionContext{
			Summary:        &summary,
			RedactionFlags: &flags,
		}
		stage.Process(ctx)
	}
}

func BenchmarkPathDenylist(b *testing.B) {
	stage := &PathDenylistStage{Denylist: defaultPathDenylist}
	files := make([]string, 100)
	for i := range files {
		files[i] = "src/pkg/file" + string(rune('a'+i%26)) + ".go"
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f := make([]string, len(files))
		copy(f, files)
		var flags []string
		ctx := &RedactionContext{
			AffectedFiles:  &f,
			RedactionFlags: &flags,
		}
		stage.Process(ctx)
	}
}
