package security

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// RedactionStage is a single stage in the redaction pipeline.
type RedactionStage interface {
	Name() string
	Process(ctx *RedactionContext) error
}

// RedactionContext carries mutable content through the pipeline stages.
type RedactionContext struct {
	Summary        *string
	Detail         *string
	AffectedFiles  *[]string
	Tags           *[]string
	RedactionFlags *[]string
}

// Pipeline executes ordered redaction stages on content.
type Pipeline struct {
	stages []RedactionStage
}

// NewPipeline creates a redaction pipeline with the default stages.
func NewPipeline(pathDenylist, pathAllowlist []string) *Pipeline {
	return &Pipeline{
		stages: []RedactionStage{
			&PrivateBlockStage{},
			&SecretDetectionStage{},
			&PathDenylistStage{Denylist: mergeDenylist(pathDenylist), Allowlist: pathAllowlist},
			&TruncationStage{},
			&FlagAnnotationStage{},
		},
	}
}

// Process runs all stages in order. Never returns an error — failed stages are skipped.
func (p *Pipeline) Process(ctx *RedactionContext) {
	// Guard: extremely large input truncated to 1 MiB before pipeline.
	const maxInput = 1024 * 1024
	if ctx.Summary != nil && len(*ctx.Summary) > maxInput {
		s := (*ctx.Summary)[:maxInput]
		ctx.Summary = &s
	}
	if ctx.Detail != nil && len(*ctx.Detail) > maxInput {
		d := (*ctx.Detail)[:maxInput]
		ctx.Detail = &d
	}

	// Replace invalid UTF-8 with U+FFFD.
	sanitizeUTF8(ctx.Summary)
	sanitizeUTF8(ctx.Detail)

	for _, stage := range p.stages {
		func() {
			defer func() {
				if r := recover(); r != nil {
					// Stage panicked — skip it, continue pipeline.
					addFlag(ctx.RedactionFlags, fmt.Sprintf("stage_panic:%s", stage.Name()))
				}
			}()
			_ = stage.Process(ctx)
		}()
	}
}

// --- Stage 1: Private Block Stripping ---

var (
	privateBlockRe   = regexp.MustCompile(`(?is)<private>.*?</private>`)
	privateUnmatchRe = regexp.MustCompile(`(?is)<private>.*$`)
)

type PrivateBlockStage struct{}

func (s *PrivateBlockStage) Name() string { return "private_block_strip" }

func (s *PrivateBlockStage) Process(ctx *RedactionContext) error {
	stripped := false
	ctx.Summary = stripPrivate(ctx.Summary, &stripped)
	ctx.Detail = stripPrivate(ctx.Detail, &stripped)
	if stripped {
		addFlag(ctx.RedactionFlags, "private_block_removed")
	}
	return nil
}

func stripPrivate(s *string, stripped *bool) *string {
	if s == nil {
		return nil
	}
	result := privateBlockRe.ReplaceAllString(*s, "[PRIVATE_BLOCK_REMOVED]")
	if result != *s {
		*stripped = true
	}
	// Handle unmatched opening tag.
	result2 := privateUnmatchRe.ReplaceAllString(result, "[PRIVATE_BLOCK_REMOVED]")
	if result2 != result {
		*stripped = true
	}
	return &result2
}

// --- Stage 2: Secret Detection ---

type secretPattern struct {
	Type    string
	Pattern *regexp.Regexp
}

