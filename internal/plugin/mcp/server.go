package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"GoClaudeMem/internal/domain"
	"GoClaudeMem/internal/plugin/hooks"
)

// JSONRPCRequest is a JSON-RPC 2.0 request.
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JSONRPCResponse is a JSON-RPC 2.0 response.
type JSONRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCError is a JSON-RPC 2.0 error object.
type JSONRPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// ServerInfo describes this MCP server.
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Server is the MCP JSON-RPC server that communicates over stdio.
type Server struct {
	adapter     *Adapter
	hookHandler *hooks.Handler
	logger      *slog.Logger
	info        ServerInfo
	tools       []ToolDefinition

	writeMu sync.Mutex
	writer  io.Writer
}

// NewServer creates an MCP server.
func NewServer(adapter *Adapter, hookHandler *hooks.Handler, logger *slog.Logger) *Server {
	return &Server{
		adapter:     adapter,
		hookHandler: hookHandler,
		logger:      logger,
		info: ServerInfo{
			Name:    "goclaudemem",
			Version: "0.1.0",
		},
		tools: AllToolDefinitions(),
	}
}

// Serve reads JSON-RPC requests from reader and writes responses to writer.
// It blocks until the reader is closed (stdin EOF) or the context is cancelled.
func (s *Server) Serve(ctx context.Context, reader io.Reader, writer io.Writer) error {
	s.writer = writer
	scanner := bufio.NewScanner(reader)
	// MCP uses newline-delimited JSON.
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var req JSONRPCRequest
		if err := json.Unmarshal(line, &req); err != nil {
			s.logger.Warn("failed to parse JSON-RPC request", "error", err)
			s.sendError(nil, domain.CodeInvalidRequest, "parse error", nil)
			continue
		}

		go s.handleRequest(ctx, &req)
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scanner error: %w", err)
	}

	// stdin closed — clean shutdown per spec.
	return nil
}

func (s *Server) handleRequest(ctx context.Context, req *JSONRPCRequest) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("panic handling request", "method", req.Method, "recover", r)
			s.sendError(req.ID, domain.CodeInternalError, "internal error", nil)
		}
	}()

	switch req.Method {
	case "initialize":
		s.handleInitialize(req)
	case "initialized":
		// Notification, no response needed.
	case "tools/list":
		s.handleToolsList(req)
	case "tools/call":
		s.handleToolsCall(ctx, req)
	case "notifications/hook":
		s.handleHookNotification(ctx, req)
	case "ping":
		s.handlePing(req)
	default:
		s.sendError(req.ID, domain.CodeMethodNotFound, fmt.Sprintf("unknown method: %s", req.Method), nil)
	}
}

func (s *Server) handleInitialize(req *JSONRPCRequest) {
	type initCaps struct {
		Tools *struct{} `json:"tools,omitempty"`
	}
	type initResult struct {
		ProtocolVersion string     `json:"protocolVersion"`
		Capabilities    initCaps   `json:"capabilities"`
		ServerInfo      ServerInfo `json:"serverInfo"`
	}

	result := initResult{
		ProtocolVersion: "2024-11-05",
		Capabilities:    initCaps{Tools: &struct{}{}},
		ServerInfo:      s.info,
	}
	s.sendResult(req.ID, result)
}

func (s *Server) handleToolsList(req *JSONRPCRequest) {
	type toolsListResult struct {
		Tools []ToolDefinition `json:"tools"`
	}
	s.sendResult(req.ID, toolsListResult{Tools: s.tools})
}

func (s *Server) handleToolsCall(ctx context.Context, req *JSONRPCRequest) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.sendError(req.ID, domain.CodeInvalidParams, "invalid tool call params", nil)
		return
	}

	result, err := s.adapter.Dispatch(ctx, params.Name, params.Arguments)
	if err != nil {
		if de, ok := err.(*domain.DomainError); ok {
			s.sendError(req.ID, de.Code, de.Message, nil)
		} else {
			s.sendError(req.ID, domain.CodeInternalError, err.Error(), nil)
		}
		return
	}

	// Wrap result in MCP content format.
	type textContent struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	type callResult struct {
		Content []textContent `json:"content"`
	}
	s.sendResult(req.ID, callResult{
		Content: []textContent{{Type: "text", Text: string(result)}},
	})
}

func (s *Server) handleHookNotification(ctx context.Context, req *JSONRPCRequest) {
	var params struct {
		HookType string          `json:"hook_type"`
		Payload  json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.logger.Warn("failed to parse hook notification", "error", err)
		return
	}
	// Hooks are non-blocking — fire and forget.
	s.hookHandler.HandleRaw(ctx, params.HookType, params.Payload)
}

func (s *Server) handlePing(req *JSONRPCRequest) {
	s.sendResult(req.ID, struct{}{})
}

func (s *Server) sendResult(id interface{}, result interface{}) {
	data, err := json.Marshal(result)
	if err != nil {
		s.logger.Error("failed to marshal result", "error", err)
		return
	}
	s.send(JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  data,
	})
}

func (s *Server) sendError(id interface{}, code int, message string, data json.RawMessage) {
	s.send(JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &JSONRPCError{Code: code, Message: message, Data: data},
	})
}

func (s *Server) send(resp JSONRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		s.logger.Error("failed to marshal response", "error", err)
		return
	}
	data = append(data, '\n')

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.writer.Write(data); err != nil {
		s.logger.Error("failed to write response", "error", err)
	}
}
