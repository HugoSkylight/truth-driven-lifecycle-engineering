package peer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type builtinDef struct {
	ID          string
	Harness     string
	ModelFamily string
	ACPBin      string
	ACPArgs     []string
	CLIBin      string
	CLIKind     string
}

func builtinCatalog() []builtinDef {
	return []builtinDef{
		{ID: "antigravity", Harness: "antigravity", ModelFamily: "gemini", ACPBin: "agy", ACPArgs: []string{"acp"}, CLIBin: "agy", CLIKind: "agy"},
		{ID: "omp", Harness: "omp", ModelFamily: "multi", ACPBin: "omp", ACPArgs: []string{"--mode=acp"}, CLIBin: "omp", CLIKind: "omp"},
		{ID: "opencode", Harness: "opencode", ModelFamily: "multi", ACPBin: "opencode", ACPArgs: []string{"acp"}, CLIBin: "opencode", CLIKind: "opencode"},
		{ID: "gemini", Harness: "gemini", ModelFamily: "gemini", ACPBin: "gemini", ACPArgs: []string{"--acp"}},
		{ID: "codex", Harness: "codex", ModelFamily: "openai", ACPBin: "codex-acp", ACPArgs: nil, CLIBin: "codex", CLIKind: "codex"},
		{ID: "claude", Harness: "claude", ModelFamily: "anthropic", ACPBin: "claude-agent-acp", ACPArgs: nil, CLIBin: "claude", CLIKind: "claude"},
		{ID: "kimi", Harness: "kimi", ModelFamily: "kimi", ACPBin: "kimi", ACPArgs: []string{"acp"}},
		{ID: "qwen", Harness: "qwen", ModelFamily: "qwen", ACPBin: "qwen", ACPArgs: []string{"--acp"}},
		{ID: "deepseek", Harness: "deepseek", ModelFamily: "deepseek", ACPBin: "dsh", ACPArgs: []string{"--profile", "acp"}},
	}
}

type DiscoverOptions struct {
	Refresh  bool
	Self     string
	Now      time.Time
	Getenv   func(string) string
	LookPath func(string) (string, error)
}

type DiscoverResult struct {
	Self      string     `json:"self,omitempty"`
	FromCache bool       `json:"from_cache"`
	FetchedAt time.Time  `json:"fetched_at"`
	Peers     []PeerSpec `json:"peers"`
	Available int        `json:"available"`
}

func isAntigravityEnv(getenv func(string) string) bool {
	if getenv("ANTIGRAVITY_AGENT") != "" ||
		getenv("ANTIGRAVITY_CONVERSATION_ID") != "" ||
		getenv("ANTIGRAVITY_APP_DATA_DIR") != "" ||
		getenv("ANTIGRAVITY_LS_ADDRESS") != "" ||
		getenv("AGY_PLUGIN_ROOT") != "" ||
		getenv("AGY_REQUIRE_AUTHENTICATED_UI_BOOTSTRAP") != "" {
		return true
	}
	for _, key := range []string{"PLUGIN_DATA", "PLUGIN_ROOT"} {
		v := strings.ToLower(filepath.ToSlash(strings.TrimSpace(getenv(key))))
		if strings.Contains(v, "/.gemini/antigravity") || strings.Contains(v, "/.gemini/config/plugins") {
			return true
		}
	}
	return false
}

