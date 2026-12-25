package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/IAPro-Community/IAPro-SDK/providers"
	"github.com/IAPro-Community/IAPro-SDK/providers/process"
)

// ErrUnexpectedTools means the CLI session has tools or MCP servers that Calango did not
// offer, or did not say which ones it has. Those would act without Calango's approval.
var ErrUnexpectedTools = errors.New("harness: the Claude session has tools outside Calango's control")

// maxInitBytes bounds what is held while waiting for the init event.
const maxInitBytes = 1 << 20

// toolGuard checks the init event, where the CLI declares the tools the session really has,
// before any other output reaches the decoder. Command line flags only ask for the
// restriction; managed policy or another CLI version could still change it.
type toolGuard struct {
	process.Decoder
	mcp       bool // the turn offers the calango MCP server
	pending   []byte
	lineStart int
	checked   bool
	err       error
}

func (g *toolGuard) Write(p []byte) (int, error) {
	if g.err != nil {
		return 0, g.err
	}
	if g.checked {
		return g.Decoder.Write(p)
	}
	n := len(p)
	for len(p) > 0 {
		// Only search fresh bytes that can still belong to the bounded prefix.
		window := p[:min(len(p), maxInitBytes-len(g.pending))]
		i := bytes.IndexByte(window, '\n')
		if i < 0 {
			if len(window) != len(p) {
				g.err = fmt.Errorf("%w: no init event within byte limit", ErrUnexpectedTools)
				g.pending = nil
				return n - len(p), g.err
			}
			g.pending = append(g.pending, window...)
			return n, nil
		}
		g.pending = append(g.pending, window[:i+1]...)
		p = p[i+1:]
		line := bytes.TrimSpace(g.pending[g.lineStart:])
		g.lineStart = len(g.pending)
		if len(line) == 0 {
			continue
		}
		if g.checked, g.err = g.check(line); g.err != nil {
			g.pending = nil
			return n - len(p), g.err
		}
		if !g.checked {
			continue
		}
		held := g.pending
		g.pending = nil
		written, err := g.Decoder.Write(held)
		if err == nil && written != len(held) {
			err = io.ErrShortWrite
		}
		if err != nil {
			g.err = err
			return n - len(p), err
		}
		if len(p) == 0 {
			return n, nil
		}
		written, err = g.Decoder.Write(p)
		return n - len(p) + written, err
	}
	return n, nil
}

// Finish rejects an incomplete declaration even if the wrapped decoder accepts empty output.
func (g *toolGuard) Finish() (providers.RunResult, error) {
	if g.err != nil {
		return providers.RunResult{}, g.err
	}
	if !g.checked {
		g.pending = nil
		return providers.RunResult{}, fmt.Errorf("%w: missing complete init event", ErrUnexpectedTools)
	}
	return g.Decoder.Finish()
}

// check reports whether line is an acceptable init event. Startup events may come first;
// model output may not.
func (g *toolGuard) check(line []byte) (bool, error) {
	var event struct {
		Type       string    `json:"type"`
		Subtype    string    `json:"subtype"`
		Tools      *[]string `json:"tools"`
		MCPServers *[]struct {
			Name string `json:"name"`
		} `json:"mcp_servers"`
	}
	if err := json.Unmarshal(line, &event); err != nil {
		return false, fmt.Errorf("%w: unreadable init event", ErrUnexpectedTools)
	}
	if event.Type == "assistant" || event.Type == "user" {
		return false, fmt.Errorf("%w: output before the init event", ErrUnexpectedTools)
	}
	if event.Type != "system" || event.Subtype != "init" {
		return false, nil
	}
	if event.Tools == nil || event.MCPServers == nil {
		return false, fmt.Errorf("%w: the CLI did not declare them", ErrUnexpectedTools)
	}
	for _, tool := range *event.Tools {
		// EndConversation only ends the session, and the CLI may keep it next to MCP tools.
		if tool != "EndConversation" && (!g.mcp || !strings.HasPrefix(tool, "mcp__calango__")) {
			return false, fmt.Errorf("%w: tool %q", ErrUnexpectedTools, tool)
		}
	}
	for _, server := range *event.MCPServers {
		if !g.mcp || server.Name != "calango" {
			return false, fmt.Errorf("%w: MCP server %q", ErrUnexpectedTools, server.Name)
		}
	}
	return true, nil
}
