package pageindex

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
)

// Chunk represents a single chunk of a file.
type Chunk struct {
	Content       string
	ContentHash   string
	LineStart     int
	LineEnd       int
	ChunkIndex    int
	SectionAnchor string
}

// ChunkFile splits a reader into line-aware chunks of at most maxChunkSize bytes.
// It never splits in the middle of a line. Files are streamed, never fully loaded.
func ChunkFile(r io.Reader, maxChunkSize int, lang string) ([]Chunk, error) {
	if maxChunkSize <= 0 {
		maxChunkSize = 32 * 1024 // 32 KiB default
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)

	var chunks []Chunk
	var currentLines []string
	var currentSize int
	lineNum := 0
	chunkStartLine := 1

	flush := func() {
		if len(currentLines) == 0 {
			return
		}
		content := strings.Join(currentLines, "\n")
		hash := sha256.Sum256([]byte(content))

		// Detect section anchor from the first few lines.
		anchorLines := currentLines
		if len(anchorLines) > 10 {
			anchorLines = anchorLines[:10]
		}
		anchor := DetectSectionAnchor(lang, anchorLines)
		if anchor == "" {
			anchor = fmt.Sprintf("L%d-L%d", chunkStartLine, lineNum)
		}

		chunks = append(chunks, Chunk{
			Content:       content,
			ContentHash:   fmt.Sprintf("sha256:%x", hash[:]),
			LineStart:     chunkStartLine,
			LineEnd:       lineNum,
			ChunkIndex:    len(chunks),
			SectionAnchor: anchor,
		})
		currentLines = nil
		currentSize = 0
		chunkStartLine = lineNum + 1
	}

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		lineSize := len(line) + 1 // +1 for newline

		if currentSize+lineSize > maxChunkSize && len(currentLines) > 0 {
			flush()
		}

		currentLines = append(currentLines, line)
		currentSize += lineSize
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	flush()
	return chunks, nil
}

// ContentHash computes sha256 hash of content.
func ContentHash(content []byte) string {
	h := sha256.Sum256(content)
	return fmt.Sprintf("sha256:%x", h[:])
}
