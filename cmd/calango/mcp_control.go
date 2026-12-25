package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Control MCP server (#219): exposes a limited, read-only by default view of
// the Calango daemon over stdio. It calls the same HTTP API as the CLI (no
// second gateway, scheduler or agent engine). Dispatch is opt-in through
// CALANGO_MCP_ALLOW_SEND=1 and stopping through CALANGO_MCP_ALLOW_CONTROL=1;
// approval of actions, grants, vault and node lifecycle are never exposed.
func newControlServer(client *apiClient, allowSend, allowControl bool) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "calango-control", Version: "1"}, nil)

	srv.AddTool(&mcp.Tool{
		Name:        "list_agents",
		Description: "List the Calango agents (id, name, role, limit, paused). Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
	}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		raw, _, err := client.do(ctx, http.MethodGet, "/v1/agents", nil, nil)
		if err != nil {
			return mcpError(err), nil
		}
		return textResult(string(raw)), nil
	})

	srv.AddTool(&mcp.Tool{
		Name:        "list_conversations",
		Description: "List the owner's conversations with pinned/archived state and unread count. q searches by title or agent name. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"q": map[string]any{"type": "string", "description": "Search text (max 200 chars)."},
			},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			Q string `json:"q"`
		}
		if len(req.Params.Arguments) > 0 {
			if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
				return mcpError(errText("list_conversations expects an object with optional q")), nil
			}
		}
		path := "/v1/conversations"
		if in.Q != "" {
			path += "?q=" + url.QueryEscape(in.Q)
		}
		raw, _, err := client.do(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			return mcpError(err), nil
		}
		return textResult(string(raw)), nil
	})

	srv.AddTool(&mcp.Tool{
		Name:        "get_run",
		Description: "Read the status of a run by id. Read-only; returns the run's status (queued, running, done, failed, stopped, waiting_approval).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"run_id": map[string]any{"type": "string"}},
			"required":   []string{"run_id"},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			RunID string `json:"run_id"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil || in.RunID == "" {
			return mcpError(errText("get_run needs a run_id")), nil
		}
		raw, _, err := client.do(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(in.RunID), nil, nil)
		if err != nil {
			return mcpError(err), nil
		}
		return textResult(string(raw)), nil
	})

	srv.AddTool(&mcp.Tool{
		Name:        "wait_run",
		Description: "Wait for a run up to timeout_seconds (max 120). Returns the run status; if it is waiting_approval the result carries needs_user=true. Never approves anything.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"run_id":          map[string]any{"type": "string"},
				"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 120},
			},
			"required": []string{"run_id"},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in struct {
			RunID          string `json:"run_id"`
			TimeoutSeconds int    `json:"timeout_seconds"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil || in.RunID == "" {
			return mcpError(errText("wait_run needs a run_id")), nil
		}
		timeout := time.Duration(in.TimeoutSeconds) * time.Second
		if in.TimeoutSeconds <= 0 {
			timeout = 30 * time.Second
		}
		if timeout > 120*time.Second {
			timeout = 120 * time.Second
		}
		r, code := client.waitRun(ctx, in.RunID, timeout)
		out := map[string]any{"run_id": in.RunID, "status": r.Status}
		if r.ErrorCode != "" {
			out["error_code"] = r.ErrorCode
		}
		switch code {
		case exitError:
			return mcpError(errText("could not read the run")), nil
		case exitNeedsUser:
			// A person must decide. The MCP caller learns it needs the user; nothing is approved.
			out["needs_user"] = true
			out["message"] = "the run is waiting for a person to decide an approval; MCP cannot approve"
		case exitTimeout:
			out["timeout"] = true
		}
		raw, _ := json.Marshal(out)
		return textResult(string(raw)), nil
	})

	// conversationOf remembers the DM opened for a key, so repeating the call does not open
	// another one. The daemon binds the key to the first conversation.
	var conversationsMu sync.Mutex
	conversationOf := map[string]string{}

	// Opt-in dispatch: send a message to an agent. Requires CALANGO_MCP_ALLOW_SEND=1.
	srv.AddTool(&mcp.Tool{
		Name:        "send_message",
		Description: "Send a message to an agent, creating a DM when conversation_id is absent. Disabled unless the daemon operator sets CALANGO_MCP_ALLOW_SEND=1. Requires idempotency_key. Writes still go through the normal approval policy; this tool can never approve.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false},
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent_id":        map[string]any{"type": "string"},
				"conversation_id": map[string]any{"type": "string"},
				"text":            map[string]any{"type": "string"},
				"idempotency_key": map[string]any{"type": "string", "description": "Required. Repeating it returns the same message and run. After this MCP process restarts, also pass the conversation_id of the first answer."},
			},
			"required": []string{"text", "idempotency_key"},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !allowSend {
			return mcpError(errText("send_message is disabled; set CALANGO_MCP_ALLOW_SEND=1 on the MCP process to opt in")), nil
		}
		var in struct {
			AgentID        string `json:"agent_id"`
			ConversationID string `json:"conversation_id"`
			Text           string `json:"text"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil || in.Text == "" || in.IdempotencyKey == "" {
			return mcpError(errText("send_message needs text and idempotency_key")), nil
		}
		convID := in.ConversationID
		if convID == "" {
			if in.AgentID == "" {
				return mcpError(errText("send_message needs agent_id or conversation_id")), nil
			}
			conversationsMu.Lock()
			defer conversationsMu.Unlock()
			opened := in.AgentID + "\x00" + in.IdempotencyKey
			if convID = conversationOf[opened]; convID == "" {
				raw, _, err := client.do(ctx, http.MethodPost, "/v1/conversations", map[string]any{"agent_id": in.AgentID}, nil)
				if err != nil {
					return mcpError(err), nil
				}
				var c struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" {
					return mcpError(errText("invalid conversation response")), nil
				}
				convID = c.ID
				conversationOf[opened] = convID
			}
		}
		raw, _, err := client.do(ctx, http.MethodPost, "/v1/conversations/"+url.PathEscape(convID)+"/messages",
			map[string]any{"body": in.Text}, map[string]string{"Idempotency-Key": in.IdempotencyKey})
		if err != nil {
			return mcpError(err), nil
		}
		return textResult(string(raw)), nil
	})

	// Opt-in lifecycle: stop a run. Requires CALANGO_MCP_ALLOW_CONTROL=1.
	srv.AddTool(&mcp.Tool{
		Name:        "stop_run",
		Description: "Request stop of a run by id. Disabled unless the operator sets CALANGO_MCP_ALLOW_CONTROL=1.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(bool), ReadOnlyHint: false},
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"run_id": map[string]any{"type": "string"}},
			"required":   []string{"run_id"},
		},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !allowControl {
			return mcpError(errText("stop_run is disabled; set CALANGO_MCP_ALLOW_CONTROL=1 to opt in")), nil
		}
		var in struct {
			RunID string `json:"run_id"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil || in.RunID == "" {
			return mcpError(errText("stop_run needs a run_id")), nil
		}
		raw, _, err := client.do(ctx, http.MethodPost, "/v1/runs/"+url.PathEscape(in.RunID)+"/stop", map[string]any{}, nil)
		if err != nil {
			return mcpError(err), nil
		}
		return textResult(string(raw)), nil
	})

	return srv
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func mcpError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
}

type errText string

func (e errText) Error() string { return string(e) }

// serveControlMCP runs the control MCP server over stdio. Read-only tools are
// always on; send and stop are opt-in by environment variable.
func serveControlMCP(ctx context.Context, client *apiClient) error {
	allowSend := os.Getenv("CALANGO_MCP_ALLOW_SEND") == "1"
	allowControl := os.Getenv("CALANGO_MCP_ALLOW_CONTROL") == "1"
	srv := newControlServer(client, allowSend, allowControl)
	return srv.Run(ctx, &mcp.StdioTransport{})
}
