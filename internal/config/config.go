// Package config loads and validates process configuration for the Calango node.
package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"calango/internal/core"
	"calango/internal/license"

	"github.com/IAPro-Community/IAPro-SDK/remoteconnect"
)

const defaultAddr = "127.0.0.1:7317"

// DefaultLicenseFileName is the license file inside DataDir when CALANGO_LICENSE_FILE is unset.
const DefaultLicenseFileName = "calango.license"

type Config struct {
	Addr    string
	DataDir string
	// VaultKey and VaultKeyFile hold the vault master key when no OS keyring is used.
	// They are secrets: never log or print a Config.
	VaultKey     string
	VaultKeyFile string
	// VaultKeyVersion is the version of VaultKey or VaultKeyFile; zero means 1.
	VaultKeyVersion int
	// VaultKeyPrevious and VaultKeyPreviousFile hold the key of version VaultKeyVersion-1
	// while secrets are re-wrapped during a rotation. Remove them afterwards.
	VaultKeyPrevious     string
	VaultKeyPreviousFile string
	// TrustedProxies are the peers whose X-Forwarded-For header counts toward the pairing limit.
	TrustedProxies []netip.Prefix
	// PriceTableFile is an optional versioned USD tariff file, not a credential.
	PriceTableFile         string
	CapacityInterval       time.Duration
	CapacityRoutingAllowed bool
	// SkillRoots are the only directories scanned for Claude Code and Codex skills.
	SkillRoots []SkillRoot
	// ProjectsRoot bounds the folders the owner can authorize as projects. It defaults to the
	// home directory; empty means the home is unknown and no folder can be authorized.
	ProjectsRoot string
	// LicenseFile is the signed license token the node reads; missing means Free.
	LicenseFile string
	// LicensePublicKey verifies licenses in builds without an embedded key (base64 Ed25519).
	// It is public, not a secret; release builds ignore it in favour of the embedded key.
	LicensePublicKey string
	// AnthropicBaseURL overrides the Anthropic API origin. Only a loopback
	// address is accepted, so a test server can stand in for the provider
	// without pointing the node at a third party. Empty means the production
	// API.
	AnthropicBaseURL string
	// NodeRole selects which routines execute on this node ("pc" or "vps").
	// Defaults to core.RunOnPC.
	NodeRole core.RunOn
	// RemoteConnectEnabled opts this node into the IAPro-SDK Remote Connect
	// transport (default false; fail-closed when identity is not enrolled).
	RemoteConnectEnabled bool
	// RemoteConnectOrigin is the canonical HTTPS origin for the Remote Connect
	// registry/launcher when RemoteConnectEnabled is true.
	RemoteConnectOrigin   string
	RemoteConnectEndpoint string
}

// SkillRoot is one authorized skills directory. Origin is claude, codex or project.
type SkillRoot struct {
	Origin string
	Path   string
}

// maxSkillRoots bounds CALANGO_SKILL_DIRS.
const maxSkillRoots = 32

// Load reads supported CALANGO_* environment variables and validates them.
func Load() (Config, error) {
	return load(true)
}

// LoadForPrintToken ignores daemon-only tariff and capacity configuration.
func LoadForPrintToken() (Config, error) {
	return load(false)
}

