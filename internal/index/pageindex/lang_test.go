package pageindex

import (
	"testing"
)

func TestDetectLanguage(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"main.go", "go"},
		{"script.py", "python"},
		{"app.js", "javascript"},
		{"component.tsx", "tsx"},
		{"README.md", "markdown"},
		{"query.sql", "sql"},
		{"config.yaml", "yaml"},
		{"config.yml", "yaml"},
		{"data.json", "json"},
		{"style.css", "css"},
		{"index.html", "html"},
		{"lib.rs", "rust"},
		{"Main.java", "java"},
		{"app.rb", "ruby"},
		{"deploy.sh", "shell"},
		{"config.toml", "toml"},
		{"Dockerfile", "dockerfile"},
		{"Dockerfile.prod", "dockerfile"},
		{"Makefile", "makefile"},
		{"unknown.xyz", "text"},
		{"noext", "text"},
	}
	for _, tt := range tests {
		got := DetectLanguage(tt.path)
		if got != tt.want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestDetectSectionAnchor_Go(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"func main() {"}, "func main"},
		{[]string{"func (s *Server) handleRequest(ctx context.Context) {"}, "func handleRequest"},
		{[]string{"package main"}, ""},
		{[]string{"// comment", "func Helper() {"}, "func Helper"},
	}
	for _, tt := range tests {
		got := DetectSectionAnchor("go", tt.lines)
		if got != tt.want {
			t.Errorf("DetectSectionAnchor(go, %v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestDetectSectionAnchor_Python(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"def process(data):"}, "def process"},
		{[]string{"class MyClass:"}, "class MyClass"},
		{[]string{"# comment", "def helper():"}, "def helper"},
		{[]string{"x = 1"}, ""},
	}
	for _, tt := range tests {
		got := DetectSectionAnchor("python", tt.lines)
		if got != tt.want {
			t.Errorf("DetectSectionAnchor(python, %v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestDetectSectionAnchor_Markdown(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"# Main Title"}, "Main Title"},
		{[]string{"## Sub Section"}, "Sub Section"},
		{[]string{"### Deep"}, "Deep"},
		{[]string{"plain text"}, ""},
	}
	for _, tt := range tests {
		got := DetectSectionAnchor("markdown", tt.lines)
		if got != tt.want {
			t.Errorf("DetectSectionAnchor(markdown, %v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestDetectSectionAnchor_JS(t *testing.T) {
	tests := []struct {
		lines []string
		want  string
	}{
		{[]string{"function handleClick() {"}, "function handleClick"},
		{[]string{"export function getData() {"}, "export function getData"},
		{[]string{"class Component {"}, "class Component"},
		{[]string{"async function fetchData() {"}, "async function fetchData"},
		{[]string{"const x = 1"}, ""},
	}
	for _, tt := range tests {
		got := DetectSectionAnchor("javascript", tt.lines)
		if got != tt.want {
			t.Errorf("DetectSectionAnchor(js, %v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestDetectSectionAnchor_UnknownLang(t *testing.T) {
	got := DetectSectionAnchor("text", []string{"some text"})
	if got != "" {
		t.Errorf("expected empty anchor for unknown lang, got %q", got)
	}
}
