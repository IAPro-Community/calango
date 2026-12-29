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

// Stable codes of Draft.NoteCodes and Draft.Needs entries.
const (
	NoteTrustedNotGranted = "trusted_not_granted"
	NoteGrantsExplicit    = "grants_explicit"
)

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
	// NoteCodes mirrors Notes with stable identifiers, so clients can show the warning in the
	// person's language. Notes stays for clients that print it as is.
	NoteCodes []string `json:"note_codes,omitempty"`
	Complete  bool     `json:"complete"`
}

var (
	nameQuoted  = regexp.MustCompile(`(?i)(?:chamad[oa]|nomead[oa]|nome|called|named|name|agente|agent)\s*[:=]?\s*["“]([^"”]{1,60})["”]`)
	namePlain   = regexp.MustCompile(`(?i)(?:chamad[oa]|nomead[oa]|called|named)\s+([\p{L}][\p{L}\p{N} ._-]{0,39})`)
	nameLabel   = regexp.MustCompile(`(?i)(?:^|[,.;\n])\s*(?:nome|name)\s*[:=]\s*([\p{L}][\p{L}\p{N} ._-]{0,39})`)
	nameStop    = regexp.MustCompile(`(?i)(?:\s+(?:que|que\s+é|whose|that|who|para|to|com|with|e)\b.*)$`)
	rolePattern = regexp.MustCompile(`(?i)(?:(?:que|who|that)\s+(?:é|e|atua\s+como|serve\s+como|is)\s+|(?:papel|role)\s*[:=]\s*)([^.;,\n]{1,80})`)
	budgetRe    = regexp.MustCompile(`(?i)(\S*\d\S*?)\s*(k|mil|m)?\s*tokens?\b`)
	numberRe    = regexp.MustCompile(`^\d[\d.,]*$`)
	// rangeRe matches a number that ends right before the amount, alone ("10 500") or
	// joined by a range word ("100 mil a").
	rangeRe   = regexp.MustCompile(`(?i)(?:^|[\s:=("])[\d.,]*\d(?:\s*(?:k|mil|m))?(?:\s+(?:(?:a|à|e|até|ou|to|and|or)\s+)?|\s*[-–—]\s*)$`)
	modelRe   = regexp.MustCompile(`(?i)(?:modelo|model)\s*[:=]?\s*([\w.:/-]{1,60})`)
	trustedRe = regexp.MustCompile(`(?i)\b(trusted|confiar\s+totalmente|aprovar\s+automaticamente)\b`)
	alwaysRe  = regexp.MustCompile(`(?i)\b(always\s+ask|pedir\s+aprova[çc][ãa]o\s+sempre)\b`)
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

	d.TokenLimitMonth = parseBudget(desc)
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
		d.NoteCodes = append(d.NoteCodes, NoteTrustedNotGranted)
	}
	d.Notes = append(d.Notes, "tools, connectors and grants are never derived from the description; choose them explicitly before saving")
	d.NoteCodes = append(d.NoteCodes, NoteGrantsExplicit)
	d.Complete = len(d.Needs) == 0
	return d, nil
}

// parseBudget returns the monthly token limit written in desc, or 0 when there is none or
// it is not certain: every amount before "tokens" must be a whole valid number, outside a
// range, and all of them must agree. Reading only part of an expression such as "-2k" or
// "1e3" would propose a budget the person did not write.
func parseBudget(desc string) int64 {
	var budget int64
	for _, m := range budgetRe.FindAllStringSubmatchIndex(desc, -1) {
		amount := desc[m[2]:m[3]]
		amount = amount[strings.LastIndexAny(amount, ":=(\"")+1:]
		multiplier := ""
		if m[4] >= 0 {
			multiplier = strings.ToLower(desc[m[4]:m[5]])
		}
		if !numberRe.MatchString(amount) || rangeRe.MatchString(desc[:m[0]]) {
			return 0
		}
		n, ok := parseAmount(amount, multiplier)
		if !ok || budget != 0 && n != budget {
			return 0
		}
		budget = n
	}
	return budget
}

// groupedRe matches a number with thousand groups under one separator.
var groupedRe = regexp.MustCompile(`^\d{1,3}(?:(?:\.\d{3})+|(?:,\d{3})+)$`)

// parseAmount reads a budget like "100 mil", "1,5k", "2m", "50.000" or "50000". The
// multipliers are k/mil (thousand) and m (million). Without one, a separator must form
// thousand groups. With one, a single separator is a decimal mark, except before exactly
// three digits, where it could be either. Anything ambiguous or fractional is refused, so
// the person fills the budget instead of getting a guess.
func parseAmount(raw, multiplier string) (int64, bool) {
	// Allow a single punctuation mark, never an arbitrary run of separators.
	if last := len(raw) - 1; last >= 0 && (raw[last] == '.' || raw[last] == ',') {
		raw = raw[:last]
		if len(raw) == 0 || raw[len(raw)-1] == '.' || raw[len(raw)-1] == ',' {
			return 0, false
		}
	}
	factor := int64(1)
	switch multiplier {
	case "k", "mil":
		factor = 1_000
	case "m":
		factor = 1_000_000
	}
	digits, divisor := raw, int64(1)
	if i := strings.IndexAny(raw, ".,"); i >= 0 {
		fraction := raw[i+1:]
		switch {
		case factor == 1 && groupedRe.MatchString(raw):
			digits = strings.NewReplacer(",", "", ".", "").Replace(raw)
		case factor > 1 && len(fraction) != 3 && len(fraction) <= 6 && !strings.ContainsAny(fraction, ".,"):
			digits = raw[:i] + fraction
			for range fraction {
				divisor *= 10
			}
		default:
			return 0, false
		}
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n <= 0 || n > maxBudget*divisor/factor || n*factor%divisor != 0 {
		return 0, false
	}
	return n * factor / divisor, true
}

// maxBudget is the largest monthly token limit read from text.
const maxBudget = 1_000_000_000