func load(withDaemonConfig bool) (Config, error) {
	addr := os.Getenv("CALANGO_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	dataDir := os.Getenv("CALANGO_DATA_DIR")
	if dataDir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			return Config{}, fmt.Errorf("CALANGO_DATA_DIR: find user config directory: %w", err)
		}
		dataDir = filepath.Join(configDir, "calango")
	}
	if strings.TrimSpace(dataDir) != dataDir || strings.ContainsRune(dataDir, 0) {
		return Config{}, fmt.Errorf("CALANGO_DATA_DIR: must not contain surrounding whitespace or NUL")
	}
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Config{}, fmt.Errorf("CALANGO_DATA_DIR: resolve path: %w", err)
	}

	vaultKey := os.Getenv("CALANGO_VAULT_KEY")
	vaultKeyFile := os.Getenv("CALANGO_VAULT_KEY_FILE")
	vaultKeyVersion := 1
	if raw := os.Getenv("CALANGO_VAULT_KEY_VERSION"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return Config{}, fmt.Errorf("CALANGO_VAULT_KEY_VERSION: must be an integer of at least 1")
		}
		vaultKeyVersion = v
	}
	trustedProxies, err := parseTrustedProxies(os.Getenv("CALANGO_TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, err
	}
	skillRoots, err := loadSkillRoots()
	if err != nil {
		return Config{}, err
	}
	projectsRoot := os.Getenv("CALANGO_PROJECTS_ROOT")
	if projectsRoot == "" {
		projectsRoot, _ = os.UserHomeDir()
	} else if !filepath.IsAbs(projectsRoot) || strings.ContainsRune(projectsRoot, 0) {
		return Config{}, fmt.Errorf("CALANGO_PROJECTS_ROOT: must be an absolute path")
	}
	licenseFile := os.Getenv("CALANGO_LICENSE_FILE")
	if licenseFile == "" {
		licenseFile = filepath.Join(dataDir, DefaultLicenseFileName)
	}
	cfg := Config{
		Addr: addr, DataDir: dataDir, SkillRoots: skillRoots, ProjectsRoot: projectsRoot,
		VaultKey: vaultKey, VaultKeyFile: vaultKeyFile, VaultKeyVersion: vaultKeyVersion,
		VaultKeyPrevious: os.Getenv("CALANGO_VAULT_KEY_PREVIOUS"), VaultKeyPreviousFile: os.Getenv("CALANGO_VAULT_KEY_PREVIOUS_FILE"),
		TrustedProxies: trustedProxies,
		LicenseFile:    licenseFile, LicensePublicKey: strings.TrimSpace(os.Getenv("CALANGO_LICENSE_PUBLIC_KEY")),
	}
	if withDaemonConfig {
		cfg.PriceTableFile = os.Getenv("CALANGO_PRICE_TABLE_FILE")
		if raw := os.Getenv("CALANGO_CAPACITY_INTERVAL"); raw != "" {
			cfg.CapacityInterval, err = time.ParseDuration(raw)
			if err != nil || cfg.CapacityInterval < 30*time.Second || cfg.CapacityInterval > time.Hour {
				return Config{}, fmt.Errorf("CALANGO_CAPACITY_INTERVAL: must be a duration from 30s to 1h")
			}
		}
		if raw := os.Getenv("CALANGO_CAPACITY_ROUTING_ALLOWED"); raw != "" {
			cfg.CapacityRoutingAllowed, err = strconv.ParseBool(raw)
			if err != nil {
				return Config{}, fmt.Errorf("CALANGO_CAPACITY_ROUTING_ALLOWED: must be a boolean")
			}
		}
		cfg.AnthropicBaseURL = os.Getenv("CALANGO_ANTHROPIC_BASE_URL")
		switch raw := strings.ToLower(strings.TrimSpace(os.Getenv("CALANGO_NODE_ROLE"))); raw {
		case "", string(core.RunOnPC):
			cfg.NodeRole = core.RunOnPC
		case string(core.RunOnVPS):
			cfg.NodeRole = core.RunOnVPS
		default:
			return Config{}, fmt.Errorf("CALANGO_NODE_ROLE: must be %q or %q", core.RunOnPC, core.RunOnVPS)
		}
		if raw := os.Getenv("CALANGO_REMOTE_CONNECT_ENABLED"); raw != "" {
			cfg.RemoteConnectEnabled, err = strconv.ParseBool(raw)
			if err != nil {
				return Config{}, fmt.Errorf("CALANGO_REMOTE_CONNECT_ENABLED: must be a boolean")
			}
		}
		cfg.RemoteConnectOrigin = strings.TrimSpace(os.Getenv("CALANGO_REMOTE_CONNECT_ORIGIN"))
		cfg.RemoteConnectEndpoint = strings.TrimSpace(os.Getenv("CALANGO_REMOTE_CONNECT_ENDPOINT"))
	} else {
		cfg.NodeRole = core.RunOnPC
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// loadSkillRoots reads CALANGO_SKILL_DIRS. Unset means the defaults: Claude Code's
// ~/.claude/skills and Codex's $CODEX_HOME/skills (default ~/.codex/skills). Set, even
// to an empty value, it replaces the defaults; empty disables discovery.
func loadSkillRoots() ([]SkillRoot, error) {
	if raw, ok := os.LookupEnv("CALANGO_SKILL_DIRS"); ok {
		return parseSkillRoots(raw)
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		// No home directory (for example a minimal container): no default roots.
		return nil, nil
	}
	codexHome := filepath.Join(home, ".codex")
	if v := os.Getenv("CODEX_HOME"); v != "" && filepath.IsAbs(v) {
		codexHome = v
	}
	return []SkillRoot{
		{Origin: "claude", Path: filepath.Join(home, ".claude", "skills")},
		{Origin: "codex", Path: filepath.Join(codexHome, "skills")},
	}, nil
}

// parseSkillRoots reads origin=path entries separated by the OS path list separator
// (":" on Unix, ";" on Windows). Paths must be absolute; duplicates are dropped.
func parseSkillRoots(raw string) ([]SkillRoot, error) {
	var out []SkillRoot
	seen := map[string]bool{}
	for _, item := range filepath.SplitList(raw) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		origin, path, ok := strings.Cut(item, "=")
		if !ok {
			return nil, fmt.Errorf("CALANGO_SKILL_DIRS: entries must be origin=path")
		}
		switch origin {
		case "claude", "codex", "project":
		default:
			return nil, fmt.Errorf("CALANGO_SKILL_DIRS: origin %q must be claude, codex or project", origin)
		}
		if strings.ContainsRune(path, 0) || !filepath.IsAbs(path) {
			return nil, fmt.Errorf("CALANGO_SKILL_DIRS: path for %s must be absolute", origin)
		}
		path = filepath.Clean(path)
		key := origin + "=" + path
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, SkillRoot{Origin: origin, Path: path})
		if len(out) > maxSkillRoots {
			return nil, fmt.Errorf("CALANGO_SKILL_DIRS: at most %d directories", maxSkillRoots)
		}
	}
	return out, nil
}

