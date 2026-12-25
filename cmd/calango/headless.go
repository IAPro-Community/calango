package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"calango/internal/config"
	"calango/internal/core"
	"calango/internal/store"
	"calango/internal/vault"
)

// Exit codes of the headless CLI (#219). They distinguish success, failure,
// a run that needs the person (approval) and a wait timeout.
const (
	exitOK        = 0
	exitError     = 1
	exitRunFailed = 2
	exitNeedsUser = 3
	exitTimeout   = 4
)

// headlessCommands lists the CLI subcommands that talk to the running daemon
// through its HTTP API instead of starting a second daemon. They share the
// daemon's contract; there is no second gateway, scheduler or agent engine.
var headlessCommands = map[string]bool{
	"agents": true, "ask": true, "run": true, "conversations": true, "mcp-control": true,
	"pairing-code": true,
}

// apiBaseURL returns the loopback HTTP base URL for CALANGO_ADDR. The bearer token
// travels without TLS, so an address outside this machine is refused.
func apiBaseURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("CALANGO_ADDR %q: %w", addr, err)
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	} else if host == "::" {
		host = "::1"
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", fmt.Errorf("CALANGO_ADDR %q: o CLI só fala com o daemon desta máquina (loopback)", addr)
	}
	return "http://" + net.JoinHostPort(host, port), nil
}

// headlessToken resolves the bearer token: CALANGO_TOKEN when set (scripts and
// CI), otherwise the daemon vault like print-token. The token is never printed
// or logged; errors never include it.
func headlessToken(ctx context.Context, cfg config.Config) (string, error) {
	if t := strings.TrimSpace(os.Getenv("CALANGO_TOKEN")); t != "" {
		return t, nil
	}
	database, err := store.Open(ctx, filepath.Join(cfg.DataDir, "calango.db"))
	if err != nil {
		return "", fmt.Errorf("open store: %w", err)
	}
	defer func() { _ = database.Close() }()
	keys, err := vault.LoadMasterKeys(vaultKeySources(cfg), vault.OSKeyring{})
	if err != nil {
		return "", fmt.Errorf("vault master key: %w", err)
	}
	secrets, err := vault.NewService(database, keys, localOwnerID, database, time.Now, core.NewID)
	if err != nil {
		return "", fmt.Errorf("vault service: %w", err)
	}
	token, _, err := loadLocalToken(ctx, cfg, secrets)
	return token, err
}

// apiClient is the small HTTP client the headless CLI and MCP control server
// use against the daemon. It carries the bearer token and never logs it.
type apiClient struct {
	base  string
	token string
	http  *http.Client
}

func newAPIClient(ctx context.Context, cfg config.Config) (*apiClient, error) {
	base, err := apiBaseURL(cfg.Addr)
	if err != nil {
		return nil, err
	}
	token, err := headlessToken(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &apiClient{base: base, token: token, http: &http.Client{
		Timeout: 60 * time.Second,
		// The daemon never redirects; following one could take the token elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirecionamento recusado")
		},
	}}, nil
}

// apiError is a non-2xx response from the daemon. Message is the sanitized
// error the daemon returned (never a secret).
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("daemon returned %d (%s): %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("daemon returned %d", e.Status)
}

func (c *apiClient) do(ctx context.Context, method, path string, body any, headers map[string]string) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return raw, resp.StatusCode, &apiError{Status: resp.StatusCode, Code: e.Error.Code, Message: e.Error.Message}
	}
	return raw, resp.StatusCode, nil
}

// runStatus mirrors the fields the CLI needs from GET /v1/runs/{id}.
type runStatus struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	ErrorCode string `json:"error_code,omitempty"`
}

func (c *apiClient) getRun(ctx context.Context, id string) (runStatus, error) {
	raw, _, err := c.do(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(id), nil, nil)
	if err != nil {
		return runStatus{}, err
	}
	var r runStatus
	if err := json.Unmarshal(raw, &r); err != nil {
		return runStatus{}, err
	}
	return r, nil
}

// waitRun polls until the run reaches a terminal state, needs the person
// (waiting_approval) or the timeout passes, even in the middle of a response. It never
// approves anything.
func (c *apiClient) waitRun(ctx context.Context, id string, timeout time.Duration) (runStatus, int) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var last runStatus
	for {
		r, err := c.getRun(ctx, id)
		if ctx.Err() != nil {
			return last, exitTimeout
		}
		if err != nil {
			return runStatus{}, exitError
		}
		last = r
		switch r.Status {
		case "done":
			return r, exitOK
		case "failed":
			return r, exitRunFailed
		case "stopped":
			return r, exitRunFailed
		case "waiting_approval":
			return r, exitNeedsUser
		}
		select {
		case <-ctx.Done():
			return r, exitTimeout
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func randomKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "cli-" + hex.EncodeToString(b)
}

// runHeadless dispatches the CLI subcommands. It returns the process exit code.
func runHeadless(ctx context.Context, cfg config.Config, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return exitError
	}
	client, err := newAPIClient(ctx, cfg)
	if err != nil {
		fmt.Fprintln(stderr, "calango:", err)
		return exitError
	}
	switch args[0] {
	case "agents":
		if len(args) < 2 || args[1] != "list" {
			fmt.Fprintln(stderr, "uso: calango agents list")
			return exitError
		}
		raw, _, err := client.do(ctx, http.MethodGet, "/v1/agents", nil, nil)
		if err != nil {
			fmt.Fprintln(stderr, "calango:", err)
			return exitError
		}
		_, _ = stdout.Write(append(raw, '\n'))
		return exitOK
	case "conversations":
		if len(args) < 2 || args[1] != "list" {
			fmt.Fprintln(stderr, "uso: calango conversations list [--q texto]")
			return exitError
		}
		q := ""
		fs := flag.NewFlagSet("conversations list", flag.ContinueOnError)
		fs.SetOutput(stderr)
		fs.StringVar(&q, "q", "", "search by title or agent name")
		if err := fs.Parse(args[2:]); err != nil {
			return exitError
		}
		path := "/v1/conversations"
		if q != "" {
			path += "?q=" + url.QueryEscape(q)
		}
		raw, _, err := client.do(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			fmt.Fprintln(stderr, "calango:", err)
			return exitError
		}
		_, _ = stdout.Write(append(raw, '\n'))
		return exitOK
	case "run":
		return headlessRun(ctx, client, args[1:], stdout, stderr)
	case "ask":
		return headlessAsk(ctx, client, args[1:], stdout, stderr)
	case "pairing-code":
		return headlessPairingCode(ctx, client, args[1:], stdout, stderr)
	case "mcp-control":
		if err := serveControlMCP(ctx, client); err != nil {
			fmt.Fprintln(stderr, "calango mcp-control:", err)
			return exitError
		}
		return exitOK
	}
	return exitError
}

