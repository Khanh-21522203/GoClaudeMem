package domain

// Page represents a single indexed page (a file section/chunk).
type Page struct {
	PageID        string            `json:"page_id"`
	FilePath      string            `json:"file_path"`
	SectionAnchor string            `json:"section_anchor"`
	Content       string            `json:"content"`
	ContentHash   string            `json:"content_hash"`
	Chunk         int               `json:"chunk"`
	TotalChunks   int               `json:"total_chunks"`
	Metadata      PageMetadata      `json:"metadata"`
}

// PageMetadata holds file-level metadata for a page.
type PageMetadata struct {
	Language     string `json:"language"`
	SizeBytes    int64  `json:"size_bytes"`
	LastModified int64  `json:"last_modified"`
	LineStart    int    `json:"line_start"`
	LineEnd      int    `json:"line_end"`
}

// PageSearchResult is a single result from a PageIndex search.
type PageSearchResult struct {
	PageID        string `json:"page_id"`
	FilePath      string `json:"file_path"`
	SectionAnchor string `json:"section_anchor"`
	Snippet       string `json:"snippet"`
	Score         float64 `json:"score"`
	ContentHash   string `json:"content_hash"`
	LastModified  int64  `json:"last_modified"`
}