// parseTrustedProxies reads CALANGO_TRUSTED_PROXIES: comma-separated IP addresses or CIDR ranges.
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("CALANGO_TRUSTED_PROXIES: %q is not a CIDR range", item)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("CALANGO_TRUSTED_PROXIES: %q is not an IP address or CIDR range", item)
		}
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

// Validate checks process configuration before the server or background workers start.
func (c Config) Validate() error {
	if err := validateAddr(c.Addr); err != nil {
		return fmt.Errorf("CALANGO_ADDR: %w", err)
	}
	if c.DataDir == "" || strings.TrimSpace(c.DataDir) != c.DataDir || strings.ContainsRune(c.DataDir, 0) {
		return fmt.Errorf("CALANGO_DATA_DIR: must be a non-empty path without surrounding whitespace or NUL")
	}
	if !filepath.IsAbs(c.DataDir) {
		return fmt.Errorf("CALANGO_DATA_DIR: path must be absolute")
	}
	if c.VaultKey != "" && c.VaultKeyFile != "" {
		return fmt.Errorf("CALANGO_VAULT_KEY and CALANGO_VAULT_KEY_FILE are mutually exclusive; set one")
	}
	if c.PriceTableFile != "" && (!filepath.IsAbs(c.PriceTableFile) || strings.TrimSpace(c.PriceTableFile) != c.PriceTableFile || strings.ContainsRune(c.PriceTableFile, 0)) {
		return fmt.Errorf("CALANGO_PRICE_TABLE_FILE: must be an absolute path without surrounding whitespace or NUL")
	}
	if c.CapacityInterval != 0 && (c.CapacityInterval < 30*time.Second || c.CapacityInterval > time.Hour) {
		return fmt.Errorf("CALANGO_CAPACITY_INTERVAL: must be a duration from 30s to 1h")
	}
	if c.CapacityRoutingAllowed && (c.CapacityInterval == 0 || c.PriceTableFile == "") {
		return fmt.Errorf("CALANGO_CAPACITY_ROUTING_ALLOWED: requires capacity monitor and an explicit tariff file")
	}
	if err := c.validateVaultKeys(); err != nil {
		return err
	}
	if c.LicenseFile != "" && (strings.TrimSpace(c.LicenseFile) != c.LicenseFile || strings.ContainsRune(c.LicenseFile, 0) || !filepath.IsAbs(c.LicenseFile)) {
		return fmt.Errorf("CALANGO_LICENSE_FILE: must be an absolute path without surrounding whitespace or NUL")
	}
	if c.LicensePublicKey != "" {
		if _, err := license.ParsePublicKey(c.LicensePublicKey); err != nil {
			return fmt.Errorf("CALANGO_LICENSE_PUBLIC_KEY: must be a base64 Ed25519 public key (32 bytes)")
		}
	}
	if c.AnthropicBaseURL != "" {
		if err := validateAnthropicBaseURL(c.AnthropicBaseURL); err != nil {
			return fmt.Errorf("CALANGO_ANTHROPIC_BASE_URL: %w", err)
		}
	}
	if c.RemoteConnectOrigin != "" {
		if err := remoteconnect.ValidateEndpointURL(c.RemoteConnectOrigin, c.RemoteConnectOrigin); err != nil {
			return fmt.Errorf("CALANGO_REMOTE_CONNECT_ORIGIN: must be a canonical https origin")
		}
	}
	if c.RemoteConnectEnabled && (remoteconnect.ValidateQuickTunnelURL(c.RemoteConnectEndpoint) != nil || remoteconnect.ValidateQuickTunnelURL(c.RemoteConnectOrigin) == nil) {
		return fmt.Errorf("CALANGO_REMOTE_CONNECT_ENDPOINT requires a quick tunnel distinct from the stable registry origin")
	}
	if c.RemoteConnectEnabled && c.RemoteConnectOrigin == "" {
		return fmt.Errorf("CALANGO_REMOTE_CONNECT_ORIGIN: required when CALANGO_REMOTE_CONNECT_ENABLED is true")
	}
	return nil
}

