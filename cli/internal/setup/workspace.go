package setup

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

func runGit(root string, args ...string) (string, bool) {
	fullArgs := append([]string{"-C", root}, args...)
	cmd := exec.Command("git", fullArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", false
	}
	return strings.TrimSpace(stdout.String()), true
}

func expandHomePrefix(path, home string) string {
	if path == "~" {
		if home != "" {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home != "" {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func absDir(override, defaultPath, envName, homeForTilde string) (string, error) {
	target := defaultPath
	if override != "" {
		target = expandHomePrefix(override, homeForTilde)
	}
	if !filepath.IsAbs(target) {
		return "", fmt.Errorf("%s must be absolute", envName)
	}
	return filepath.Clean(target), nil
}

func resolvePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return abs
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

func ResolveRuntimePaths(runtimeArg string, getenv func(string) string) (string, map[string]string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	explicit := ""
	if runtimeArg != "" && runtimeArg != "auto" {
		explicit = runtimeArg
	} else if v := getenv("SSOT_RUNTIME"); v != "" {
		explicit = v
	}

	var runtime string
	switch {
	case explicit != "":
		runtime = strings.ToLower(strings.TrimSpace(explicit))
		if !slices.Contains(Runtimes, runtime) {
			return "", nil, fmt.Errorf("unknown runtime '%s' (expected one of %s)", runtime, strings.Join(Runtimes, ", "))
		}
	case isAntigravityEnv(getenv):
		runtime = "antigravity"
	case getenv("PLUGIN_ROOT") != "" || getenv("CODEX_THREAD_ID") != "" || getenv("CODEX_SANDBOX") != "" || getenv("CODEX_CI") != "":
		runtime = "codex"
	case getenv("CLAUDE_PROJECT_DIR") != "" || getenv("CLAUDECODE") != "" || getenv("CLAUDE_CODE_ENTRYPOINT") != "" || getenv("CLAUDE_PLUGIN_ROOT") != "":
		runtime = "claude"
	case getenv("OPENCODE") != "" || getenv("OPENCODE_CLIENT") != "":
		runtime = "opencode"
	case getenv("OMP_AGENT_DIR") != "" || getenv("OMP_SESSION_ID") != "":
		runtime = "omp"
	default:
		runtime = "claude"
	}

	userHome, _ := os.UserHomeDir()
	home, err := absDir(getenv("HOME"), userHome, "HOME", userHome)
	if err != nil {
		return "", nil, err
	}

	switch runtime {
	case "antigravity":
		override := getenv("ANTIGRAVITY_CONFIG_DIR")
		envName := "ANTIGRAVITY_CONFIG_DIR"
		if override == "" {
			override = getenv("GEMINI_CONFIG_DIR")
			envName = "GEMINI_CONFIG_DIR"
		}
		base, err := absDir(override, filepath.Join(home, ".gemini", "config"), envName, home)
		if err != nil {
			return "", nil, err
		}
		return runtime, map[string]string{"models": filepath.Join(base, "ssot-models.md")}, nil
	case "claude":
		base, err := absDir(getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"), "CLAUDE_CONFIG_DIR", home)
		if err != nil {
			return "", nil, err
		}
		return runtime, map[string]string{"models": filepath.Join(base, "ssot-models.md")}, nil
	case "codex":
		base, err := absDir(getenv("CODEX_HOME"), filepath.Join(home, ".codex"), "CODEX_HOME", home)
		if err != nil {
			return "", nil, err
		}
		return runtime, map[string]string{
			"models":       filepath.Join(base, "ssot-models.md"),
			"codex_config": filepath.Join(base, "config.toml"),
		}, nil
	case "omp":
		base, err := absDir(getenv("OMP_AGENT_DIR"), filepath.Join(home, ".omp", "agent"), "OMP_AGENT_DIR", home)
		if err != nil {
			return "", nil, err
		}
		return runtime, map[string]string{"models": filepath.Join(base, "ssot-models.md")}, nil
	default:
		xdg, err := absDir(getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"), "XDG_CONFIG_HOME", home)
		if err != nil {
			return "", nil, err
		}
		return runtime, map[string]string{"models": filepath.Join(xdg, "opencode", "ssot-models.md")}, nil
	}
}

func remoteHost(remote string) string {
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		return strings.ToLower(u.Hostname())
	}
	before, _, _ := strings.Cut(remote, ":")
	if idx := strings.LastIndex(before, "@"); idx >= 0 {
		before = before[idx+1:]
	}
	return strings.ToLower(before)
}

func DiscoverGit(start string) (*Repository, error) {
	if _, err := os.Stat(start); err != nil {
		return nil, fmt.Errorf("root directory does not exist: %s", start)
	}
	top, ok := runGit(start, "rev-parse", "--show-toplevel")
	if !ok {
		return nil, nil
	}
	root := resolvePath(top)
	commonRaw, ok := runGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	common := ""
	if ok {
		common = resolvePath(commonRaw)
	}

	var defaultBranch *string
	if head, ok := runGit(root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); ok {
		trimmed := strings.TrimPrefix(head, "origin/")
		if trimmed != "" {
			defaultBranch = &trimmed
		}
	}
	if defaultBranch == nil {
		for _, candidate := range []string{"main", "master"} {
			if _, ok := runGit(root, "show-ref", "--verify", "--quiet", "refs/heads/"+candidate); ok {
				name := candidate
				defaultBranch = &name
				break
			}
		}
	}

	remote, _ := runGit(root, "config", "--get", "remote.origin.url")
	host := remoteHost(remote)
	forge := "unknown"
	switch {
	case host == "github.com":
		forge = "github"
	case strings.Contains(host, "gitlab"):
		forge = "gitlab"
	}

	return &Repository{
		CommonDir:     common,
		DefaultBranch: defaultBranch,
		Forge:         forge,
		Root:          root,
	}, nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func IsSSOTRepo(root string) bool {
	return isDirectory(filepath.Join(root, "docs", "contracts")) ||
		isDirectory(filepath.Join(root, "docs", "user-story")) ||
		isDirectory(filepath.Join(root, "docs", "architecture")) ||
		isRegularFile(filepath.Join(root, "docs", "MISSION.md")) ||
		isRegularFile(filepath.Join(root, ".ssot-lint.json")) ||
		isRegularFile(filepath.Join(root, "docs", ".ssot.json"))
}

func InspectGates(root string) Gates {
	names := make(map[string]bool)
	if entries, err := os.ReadDir(root); err == nil {
		for _, entry := range entries {
			names[entry.Name()] = true
		}
	}

	var makefileName string
	for _, candidate := range MakefileNames {
		if names[candidate] && isRegularFile(filepath.Join(root, candidate)) {
			makefileName = candidate
			break
		}
	}
	if makefileName == "" {
		return Gates{Makefile: nil, Present: []string{}, Missing: []string{}}
	}

	raw, err := os.ReadFile(filepath.Join(root, makefileName))
	if err != nil {
		name := makefileName
		return Gates{Makefile: &name, Present: []string{}, Missing: []string{}}
	}
	text := strings.ToValidUTF8(string(raw), "\uFFFD")

	var logicalLines []string
	buf := ""
	for _, rawLine := range splitLines(text) {
		if buf != "" {
			buf += " " + strings.TrimLeftFunc(rawLine, unicode.IsSpace)
		} else {
			buf = rawLine
		}
		if strings.HasSuffix(buf, `\`) && !strings.HasPrefix(strings.TrimLeftFunc(buf, unicode.IsSpace), "#") {
			buf = buf[:len(buf)-1]
			continue
		}
		logicalLines = append(logicalLines, buf)
		buf = ""
	}
	if buf != "" {
		logicalLines = append(logicalLines, buf)
	}

	declared := make(map[string]bool)
	for _, line := range logicalLines {
		if line == "" || strings.HasPrefix(line, "\t") {
			continue
		}
		head, _, _ := strings.Cut(line, "#")
		lhs, rhs, hasColon := strings.Cut(head, ":")
		if !hasColon {
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(rhs, ":"), "=") ||
			strings.Contains(lhs, "=") ||
			strings.HasPrefix(strings.TrimLeftFunc(lhs, unicode.IsSpace), "$(") {
			continue
		}
		for _, token := range strings.Fields(lhs) {
			if token != ".PHONY" {
				declared[token] = true
			}
		}
	}

	present := make([]string, 0)
	for _, target := range GateTargets {
		if declared[target] {
			present = append(present, target)
		}
	}
	name := makefileName
	return Gates{Makefile: &name, Present: present, Missing: []string{}}
}

func Check(start, runtimeArg string, getenv func(string) string) (*Result, error) {
	runtime, paths, err := ResolveRuntimePaths(runtimeArg, getenv)
	if err != nil {
		return nil, err
	}
	repository, err := DiscoverGit(start)
	if err != nil {
		return nil, err
	}
	repoRoot := resolvePath(start)
	if repository != nil {
		repoRoot = repository.Root
	}
	ssotRepo := IsSSOTRepo(repoRoot)
	gates := InspectGates(repoRoot)

	modelsPath := paths["models"]
	_, lerr := os.Lstat(modelsPath)
	present := lerr == nil

	models := Models{
		Bindings:               map[string]any{},
		DefaultEffort:          "session",
		IgnoredRows:            []string{},
		Issues:                 []string{},
		OMPAgentBindings:       map[string]string{},
		Present:                present,
		ReviewExcludes:         []string{},
		RuntimeRecheckRequired: true,
		SessionHook:            "on",
		Valid:                  true,
	}
	if present {
		text, rerr := ReadText(modelsPath)
		if rerr != nil {
			models.Valid = false
			models.Issues = []string{rerr.Error()}
		} else if parsed, perr := ParseModels(text); perr != nil {
			models.Valid = false
			models.Issues = []string{perr.Error()}
		} else {
			models.DefaultEffort = parsed.DefaultEffort
			models.SessionHook = parsed.SessionHook
			models.ReviewExcludes = parsed.ReviewExcludes
			models.Bindings = parsed.Bindings
			models.OMPAgentBindings = parsed.OMPAgentBindings
			models.IgnoredRows = parsed.IgnoredRows
		}
	}

	execs := make(map[string]bool, len(Executables))
	for _, name := range Executables {
		_, lookErr := exec.LookPath(name)
		execs[name] = lookErr == nil
	}

	var codexHooks *bool
	if runtime == "codex" {
		v := InspectCodexHooksFlag(paths["codex_config"])
		codexHooks = &v
	}

	return &Result{
		Capabilities: Capabilities{
			CodexHooksEnabled:      codexHooks,
			Executables:            execs,
			Git:                    repository != nil,
			RuntimeRecheckRequired: true,
		},
		Gates:      gates,
		Issues:     []string{},
		Models:     models,
		Paths:      paths,
		Repository: repository,
		Runtime:    runtime,
		SSOTRepo:   ssotRepo,
		Valid:      true,
	}, nil
}

func ConfigureModels(start, document, runtimeArg string, getenv func(string) string) (*Result, error) {
	runtime, paths, err := ResolveRuntimePaths(runtimeArg, getenv)
	if err != nil {
		return nil, err
	}
	if _, err := DiscoverGit(start); err != nil {
		return nil, err
	}
	text, err := ReadText(document)
	if err != nil {
		return nil, err
	}
	parsed, err := ParseModels(text)
	if err != nil {
		return nil, err
	}
	if len(parsed.IgnoredRows) > 0 {
		return nil, fmt.Errorf("unknown or retired roles: %s", strings.Join(parsed.IgnoredRows, ", "))
	}

	var codexPath string
	var codexData []byte
	if runtime == "codex" && parsed.SessionHook == "on" {
		codexPath = paths["codex_config"]
		rendered, err := RenderCodexConfigWithHooks(codexPath)
		if err != nil {
			return nil, err
		}
		codexData = []byte(rendered)
	}

	changed, err := atomicWrite(paths["models"], []byte(text))
	if err != nil {
		return nil, err
	}
	codexChanged := false
	if codexPath != "" {
		codexChanged, err = atomicWrite(codexPath, codexData)
		if err != nil {
			return nil, err
		}
	}

	res, err := Check(start, runtimeArg, getenv)
	if err != nil {
		return nil, err
	}
	res.Changed = &changed
	res.CodexConfigChanged = &codexChanged
	return res, nil
}
