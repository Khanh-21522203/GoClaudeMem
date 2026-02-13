package pageindex

import (
	"strings"
	"testing"
)

func TestChunkFile_SingleChunk(t *testing.T) {
	content := "line 1\nline 2\nline 3\n"
	chunks, err := ChunkFile(strings.NewReader(content), 1024, "text")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].LineStart != 1 {
		t.Errorf("LineStart = %d", chunks[0].LineStart)
	}
	if chunks[0].LineEnd != 3 {
		t.Errorf("LineEnd = %d", chunks[0].LineEnd)
	}
	if chunks[0].ChunkIndex != 0 {
		t.Errorf("ChunkIndex = %d", chunks[0].ChunkIndex)
	}
}

func TestChunkFile_MultipleChunks(t *testing.T) {
	// Create content that exceeds chunk size.
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, strings.Repeat("x", 100))
	}
	content := strings.Join(lines, "\n")

	chunks, err := ChunkFile(strings.NewReader(content), 500, "text")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}

	// Verify chunks are contiguous.
	for i := 1; i < len(chunks); i++ {
		if chunks[i].LineStart != chunks[i-1].LineEnd+1 {
			t.Errorf("chunk %d starts at %d, but chunk %d ended at %d",
				i, chunks[i].LineStart, i-1, chunks[i-1].LineEnd)
		}
	}

	// Verify chunk indices.
	for i, c := range chunks {
		if c.ChunkIndex != i {
			t.Errorf("chunk %d has ChunkIndex %d", i, c.ChunkIndex)
		}
	}
}

func TestChunkFile_EmptyContent(t *testing.T) {
	chunks, err := ChunkFile(strings.NewReader(""), 1024, "text")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 0 {
		t.Errorf("expected 0 chunks for empty content, got %d", len(chunks))
	}
}

func TestChunkFile_GoSectionAnchor(t *testing.T) {
	content := `package main

func HelloWorld() {
	fmt.Println("hello")
}
`
	chunks, err := ChunkFile(strings.NewReader(content), 32*1024, "go")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	// Should detect "func HelloWorld" as anchor.
	if !strings.Contains(chunks[0].SectionAnchor, "HelloWorld") {
		t.Errorf("SectionAnchor = %q, expected to contain HelloWorld", chunks[0].SectionAnchor)
	}
}

func TestChunkFile_MarkdownSectionAnchor(t *testing.T) {
	content := `# Main Heading

Some content here.
`
	chunks, err := ChunkFile(strings.NewReader(content), 32*1024, "markdown")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].SectionAnchor != "Main Heading" {
		t.Errorf("SectionAnchor = %q", chunks[0].SectionAnchor)
	}
}

func TestChunkFile_PythonSectionAnchor(t *testing.T) {
	content := `def process_data(data):
    return data
`
	chunks, err := ChunkFile(strings.NewReader(content), 32*1024, "python")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(chunks))
	}
	if !strings.Contains(chunks[0].SectionAnchor, "process_data") {
		t.Errorf("SectionAnchor = %q", chunks[0].SectionAnchor)
	}
}

func TestChunkFile_ContentHash(t *testing.T) {
	content := "hello world\n"
	chunks, err := ChunkFile(strings.NewReader(content), 1024, "text")
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 {
		t.Fatal("expected 1 chunk")
	}
	if !strings.HasPrefix(chunks[0].ContentHash, "sha256:") {
		t.Errorf("ContentHash = %q, expected sha256: prefix", chunks[0].ContentHash)
	}
}

func TestContentHash(t *testing.T) {
	h := ContentHash([]byte("test"))
	if !strings.HasPrefix(h, "sha256:") {
		t.Errorf("hash = %q", h)
	}
	// Same input should produce same hash.
	h2 := ContentHash([]byte("test"))
	if h != h2 {
		t.Error("hash not deterministic")
	}
}
