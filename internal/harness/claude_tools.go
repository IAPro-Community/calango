package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	mcp     bool // the turn offers the calango MCP server
	pending []byte
	checked bool
	err     error
}

func (g *toolGuard) Write(p []byte) (int, error) {
	if g.err != nil {
		return 0, g.err
	}
	if g.checked {
		return g.Decoder.Write(p)
	}
	g.pending = append(g.pending, p...)
	for rest := g.pending; !g.checked; {
		line, after, complete := bytes.Cut(rest, []byte("\n"))
		if !complete {
			if len(g.pending) > maxInitBytes {
				g.err = fmt.Errorf("%w: no init event", ErrUnexpectedTools)
				return 0, g.err
			}
			return len(p), nil
		}
		rest = after
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if g.checked, g.err = g.check(line); g.err != nil {
			return 0, g.err
		}
	}
	held := g.pending
	g.pending = nil
	if _, err := g.Decoder.Write(held); err != nil {
		return 0, err
	}
	return len(p), nil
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
