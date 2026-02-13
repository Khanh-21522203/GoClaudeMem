package pageindex

import (
	"path/filepath"
	"regexp"
	"strings"
)

// extToLang maps file extensions to language identifiers.
var extToLang = map[string]string{
	".go":   "go",
	".py":   "python",
	".js":   "javascript",
	".ts":   "typescript",
	".jsx":  "jsx",
	".tsx":  "tsx",
	".rs":   "rust",
	".java": "java",
	".rb":   "ruby",
	".md":   "markdown",
	".sql":  "sql",
	".sh":   "shell",
	".bash": "shell",
	".zsh":  "shell",
	".yaml": "yaml",
	".yml":  "yaml",
	".json": "json",
	".toml": "toml",
	".xml":  "xml",
	".html": "html",
	".css":  "css",
	".c":    "c",
	".h":    "c",
	".cpp":  "cpp",
	".hpp":  "cpp",
	".cs":   "csharp",
	".php":  "php",
	".swift": "swift",
	".kt":   "kotlin",
	".scala": "scala",
	".r":    "r",
	".lua":  "lua",
	".vim":  "vim",
	".tf":   "terraform",
	".proto": "protobuf",
	".graphql": "graphql",
	".dockerfile": "dockerfile",
}

// DetectLanguage returns the language for a file path based on extension.
func DetectLanguage(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if lang, ok := extToLang[ext]; ok {
		return lang
	}
	base := strings.ToLower(filepath.Base(filePath))
	if base == "dockerfile" || strings.HasPrefix(base, "dockerfile.") {
		return "dockerfile"
	}
	if base == "makefile" || base == "gnumakefile" {
		return "makefile"
	}
	return "text"
}

// Section anchor regex patterns per language.
var (
	goFuncRe     = regexp.MustCompile(`^func\s+(\(.*?\)\s+)?(\w+)\s*\(`)
	pyDefRe      = regexp.MustCompile(`^(?:def|class)\s+(\w+)`)
	jsFuncRe     = regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?(?:function|class)\s+(\w+)`)
	mdHeadingRe  = regexp.MustCompile(`^(#{1,6})\s+(.+)`)
)

// DetectSectionAnchor attempts to find a meaningful section anchor from a chunk's first lines.
func DetectSectionAnchor(lang string, lines []string) string {
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch lang {
		case "go":
			if m := goFuncRe.FindStringSubmatch(trimmed); m != nil {
				return "func " + m[2]
			}
		case "python":
			if m := pyDefRe.FindStringSubmatch(trimmed); m != nil {
				return m[0]
			}
		case "javascript", "typescript", "jsx", "tsx":
			if m := jsFuncRe.FindStringSubmatch(trimmed); m != nil {
				return m[0]
			}
		case "markdown":
			if m := mdHeadingRe.FindStringSubmatch(trimmed); m != nil {
				return m[2]
			}
		}
	}
	return ""
}
