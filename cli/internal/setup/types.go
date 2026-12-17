package setup

const (
	Header     = "# ssot model configuration"
	OMPHeading = "## OMP agent bindings"
	Shape      = "expected '# ssot model configuration', at least one 'role: model [@effort]' or setting line ('default effort:', 'review excludes:', 'session hook:'), and optional '## OMP agent bindings' table"
)

var (
	Runtimes = []string{"antigravity", "claude", "codex", "omp", "opencode"}
	Roles    = []string{
		"feature",
		"refactoring",
		"bug-fix",
		"perf-issue",
		"hillclimb",
		"how",
		"arena",
		"swarm",
		"knowledge",
		"design",
		"review",
		"arbitration",
	}
	MultiRoles    = []string{"review", "arena"}
	Efforts       = []string{"low", "medium", "high", "xhigh", "max"}
	Aliases       = []string{"inherit-parent", "auto"}
	Settings      = []string{"default effort", "session hook", "review excludes"}
	MakefileNames = []string{"GNUmakefile", "makefile", "Makefile"}
	GateTargets   = []string{
		"docs-governance-check",
		"outcome-check",
		"story-check",
		"domain-check",
		"contract-check",
		"ac-title-check",
		"design-check",
		"lint-comment-labels",
		"module-layers-check",
		"quality-changed-check",
		"mutation-changed-check",
		"test-kill-matrix",
		"quint-check",
		"lean-check",
		"frozen-test",
		"ssot-harness-check",
		"ssot-harness-eval",
		"proto-lint",
	}
	Executables = []string{"python3", "glab", "gh", "ssh"}
)

type Binding struct {
	Agent  string `json:"agent,omitempty"`
	Effort string `json:"effort,omitempty"`
	Model  string `json:"model"`
}

type ParsedModels struct {
	Bindings         map[string]any
	DefaultEffort    string
	IgnoredRows      []string
	OMPAgentBindings map[string]string
	ReviewExcludes   []string
	SessionHook      string
}

type Models struct {
	Bindings               map[string]any    `json:"bindings"`
	DefaultEffort          string            `json:"default_effort"`
	IgnoredRows            []string          `json:"ignored_rows"`
	Issues                 []string          `json:"issues"`
	OMPAgentBindings       map[string]string `json:"omp_agent_bindings"`
	Present                bool              `json:"present"`
	ReviewExcludes         []string          `json:"review_excludes"`
	RuntimeRecheckRequired bool              `json:"runtime_recheck_required"`
	SessionHook            string            `json:"session_hook"`
	Valid                  bool              `json:"valid"`
}

type Gates struct {
	Makefile *string  `json:"makefile"`
	Missing  []string `json:"missing"`
	Present  []string `json:"present"`
}

type Repository struct {
	CommonDir     string  `json:"common_dir"`
	DefaultBranch *string `json:"default_branch"`
	Forge         string  `json:"forge"`
	Root          string  `json:"root"`
}

type Capabilities struct {
	CodexHooksEnabled      *bool           `json:"codex_hooks_enabled"`
	Executables            map[string]bool `json:"executables"`
	Git                    bool            `json:"git"`
	RuntimeRecheckRequired bool            `json:"runtime_recheck_required"`
}

type Result struct {
	Capabilities       Capabilities      `json:"capabilities"`
	Changed            *bool             `json:"changed,omitempty"`
	CodexConfigChanged *bool             `json:"codex_config_changed,omitempty"`
	Gates              Gates             `json:"gates"`
	Issues             []string          `json:"issues"`
	Models             Models            `json:"models"`
	Paths              map[string]string `json:"paths"`
	Repository         *Repository       `json:"repository"`
	Runtime            string            `json:"runtime"`
	SSOTRepo           bool              `json:"ssot_repo"`
	Valid              bool              `json:"valid"`
}

type ErrorResult struct {
	Issues []string `json:"issues"`
	Valid  bool     `json:"valid"`
}
