// Package agentdraft turns a person's description of an agent into an editable
// structured draft (issue #123). Parsing is deterministic and local: it never
// grants tools, connectors or permissions from text, and it asks the person to
// confirm and fill every missing field before anything is saved.
package agentdraft

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"calango/internal/core"
)

// MaxDescriptionChars bounds the free-text description accepted by the parser.
const MaxDescriptionChars = 2000

// Draft is the editable preview returned to the person. It contains only agent
// configuration; grants/tools are never derived from the description.
type Draft struct {
	Name            string   `json:"name"`
	Role            string   `json:"role"`
	Instructions    string   `json:"instructions"`
	TokenLimitMonth int64    `json:"token_limit_month"`
	ApprovalLevel   string   `json:"approval_level"`
	RunOn           string   `json:"run_on"`
	SuggestedModel  string   `json:"suggested_model,omitempty"`
	AvailableKinds  []string `json:"available_kinds,omitempty"`
	Needs           []string `json:"needs,omitempty"`
	Notes           []string `json:"notes,omitempty"`
	Complete        bool     `json:"complete"`
}

var (
	nameQuoted  = regexp.MustCompile(`(?i)(?:chamad[oa]|nomead[oa]|nome|called|named|name|agente|agent)\s*[:=]?\s*["“]([^"”]{1,60})["”]`)
	namePlain   = regexp.MustCompile(`(?i)(?:chamad[oa]|nomead[oa]|called|named)\s+([\p{L}][\p{L}\p{N} ._-]{0,39})`)
	nameLabel   = regexp.MustCompile(`(?i)(?:^|[,.;\n])\s*(?:nome|name)\s*[:=]\s*([\p{L}][\p{L}\p{N} ._-]{0,39})`)
	nameStop    = regexp.MustCompile(`(?i)(?:\s+(?:que|que\s+é|whose|that|who|para|to|com|with|e)\b.*)$`)
	rolePattern = regexp.MustCompile(`(?i)(?:(?:que|who|that)\s+(?:é|e|atua\s+como|serve\s+como|is)\s+|(?:papel|role)\s*[:=]\s*)([^.;,\n]{1,80})`)
	budgetRe    = regexp.MustCompile(`(?i)(?:(?:or[çc]amento|limite|budget|limit)\s*(?:de|of|:|=)?\s*)?(\d[\d.,]*)\s*(k|mil|m)?\s*(?:tokens?|token)\b`)
	modelRe     = regexp.MustCompile(`(?i)(?:modelo|model)\s*[:=]?\s*([\w.:/-]{1,60})`)
	trustedRe   = regexp.MustCompile(`(?i)\b(trusted|confiar\s+totalmente|aprovar\s+automaticamente)\b`)
	alwaysRe    = regexp.MustCompile(`(?i)\b(always\s+ask|pedir\s+aprova[çc][ãa]o\s+sempre)\b`)
)

// Parse builds a Draft from description. kinds lists the provider kinds that
// have an account for the owner; they are shown to guide the model choice and
// are never selected automatically.
func Parse(description string, kinds []string) (Draft, error) {
	desc := strings.TrimSpace(description)
	if desc == "" {
		return Draft{}, fmt.Errorf("%w: description is required", core.ErrInvalidInput)
	}
	if utf8.RuneCountInString(desc) > MaxDescriptionChars {
		return Draft{}, fmt.Errorf("%w: description exceeds %d characters", core.ErrInvalidInput, MaxDescriptionChars)
	}
	d := Draft{
		Instructions:   desc,
		ApprovalLevel:  string(core.ApprovalSensitive),
		RunOn:          string(core.RunOnPC),
		AvailableKinds: append([]string(nil), kinds...),
	}

	// Name: quoted first, then explicit "nome:"/"chamado X" up to a connector word.
	if m := nameQuoted.FindStringSubmatch(desc); m != nil {
		d.Name = strings.TrimSpace(m[1])
	} else if m := nameLabel.FindStringSubmatch(desc); m != nil {
		d.Name = strings.TrimSpace(nameStop.ReplaceAllString(m[1], ""))
	} else if m := namePlain.FindStringSubmatch(desc); m != nil {
		d.Name = strings.TrimSpace(nameStop.ReplaceAllString(m[1], ""))
	}
	if d.Name == "" || utf8.RuneCountInString(d.Name) > core.MaxSkillNameChars {
		d.Name = ""
		d.Needs = append(d.Needs, "name")
	}

	if m := rolePattern.FindStringSubmatch(desc); m != nil {
		d.Role = strings.TrimSpace(m[1])
	}

	if m := budgetRe.FindStringSubmatch(desc); m != nil {
		if n, ok := parseAmount(m[1], strings.ToLower(m[2])); ok {
			d.TokenLimitMonth = n
		}
	}
	if d.TokenLimitMonth <= 0 {
		d.Needs = append(d.Needs, "budget")
	}

	if m := modelRe.FindStringSubmatch(desc); m != nil {
		d.SuggestedModel = strings.TrimRight(strings.TrimSpace(m[1]), ".,;:")
	} else {
		d.Needs = append(d.Needs, "model")
	}

	if alwaysRe.MatchString(desc) {
		d.ApprovalLevel = string(core.ApprovalAlways)
	}
	// "trusted" in text is never granted automatically: least privilege.
	if trustedRe.MatchString(desc) {
		d.Notes = append(d.Notes, "approval stays sensitive: trusted mode is never granted from text")
	}
	d.Notes = append(d.Notes, "tools, connectors and grants are never derived from the description; choose them explicitly before saving")
	d.Complete = len(d.Needs) == 0
	return d, nil
}

// parseAmount reads a budget like "100 mil", "50k" or "50000" with optional
// thousand separators (dot or comma) and multiplier (mil/k = 1000).
func parseAmount(raw, multiplier string) (int64, bool) {
	clean := strings.NewReplacer(",", "", ".", "", " ", "").Replace(raw)
	n, err := strconv.ParseInt(clean, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	switch multiplier {
	case "k", "mil":
		n *= 1000
	}
	if n <= 0 || n > 1_000_000_000 {
		return 0, false
	}
	return n, true
}