// DetectSelf identifies the currently running host harness from explicit override or runtime env vars.
func DetectSelf(explicit string, getenv func(string) string) string {
	if strings.TrimSpace(explicit) != "" {
		if explicit == "none" {
			return ""
		}
		return strings.TrimSpace(explicit)
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	switch {
	case isAntigravityEnv(getenv):
		return "antigravity"
	case getenv("CLAUDECODE") != "" || getenv("CLAUDE_CODE_ENTRYPOINT") != "":
		return "claude"
	case getenv("CODEX_THREAD_ID") != "" || getenv("CODEX_CI") != "" || getenv("CODEX_SANDBOX") != "":
		return "codex"
	case getenv("OPENCODE") != "" || getenv("OPENCODE_SESSION_ID") != "":
		return "opencode"
	case getenv("GEMINI_CLI") != "":
		return "gemini"
	case getenv("OMP_AGENT_DIR") != "" || getenv("OMP_SESSION_ID") != "" || getenv("OMPCODE") != "" || getenv("OMP_BASH_SESSION") != "":
		return "omp"
	default:
		return ""
	}
}

func LoadPeersFile(cfgDir string) (PeersFile, bool, error) {
	var pf PeersFile
	ok, err := readJSONStrict(filepath.Join(cfgDir, "peers.json"), &pf, MaxConfigBytes)
	return pf, ok, err
}

func SavePeersFile(cfgDir string, pf PeersFile) error {
	if pf.Schema == "" {
		pf.Schema = "tdle-peers/v1"
	}
	if pf.TTLHours <= 0 {
		pf.TTLHours = DefaultPeersTTLHours
	}
	return writeJSONAtomic(filepath.Join(cfgDir, "peers.json"), pf)
}

func Discover(cfgDir string, opts DiscoverOptions) (DiscoverResult, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	lookPath := opts.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	self := DetectSelf(opts.Self, opts.Getenv)

	cached, hasCache, err := LoadPeersFile(cfgDir)
	if err != nil {
		// Corrupted cache should be rebuilt cleanly on discover rather than bricking the CLI.
		hasCache = false
	}

	ttl := cached.TTLHours
	if ttl <= 0 {
		ttl = DefaultPeersTTLHours
	}
	fresh := hasCache && !opts.Refresh && !cached.FetchedAt.IsZero() && now.Sub(cached.FetchedAt) <= time.Duration(ttl)*time.Hour

	var discovered []PeerSpec
	var fetchedAt time.Time
	fromCache := false
	if fresh {
		discovered = append(discovered, cached.Discovered...)
		fetchedAt = cached.FetchedAt
		fromCache = true
	} else {
		for _, def := range builtinCatalog() {
			spec := PeerSpec{
				ID:          def.ID,
				Harness:     def.Harness,
				ModelFamily: def.ModelFamily,
			}
			// Prefer native/adapter ACP when present on PATH; otherwise fall back to CLI.
			if def.ACPBin != "" {
				if bin, lerr := lookPath(def.ACPBin); lerr == nil {
					spec.Transport = TransportACP
					spec.Command = def.ACPBin
					spec.Args = append([]string(nil), def.ACPArgs...)
					spec.BinaryPath = bin
					spec.Available = true
				}
			}
			if !spec.Available && def.CLIBin != "" {
				if bin, lerr := lookPath(def.CLIBin); lerr == nil {
					spec.Transport = TransportCLI
					spec.CLIKind = def.CLIKind
					spec.Command = def.CLIBin
					spec.BinaryPath = bin
					spec.Available = true
				}
			}
			if !spec.Available {
				if def.ACPBin != "" {
					spec.Transport = TransportACP
					spec.Command = def.ACPBin
					spec.Args = append([]string(nil), def.ACPArgs...)
				} else {
					spec.Transport = TransportCLI
					spec.CLIKind = def.CLIKind
					spec.Command = def.CLIBin
				}
			}
			discovered = append(discovered, spec)
		}
		fetchedAt = now
		cached.Schema = "tdle-peers/v1"
		cached.FetchedAt = fetchedAt
		cached.TTLHours = DefaultPeersTTLHours
		cached.Discovered = discovered
		if err := SavePeersFile(cfgDir, cached); err != nil {
			return DiscoverResult{}, err
		}
	}

	// Merge custom peers (custom overrides builtin of the same ID).
	byID := make(map[string]PeerSpec, len(discovered)+len(cached.Custom))
	for _, p := range discovered {
		byID[p.ID] = p
	}
	for _, cp := range cached.Custom {
		cp.Custom = true
		if bin, lerr := lookPath(cp.Command); lerr == nil {
			cp.BinaryPath = bin
			cp.Available = true
		} else {
			cp.BinaryPath = ""
			cp.Available = false
		}
		byID[cp.ID] = cp
	}

	merged := make([]PeerSpec, 0, len(byID))
	avail := 0
	for _, p := range byID {
		p.IsSelf = self != "" && p.ID == self
		if p.Available {
			avail++
		}
		merged = append(merged, p)
	}
	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Available != merged[j].Available {
			return merged[i].Available
		}
		return merged[i].ID < merged[j].ID
	})

	return DiscoverResult{
		Self:      self,
		FromCache: fromCache,
		FetchedAt: fetchedAt,
		Peers:     merged,
		Available: avail,
	}, nil
}

func RegisterCustomPeer(cfgDir string, spec PeerSpec) error {
	if err := ValidateSlug("id", spec.ID); err != nil {
		return err
	}
	if spec.Harness == "" {
		spec.Harness = spec.ID
	}
	if err := ValidateSlug("harness", spec.Harness); err != nil {
		return err
	}
	if spec.ModelFamily != "" {
		if err := ValidateSlug("model_family", spec.ModelFamily); err != nil {
			return err
		}
	}
	if spec.Transport != TransportACP && spec.Transport != TransportCLI {
		return fmt.Errorf("invalid transport %q (want acp or cli)", spec.Transport)
	}
	if strings.TrimSpace(spec.Command) == "" || containsUnsafeChars(spec.Command) {
		return fmt.Errorf("invalid command %q", spec.Command)
	}
	for _, a := range spec.Args {
		if containsUnsafeChars(a) {
			return fmt.Errorf("unsafe characters in arg %q", a)
		}
	}
	spec.Custom = true

	pf, ok, err := LoadPeersFile(cfgDir)
	if err != nil || !ok {
		pf = PeersFile{Schema: "tdle-peers/v1", TTLHours: DefaultPeersTTLHours}
	}
	replaced := false
	for i, existing := range pf.Custom {
		if existing.ID == spec.ID {
			pf.Custom[i] = spec
			replaced = true
			break
		}
	}
	if !replaced {
		pf.Custom = append(pf.Custom, spec)
	}
	return SavePeersFile(cfgDir, pf)
}