// validateAnthropicBaseURL accepts only a loopback origin. The override exists
// to run the node against a local stand-in for the provider, so any address
// that leaves the machine is refused.
func validateAnthropicBaseURL(raw string) error {
	if raw != strings.TrimSpace(raw) {
		return fmt.Errorf("must not contain surrounding whitespace")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("must be a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("must use http or https")
	}
	if u.Host == "" {
		return fmt.Errorf("must be a URL with a host")
	}
	host := u.Hostname()
	if host == "localhost" {
		return nil
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("host must be a loopback address")
	}
	if !addr.IsLoopback() {
		return fmt.Errorf("host must be a loopback address")
	}
	return nil
}

// validateVaultKeys checks the key versions and the rotation pair. Errors name variables, never values.
func (c Config) validateVaultKeys() error {
	version := c.VaultKeyVersion
	if version == 0 {
		version = 1
	}
	if version < 1 {
		return fmt.Errorf("CALANGO_VAULT_KEY_VERSION: must be an integer of at least 1")
	}
	hasCurrent := c.VaultKey != "" || c.VaultKeyFile != ""
	if version > 1 && !hasCurrent {
		return fmt.Errorf("CALANGO_VAULT_KEY_VERSION: needs CALANGO_VAULT_KEY or CALANGO_VAULT_KEY_FILE; the OS keyring holds version 1 only")
	}
	if c.VaultKeyPrevious != "" && c.VaultKeyPreviousFile != "" {
		return fmt.Errorf("CALANGO_VAULT_KEY_PREVIOUS and CALANGO_VAULT_KEY_PREVIOUS_FILE are mutually exclusive; set one")
	}
	if c.VaultKeyPrevious == "" && c.VaultKeyPreviousFile == "" {
		return nil
	}
	if !hasCurrent {
		return fmt.Errorf("CALANGO_VAULT_KEY_PREVIOUS: needs CALANGO_VAULT_KEY or CALANGO_VAULT_KEY_FILE for the current key")
	}
	if version < 2 {
		return fmt.Errorf("CALANGO_VAULT_KEY_PREVIOUS: needs CALANGO_VAULT_KEY_VERSION of at least 2")
	}
	return nil
}

func validateAddr(addr string) error {
	if addr == "" || strings.TrimSpace(addr) != addr {
		return fmt.Errorf("must be a non-empty host:port without surrounding whitespace")
	}

	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("must be a valid host:port: %w", err)
	}
	if host == "" {
		return fmt.Errorf("host is required; use 0.0.0.0 to listen on all interfaces")
	}
	if !validHost(host) {
		return fmt.Errorf("host must be an IP address or valid DNS name")
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port must be an integer from 1 to 65535")
	}
	return nil
}

func validHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}

	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}
