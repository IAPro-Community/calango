package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"

	"calango/internal/core"
)

const pairingCodeUsage = "uso: calango pairing-code --scope full|approve_only|read"

// headlessPairingCode issues a single-use pairing code on the node itself, the way IAPro
// Nexus hands out the first access: whoever controls the host issues the code, and no
// public route issues one (ADR 0029). The scope has no default, so full access is always
// an explicit choice. Only the code goes to stdout; it is a short-lived secret.
func headlessPairingCode(ctx context.Context, client *apiClient, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pairing-code", flag.ContinueOnError)
	fs.SetOutput(stderr)
	scope := fs.String("scope", "", "full, approve_only ou read")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() > 0 || core.DeviceScope(*scope).Validate() != nil {
		fmt.Fprintln(stderr, pairingCodeUsage)
		return exitError
	}
	raw, _, err := client.do(ctx, http.MethodPost, "/v1/pairing-codes", map[string]string{"scope": *scope}, nil)
	if err != nil {
		fmt.Fprintln(stderr, "calango:", err)
		return exitError
	}
	var issued struct {
		Code      string    `json:"code"`
		Scope     string    `json:"scope"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &issued); err != nil || !core.ValidPairingCode(issued.Code) || issued.Scope != *scope ||
		!issued.ExpiresAt.After(time.Now()) {
		fmt.Fprintln(stderr, "calango: resposta inesperada do daemon ao gerar o código")
		return exitError
	}
	fmt.Fprintln(stdout, issued.Code)
	fmt.Fprintf(stderr, "Código de uso único, escopo %s, válido até %s. Digite no dispositivo novo; não cole em logs nem chats.\n",
		issued.Scope, issued.ExpiresAt.Local().Format("15:04:05 MST"))
	return exitOK
}
