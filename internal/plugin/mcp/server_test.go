package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"GoClaudeMem/internal/engine"
	"GoClaudeMem/internal/plugin/hooks"
)

func newTestServer() (*Server, *bytes.Buffer) {
	memEngine := &engine.StubMemoryEngine{}
	idxEngine := &engine.StubIndexEngine{}
	pgEngine := &engine.StubPageIndexEngine{}
	adapter := NewAdapter(memEngine, idxEngine, pgEngine)
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	hookHandler := hooks.NewHandler(memEngine, logger)
	server := NewServer(adapter, hookHandler, logger)
	output := &bytes.Buffer{}
	return server, output
}

func sendAndReceive(t *testing.T, server *Server, output *bytes.Buffer, req JSONRPCRequest) JSONRPCResponse {
	t.Helper()
	reqBytes, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	reqBytes = append(reqBytes, '\n')

	input := bytes.NewReader(reqBytes)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_ = server.Serve(ctx, input, output)

	// Wait briefly for async goroutine to write response.
	time.Sleep(50 * time.Millisecond)

	var resp JSONRPCResponse
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) == 0 {
		t.Fatal("no response received")
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &resp); err != nil {
		t.Fatalf("failed to parse response: %v\nraw: %s", err, output.String())
	}
	return resp
}

func TestServer_Initialize(t *testing.T) {
	server, output := newTestServer()
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
	})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
	if resp.ID != float64(1) {
		t.Errorf("id = %v, want 1", resp.ID)
	}

	var result struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if result.ProtocolVersion != "2024-11-05" {
		t.Errorf("protocolVersion = %q", result.ProtocolVersion)
	}
	if result.ServerInfo.Name != "goclaudemem" {
		t.Errorf("serverInfo.name = %q", result.ServerInfo.Name)
	}
}

func TestServer_ToolsList(t *testing.T) {
	server, output := newTestServer()
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}

	var result struct {
		Tools []ToolDefinition `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 16 {
		t.Errorf("expected 16 tools, got %d", len(result.Tools))
	}
}

func TestServer_ToolsCall_MemoryStatus(t *testing.T) {
	server, output := newTestServer()
	callParams, _ := json.Marshal(map[string]interface{}{
		"name":      "memory.status",
		"arguments": map[string]interface{}{},
	})
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params:  callParams,
	})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}

	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content item, got %d", len(result.Content))
	}
	if result.Content[0].Type != "text" {
		t.Errorf("content type = %q, want text", result.Content[0].Type)
	}
}

func TestServer_ToolsCall_UnknownTool(t *testing.T) {
	server, output := newTestServer()
	callParams, _ := json.Marshal(map[string]interface{}{
		"name":      "unknown.tool",
		"arguments": map[string]interface{}{},
	})
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      4,
		Method:  "tools/call",
		Params:  callParams,
	})

	if resp.Error == nil {
		t.Fatal("expected error for unknown tool")
	}
	if resp.Error.Code != -32601 {
		t.Errorf("error code = %d, want -32601", resp.Error.Code)
	}
}

func TestServer_Ping(t *testing.T) {
	server, output := newTestServer()
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      5,
		Method:  "ping",
	})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %v", resp.Error)
	}
}

func TestServer_UnknownMethod(t *testing.T) {
	server, output := newTestServer()
	resp := sendAndReceive(t, server, output, JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      6,
		Method:  "nonexistent",
	})

	if resp.Error == nil {
		t.Fatal("expected error for unknown method")
	}
	if resp.Error.Code != -32601 {
		t.Errorf("error code = %d, want -32601", resp.Error.Code)
	}
}