var secretPatterns = []secretPattern{
	{"aws_key", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{"aws_secret", regexp.MustCompile(`(?i)aws.{0,20}secret.{0,20}['"][0-9a-zA-Z/+=]{40}['"]`)},
	{"github_token", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]{36,255}`)},
	{"github_fine_grained", regexp.MustCompile(`github_pat_[A-Za-z0-9_]{22,255}`)},
	{"openai_key", regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`)},
	{"anthropic_key", regexp.MustCompile(`sk-ant-[A-Za-z0-9\-]{20,}`)},
	{"slack_token", regexp.MustCompile(`xox[baprs]-[0-9]{10,}-[A-Za-z0-9\-]+`)},
	{"private_key_block", regexp.MustCompile(`-----BEGIN (?:RSA|DSA|EC|OPENSSH) PRIVATE KEY-----`)},
	{"jwt", regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+`)},
	{"generic_api_key", regexp.MustCompile(`(?i)(?:api[_\-]?key|apikey|api[_\-]?secret|api[_\-]?token)\s*[:=]\s*['"]?[A-Za-z0-9_\-]{20,}['"]?`)},
	{"generic_secret", regexp.MustCompile(`(?i)(?:password|passwd|secret|token|credential)\s*[:=]\s*['"]?[^\s'"]{8,}['"]?`)},
	{"connection_string", regexp.MustCompile(`(?i)(?:mongodb|postgres|mysql|redis|amqp)://[^\s]+`)},
	{"bearer_token", regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9_\-.~+/]+=*`)},
}

type SecretDetectionStage struct{}

func (s *SecretDetectionStage) Name() string { return "secret_detection" }

func (s *SecretDetectionStage) Process(ctx *RedactionContext) error {
	count := 0
	ctx.Summary = redactSecrets(ctx.Summary, &count)
	ctx.Detail = redactSecrets(ctx.Detail, &count)
	if ctx.Tags != nil {
		for i, tag := range *ctx.Tags {
			t := tag
			tp := redactSecrets(&t, &count)
			(*ctx.Tags)[i] = *tp
		}
	}
	if count > 0 {
		addFlag(ctx.RedactionFlags, "secret_redacted")
	}
	return nil
}

func redactSecrets(s *string, count *int) *string {
	if s == nil {
		return nil
	}
	result := *s
	for _, sp := range secretPatterns {
		replacement := fmt.Sprintf("[REDACTED:%s]", sp.Type)
		newResult := sp.Pattern.ReplaceAllString(result, replacement)
		if newResult != result {
			*count++
			result = newResult
		}
	}
	return &result
}

// --- Stage 3: Path Denylist Filtering ---

var defaultPathDenylist = []string{
	"~/.ssh/*",
	"~/.aws/*",
	"~/.gnupg/*",
	"~/.config/gcloud/*",
	"**/credentials",
	"**/credentials.json",
	"**/.env",
	"**/.env.*",
	"**/secrets.*",
	"**/id_rsa",
	"**/id_ed25519",
}

type PathDenylistStage struct {
	Denylist  []string
	Allowlist []string
}

func (s *PathDenylistStage) Name() string { return "path_denylist" }

func (s *PathDenylistStage) Process(ctx *RedactionContext) error {
	denied := false

	// Filter affected_files.
	if ctx.AffectedFiles != nil {
		var filtered []string
		for _, f := range *ctx.AffectedFiles {
			if s.isDenied(f) {
				denied = true
				continue
			}
			filtered = append(filtered, f)
		}
		*ctx.AffectedFiles = filtered
	}

	// Replace denied paths in text fields.
	ctx.Summary = s.redactPathsInText(ctx.Summary, &denied)
	ctx.Detail = s.redactPathsInText(ctx.Detail, &denied)

	if denied {
		addFlag(ctx.RedactionFlags, "path_denied")
	}
	return nil
}

func (s *PathDenylistStage) isDenied(path string) bool {
	// If allowlist is set, only allowed paths pass.
	if len(s.Allowlist) > 0 {
		for _, pattern := range s.Allowlist {
			if matchPath(pattern, path) {
				return false
			}
		}
		return true
	}
	// Otherwise, check denylist.
	for _, pattern := range s.Denylist {
		if matchPath(pattern, path) {
			return true
		}
	}
	return false
}

func (s *PathDenylistStage) redactPathsInText(text *string, denied *bool) *string {
	if text == nil {
		return nil
	}
	result := *text
	for _, pattern := range s.Denylist {
		// Extract the filename part for text matching.
		base := filepath.Base(pattern)
		if base == "*" || base == "" {
			continue
		}
		// Simple: replace occurrences of sensitive filenames.
		cleanBase := strings.TrimPrefix(base, "**/")
		if cleanBase != "" && strings.Contains(result, cleanBase) {
			result = strings.ReplaceAll(result, cleanBase, "[PATH_DENIED]")
			*denied = true
		}
	}
	return &result
}

func matchPath(pattern, path string) bool {
	// Handle ** prefix.
	if strings.HasPrefix(pattern, "**/") {
		base := strings.TrimPrefix(pattern, "**/")
		// Match against the filename or any path suffix.
		if matched, _ := filepath.Match(base, filepath.Base(path)); matched {
			return true
		}
		// Also try matching against the full path.
		if matched, _ := filepath.Match(base, path); matched {
			return true
		}
		return false
	}
	// Handle ~ expansion (best effort).
	if strings.HasPrefix(pattern, "~/") {
		// Match against the suffix after ~.
		suffix := strings.TrimPrefix(pattern, "~/")
		if matched, _ := filepath.Match(suffix, path); matched {
			return true
		}
		// Check if path contains the directory name.
		parts := strings.Split(suffix, "/")
		if len(parts) > 0 {
			if strings.Contains(path, parts[0]) {
				return true
			}
		}
		return false
	}
	matched, _ := filepath.Match(pattern, path)
	return matched
}

func mergeDenylist(custom []string) []string {
	if len(custom) == 0 {
		return defaultPathDenylist
	}
	merged := make([]string, 0, len(defaultPathDenylist)+len(custom))
	merged = append(merged, defaultPathDenylist...)
	merged = append(merged, custom...)
	return merged
}

// --- Stage 4: Content Size Truncation ---

type TruncationStage struct{}

func (s *TruncationStage) Name() string { return "truncation" }

func (s *TruncationStage) Process(ctx *RedactionContext) error {
	truncated := false
	ctx.Summary = truncateField(ctx.Summary, 2048, &truncated)
	ctx.Detail = truncateField(ctx.Detail, 8192, &truncated)

	// Truncate tags.
	if ctx.Tags != nil {
		tags := *ctx.Tags
		if len(tags) > 32 {
			tags = tags[:32]
			truncated = true
		}
		for i, tag := range tags {
			if len(tag) > 128 {
				tags[i] = tag[:128]
				truncated = true
			}
		}
		*ctx.Tags = tags
	}

	// Truncate affected_files.
	if ctx.AffectedFiles != nil && len(*ctx.AffectedFiles) > 256 {
		files := (*ctx.AffectedFiles)[:256]
		*ctx.AffectedFiles = files
		truncated = true
	}

	if truncated {
		addFlag(ctx.RedactionFlags, "content_truncated")
	}
	return nil
}

func truncateField(s *string, maxLen int, truncated *bool) *string {
	if s == nil {
		return nil
	}
	if len(*s) <= maxLen {
		return s
	}
	// Truncate at last word boundary before limit.
	cut := *s
	if maxLen < len(cut) {
		cut = cut[:maxLen]
	}
	// Find last space for word boundary.
	lastSpace := strings.LastIndex(cut, " ")
	if lastSpace > maxLen/2 {
		cut = cut[:lastSpace]
	}
	// Ensure we don't split a multi-byte UTF-8 character.
	for !utf8.ValidString(cut) && len(cut) > 0 {
		cut = cut[:len(cut)-1]
	}
	cut += " [TRUNCATED]"
	*truncated = true
	return &cut
}

// --- Stage 5: Flag Annotation ---

type FlagAnnotationStage struct{}

func (s *FlagAnnotationStage) Name() string { return "flag_annotation" }

func (s *FlagAnnotationStage) Process(ctx *RedactionContext) error {
	// Deduplicate flags.
	if ctx.RedactionFlags == nil {
		return nil
	}
	seen := make(map[string]bool)
	var deduped []string
	for _, f := range *ctx.RedactionFlags {
		if !seen[f] {
			seen[f] = true
			deduped = append(deduped, f)
		}
	}
	*ctx.RedactionFlags = deduped
	return nil
}

// --- Helpers ---

func addFlag(flags *[]string, flag string) {
	if flags == nil {
		return
	}
	*flags = append(*flags, flag)
}

func sanitizeUTF8(s *string) {
	if s == nil {
		return
	}
	if utf8.ValidString(*s) {
		return
	}
	// Replace invalid UTF-8 sequences with U+FFFD.
	var b strings.Builder
	b.Grow(len(*s))
	for i := 0; i < len(*s); {
		r, size := utf8.DecodeRuneInString((*s)[i:])
		if r == utf8.RuneError && size <= 1 {
			b.WriteRune('\uFFFD')
			i++
		} else {
			b.WriteRune(r)
			i += size
		}
	}
	result := b.String()
	*s = result
}