func headlessRun(ctx context.Context, client *apiClient, args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "uso: calango run get <id> | wait <id> [--timeout 60s] | stop <id>")
		return exitError
	}
	runID := args[1]
	switch args[0] {
	case "get":
		raw, _, err := client.do(ctx, http.MethodGet, "/v1/runs/"+url.PathEscape(runID), nil, nil)
		if err != nil {
			fmt.Fprintln(stderr, "calango:", err)
			return exitError
		}
		_, _ = stdout.Write(append(raw, '\n'))
		return exitOK
	case "wait":
		fs := flag.NewFlagSet("run wait", flag.ContinueOnError)
		fs.SetOutput(stderr)
		timeout := fs.Duration("timeout", 60*time.Second, "wait timeout")
		if extra, err := parseInterspersed(fs, args[2:]); err != nil || len(extra) > 0 || *timeout <= 0 {
			fmt.Fprintln(stderr, "uso: calango run wait <id> [--timeout 60s]")
			return exitError
		}
		r, code := client.waitRun(ctx, runID, *timeout)
		raw, _ := json.Marshal(r)
		_, _ = stdout.Write(append(raw, '\n'))
		return code
	case "stop":
		raw, _, err := client.do(ctx, http.MethodPost, "/v1/runs/"+url.PathEscape(runID)+"/stop", map[string]any{}, nil)
		if err != nil {
			fmt.Fprintln(stderr, "calango:", err)
			return exitError
		}
		_, _ = stdout.Write(append(raw, '\n'))
		return exitOK
	default:
		fmt.Fprintln(stderr, "uso: calango run get|wait|stop <id>")
		return exitError
	}
}

// parseInterspersed parses fs from args with options before, between or after the
// positional arguments, which it returns. Everything after "--" is positional.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// headlessAsk creates (or reuses) a DM and sends one idempotent message. It
// prints the daemon's JSON response. --wait polls and maps the run status to
// exit codes: 0 done, 2 failed/stopped, 3 needs-user (approval), 4 timeout.
func headlessAsk(ctx context.Context, client *apiClient, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	fs.SetOutput(stderr)
	conversation := fs.String("conversation", "", "existing conversation id")
	key := fs.String("idempotency-key", "", "idempotency key for the message (generated when empty); requires --conversation")
	wait := fs.Bool("wait", false, "wait for the run to finish")
	timeout := fs.Duration("timeout", 60*time.Second, "wait timeout")
	rest, err := parseInterspersed(fs, args)
	if err != nil {
		return exitError
	}
	if len(rest) < 2 || *timeout <= 0 {
		fmt.Fprintln(stderr, "uso: calango ask <agent_id> <mensagem> [--conversation id] [--idempotency-key k] [--wait] [--timeout 60s]")
		fmt.Fprintln(stderr, "     use -- antes da mensagem se ela tiver palavras que começam com -")
		return exitError
	}
	if *key != "" && *conversation == "" {
		// Repeating the command would open another conversation, and the daemon binds the
		// key to the first one.
		fmt.Fprintln(stderr, "calango: --idempotency-key exige --conversation, para a repetição cair na mesma conversa")
		return exitError
	}
	agentID, message := rest[0], strings.Join(rest[1:], " ")
	convID := *conversation
	if convID == "" {
		raw, _, err := client.do(ctx, http.MethodPost, "/v1/conversations", map[string]any{"agent_id": agentID}, nil)
		if err != nil {
			fmt.Fprintln(stderr, "calango:", err)
			return exitError
		}
		var c struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &c); err != nil || c.ID == "" {
			fmt.Fprintln(stderr, "calango: resposta inválida ao criar conversa")
			return exitError
		}
		convID = c.ID
	}
	k := *key
	if k == "" {
		k = randomKey()
	}
	raw, _, err := client.do(ctx, http.MethodPost, "/v1/conversations/"+url.PathEscape(convID)+"/messages",
		map[string]any{"body": message}, map[string]string{"Idempotency-Key": k})
	if err != nil {
		fmt.Fprintln(stderr, "calango:", err)
		return exitError
	}
	_, _ = stdout.Write(append(raw, '\n'))
	if !*wait {
		return exitOK
	}
	var sent struct {
		Run struct {
			ID string `json:"id"`
		} `json:"run"`
	}
	if err := json.Unmarshal(raw, &sent); err != nil || sent.Run.ID == "" {
		return exitError
	}
	_, code := client.waitRun(ctx, sent.Run.ID, *timeout)
	return code
}
