package mcp

// ToolDefinition describes an MCP tool's name, description, and input schema.
type ToolDefinition struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

// InputSchema is a JSON Schema object for tool input validation.
type InputSchema struct {
	Type       string                    `json:"type"`
	Properties map[string]PropertySchema `json:"properties"`
	Required   []string                  `json:"required,omitempty"`
}

// PropertySchema describes a single property in a JSON Schema.
type PropertySchema struct {
	Type        string                    `json:"type"`
	Description string                    `json:"description,omitempty"`
	MinLength   *int                      `json:"minLength,omitempty"`
	MaxLength   *int                      `json:"maxLength,omitempty"`
	Minimum     *int                      `json:"minimum,omitempty"`
	Maximum     *int                      `json:"maximum,omitempty"`
	Default     interface{}               `json:"default,omitempty"`
	Enum        []string                  `json:"enum,omitempty"`
	Items       *PropertySchema           `json:"items,omitempty"`
	Properties  map[string]PropertySchema `json:"properties,omitempty"`
	AdditionalProperties interface{}      `json:"additionalProperties,omitempty"`
}

func intPtr(v int) *int { return &v }

// AllToolDefinitions returns the full set of MCP tool definitions.
func AllToolDefinitions() []ToolDefinition {
	return append(
		append(memoryToolDefs(), indexToolDefs()...),
		pageIndexToolDefs()...,
	)
}

func memoryToolDefs() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "memory.search",
			Description: "Search observations by text query with FTS5.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"query":      {Type: "string", MinLength: intPtr(1), MaxLength: intPtr(512), Description: "FTS5 search query."},
					"limit":      {Type: "integer", Minimum: intPtr(1), Maximum: intPtr(50), Default: 10},
					"cursor":     {Type: "string", Default: ""},
					"session_id": {Type: "string", Default: "", Description: "Filter to a specific session."},
					"from_ts":    {Type: "integer", Default: 0, Description: "Unix ms lower bound (inclusive)."},
					"to_ts":      {Type: "integer", Default: 0, Description: "Unix ms upper bound (inclusive). 0 = unbounded."},
					"hook_types": {Type: "array", Items: &PropertySchema{Type: "string"}, Default: []string{}, Description: "Filter by hook type."},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "memory.timeline",
			Description: "Retrieve observations in chronological order around a time window.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"anchor_ids": {Type: "array", Items: &PropertySchema{Type: "string"}, Default: []string{}, Description: "Expand timeline around these observation IDs."},
					"window":     {Type: "string", Enum: []string{"1h", "4h", "1d", "7d", "30d"}, Default: "1h"},
					"limit":      {Type: "integer", Minimum: intPtr(1), Maximum: intPtr(100), Default: 20},
					"cursor":     {Type: "string", Default: ""},
					"session_id": {Type: "string", Default: ""},
				},
			},
		},
		{
			Name:        "memory.get",
			Description: "Retrieve full detail for a single observation.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"observation_id": {Type: "string", MinLength: intPtr(1)},
				},
				Required: []string{"observation_id"},
			},
		},
		{
			Name:        "memory.forget",
			Description: "Tombstone an observation, excluding it from future searches.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"observation_id": {Type: "string", MinLength: intPtr(1)},
				},
				Required: []string{"observation_id"},
			},
		},
		{
			Name:        "memory.status",
			Description: "Report memory subsystem health and statistics.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]PropertySchema{},
			},
		},
	}
}

func indexToolDefs() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "index.list",
			Description: "List all registered index types and their current state.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]PropertySchema{},
			},
		},
		{
			Name:        "index.status",
			Description: "Detailed status for a specific index.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
				},
				Required: []string{"index_name"},
			},
		},
		{
			Name:        "index.build",
			Description: "Trigger a build for a specific index.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
					"mode":       {Type: "string", Enum: []string{"full", "incremental", "validate"}, Default: "incremental"},
					"scope": {
						Type: "object",
						Properties: map[string]PropertySchema{
							"paths":      {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Restrict build to these paths."},
							"extensions": {Type: "array", Items: &PropertySchema{Type: "string"}, Description: "Restrict to file extensions."},
						},
					},
				},
				Required: []string{"index_name"},
			},
		},
		{
			Name:        "index.query",
			Description: "Query an index with index-specific query syntax.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
					"query":      {Type: "string", MinLength: intPtr(1), MaxLength: intPtr(512)},
					"limit":      {Type: "integer", Minimum: intPtr(1), Maximum: intPtr(50), Default: 10},
					"cursor":     {Type: "string", Default: ""},
					"filters":    {Type: "object", AdditionalProperties: PropertySchema{Type: "string"}, Default: map[string]string{}, Description: "Index-specific key-value filters."},
				},
				Required: []string{"index_name", "query"},
			},
		},
		{
			Name:        "index.get",
			Description: "Retrieve a specific item from an index by ID.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
					"id":         {Type: "string", MinLength: intPtr(1)},
					"chunk":      {Type: "integer", Minimum: intPtr(0), Default: 0, Description: "Chunk number for large items."},
				},
				Required: []string{"index_name", "id"},
			},
		},
		{
			Name:        "index.compact",
			Description: "Run bounded compaction on an index.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
				},
				Required: []string{"index_name"},
			},
		},
		{
			Name:        "index.purge",
			Description: "Delete all data for a specific index.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"index_name": {Type: "string", MinLength: intPtr(1)},
				},
				Required: []string{"index_name"},
			},
		},
	}
}

func pageIndexToolDefs() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "pageindex.build",
			Description: "Trigger a PageIndex build (incremental by default).",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"mode": {Type: "string", Enum: []string{"full", "incremental"}, Default: "incremental"},
				},
			},
		},
		{
			Name:        "pageindex.search",
			Description: "Search the PageIndex.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"query":       {Type: "string", MinLength: intPtr(1), MaxLength: intPtr(512)},
					"limit":       {Type: "integer", Minimum: intPtr(1), Maximum: intPtr(50), Default: 10},
					"cursor":      {Type: "string", Default: ""},
					"path_prefix": {Type: "string", Default: "", Description: "Filter results to paths starting with this prefix."},
					"extensions":  {Type: "array", Items: &PropertySchema{Type: "string"}, Default: []string{}, Description: "Filter by file extension."},
				},
				Required: []string{"query"},
			},
		},
		{
			Name:        "pageindex.getPage",
			Description: "Retrieve full page content by ID.",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]PropertySchema{
					"page_id": {Type: "string", MinLength: intPtr(1)},
					"chunk":   {Type: "integer", Minimum: intPtr(0), Default: 0},
				},
				Required: []string{"page_id"},
			},
		},
		{
			Name:        "pageindex.status",
			Description: "Report PageIndex status.",
			InputSchema: InputSchema{
				Type:       "object",
				Properties: map[string]PropertySchema{},
			},
		},
	}
}
