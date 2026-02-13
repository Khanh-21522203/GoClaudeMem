package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"GoClaudeMem/internal/plugin/mcp"
)

// Dispatcher translates parsed slash commands into MCP adapter calls.
type Dispatcher struct {
	adapter *mcp.Adapter
}

// NewDispatcher creates a command dispatcher.
func NewDispatcher(adapter *mcp.Adapter) *Dispatcher {
	return &Dispatcher{adapter: adapter}
}

// Execute parses and dispatches a raw slash command string.
func (d *Dispatcher) Execute(ctx context.Context, raw string) (json.RawMessage, error) {
	cmd, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	return d.Dispatch(ctx, cmd)
}

// Dispatch routes a parsed Command to the appropriate MCP tool.
func (d *Dispatcher) Dispatch(ctx context.Context, cmd *Command) (json.RawMessage, error) {
	toolName, params, err := d.translate(cmd)
	if err != nil {
		return nil, err
	}

	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal params: %w", err)
	}

	return d.adapter.Dispatch(ctx, toolName, rawParams)
}

// translate converts a Command into a tool name and parameter map.
func (d *Dispatcher) translate(cmd *Command) (string, map[string]interface{}, error) {
	switch cmd.Group {
	case "mem":
		return d.translateMem(cmd)
	case "index":
		return d.translateIndex(cmd)
	case "pageindex":
		return d.translatePageIndex(cmd)
	default:
		return "", nil, fmt.Errorf("unknown command group: %s", cmd.Group)
	}
}

func (d *Dispatcher) translateMem(cmd *Command) (string, map[string]interface{}, error) {
	params := make(map[string]interface{})

	switch cmd.Subcommand {
	case "search":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/mem search requires a query argument")
		}
		params["query"] = cmd.Args[0]
		applyIntFlag(params, cmd.Flags, "limit", "limit")
		applyStringFlag(params, cmd.Flags, "session", "session_id")
		applyStringFlag(params, cmd.Flags, "from", "from_ts")
		applyStringFlag(params, cmd.Flags, "to", "to_ts")
		return "memory.search", params, nil

	case "recall":
		if len(cmd.Args) > 0 {
			params["window"] = cmd.Args[0]
		}
		applyIntFlag(params, cmd.Flags, "limit", "limit")
		return "memory.timeline", params, nil

	case "forget":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/mem forget requires an observation ID")
		}
		params["observation_id"] = cmd.Args[0]
		return "memory.forget", params, nil

	case "status":
		return "memory.status", params, nil

	case "purge":
		if cmd.Flags["project"] != "true" {
			return "", nil, fmt.Errorf("/mem purge requires --project flag as safety guard")
		}
		return "memory.status", params, nil

	default:
		return "", nil, fmt.Errorf("unknown mem subcommand: %s", cmd.Subcommand)
	}
}

func (d *Dispatcher) translateIndex(cmd *Command) (string, map[string]interface{}, error) {
	params := make(map[string]interface{})

	switch cmd.Subcommand {
	case "list":
		return "index.list", params, nil

	case "status":
		if len(cmd.Args) > 0 {
			params["index_name"] = cmd.Args[0]
		}
		return "index.status", params, nil

	case "build":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/index build requires an index name")
		}
		params["index_name"] = cmd.Args[0]
		if cmd.Flags["full"] == "true" {
			params["mode"] = "full"
		} else {
			params["mode"] = "incremental"
		}
		return "index.build", params, nil

	case "query":
		if len(cmd.Args) < 2 {
			return "", nil, fmt.Errorf("/index query requires <indexName> <query>")
		}
		params["index_name"] = cmd.Args[0]
		params["query"] = cmd.Args[1]
		applyIntFlag(params, cmd.Flags, "limit", "limit")
		applyStringFlag(params, cmd.Flags, "cursor", "cursor")
		applyStringFlag(params, cmd.Flags, "filter", "filters")
		return "index.query", params, nil

	case "get":
		if len(cmd.Args) < 2 {
			return "", nil, fmt.Errorf("/index get requires <indexName> <id>")
		}
		params["index_name"] = cmd.Args[0]
		params["id"] = cmd.Args[1]
		return "index.get", params, nil

	case "compact":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/index compact requires an index name")
		}
		params["index_name"] = cmd.Args[0]
		return "index.compact", params, nil

	case "purge":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/index purge requires an index name")
		}
		params["index_name"] = cmd.Args[0]
		return "index.purge", params, nil

	default:
		return "", nil, fmt.Errorf("unknown index subcommand: %s", cmd.Subcommand)
	}
}

func (d *Dispatcher) translatePageIndex(cmd *Command) (string, map[string]interface{}, error) {
	params := make(map[string]interface{})

	switch cmd.Subcommand {
	case "build":
		params["mode"] = "incremental"
		if cmd.Flags["full"] == "true" {
			params["mode"] = "full"
		}
		return "pageindex.build", params, nil

	case "search":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/pageindex search requires a query")
		}
		params["query"] = cmd.Args[0]
		applyStringFlag(params, cmd.Flags, "path", "path_prefix")
		applyStringFlag(params, cmd.Flags, "ext", "extensions")
		applyIntFlag(params, cmd.Flags, "limit", "limit")
		return "pageindex.search", params, nil

	case "open":
		if len(cmd.Args) < 1 {
			return "", nil, fmt.Errorf("/pageindex open requires a page ID")
		}
		params["page_id"] = cmd.Args[0]
		return "pageindex.getPage", params, nil

	case "status":
		return "pageindex.status", params, nil

	default:
		return "", nil, fmt.Errorf("unknown pageindex subcommand: %s", cmd.Subcommand)
	}
}

func applyStringFlag(params map[string]interface{}, flags map[string]string, flagName, paramName string) {
	if v, ok := flags[flagName]; ok {
		params[paramName] = v
	}
}

func applyIntFlag(params map[string]interface{}, flags map[string]string, flagName, paramName string) {
	if v, ok := flags[flagName]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			params[paramName] = n
		}
	}
}
