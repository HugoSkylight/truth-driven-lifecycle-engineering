package peer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultPeersTTLHours  = 24
	DefaultPriorsTTLDays  = 14
	DefaultCooldownSec    = 300
	MaxPriorsBytes        = 512 * 1024
	MaxTelemetryLineBytes = 64 * 1024
)

type TransportKind string

const (
	TransportACP TransportKind = "acp"
	TransportCLI TransportKind = "cli"
)

type TrustMode string

const (
	ModeReadOnly      TrustMode = "read-only"
	ModeIsolatedWrite TrustMode = "isolated-write"
	ModeDenied        TrustMode = "denied"
	ModeUntrusted     TrustMode = "untrusted"
)

type PeerSpec struct {
	ID          string        `json:"id"`
	Harness     string        `json:"harness"`
	ModelFamily string        `json:"model_family,omitempty"`
	Transport   TransportKind `json:"transport"`
	CLIKind     string        `json:"cli_kind,omitempty"`
	Command     string        `json:"command"`
	Args        []string      `json:"args,omitempty"`
	BinaryPath  string        `json:"binary_path,omitempty"`
	Available   bool          `json:"available"`
	Custom      bool          `json:"custom,omitempty"`
	IsSelf      bool          `json:"is_self,omitempty"`
	Version     string        `json:"version,omitempty"`
}

type PeersFile struct {
	Schema     string     `json:"schema"`
	FetchedAt  time.Time  `json:"fetched_at"`
	TTLHours   int        `json:"ttl_hours"`
	Discovered []PeerSpec `json:"discovered"`
	Custom     []PeerSpec `json:"custom,omitempty"`
}

type TrustEntry struct {
	Mode      TrustMode `json:"mode"`
	GrantedAt time.Time `json:"granted_at"`
	Note      string    `json:"note,omitempty"`
}

type TrustFile struct {
	Schema string                           `json:"schema"`
	Global map[string]TrustEntry            `json:"global"`
	Repos  map[string]map[string]TrustEntry `json:"repos,omitempty"`
}

type PriorEntry struct {
	Harness     string  `json:"harness"`
	ModelFamily string  `json:"model_family"`
	Dimension   string  `json:"dimension"`
	Score       float64 `json:"score"`
	SourceURL   string  `json:"source_url"`
}

type PriorsFile struct {
	Schema    string       `json:"schema"`
	FetchedAt time.Time    `json:"fetched_at"`
	TTLDays   int          `json:"ttl_days"`
	Entries   []PriorEntry `json:"entries"`
}

type TelemetryEntry struct {
	Timestamp      time.Time `json:"ts"`
	Peer           string    `json:"peer"`
	Harness        string    `json:"harness"`
	ModelFamily    string    `json:"model_family,omitempty"`
	Version        string    `json:"version,omitempty"`
	Dimension      string    `json:"dimension"`
	Mode           TrustMode `json:"mode"`
	OK             bool      `json:"ok"`
	PassedFirstTry *bool     `json:"passed_first_try,omitempty"`
	UserFriction   *int      `json:"user_friction,omitempty"`
	DurationMS     int64     `json:"duration_ms"`
	Repo           string    `json:"repo,omitempty"`
	ErrorKind      string    `json:"error_kind,omitempty"`
}

type CooldownEntry struct {
	FailedAt    time.Time `json:"failed_at"`
	Reason      string    `json:"reason"`
	CooldownSec int       `json:"cooldown_sec"`
}

type CooldownFile struct {
	Schema string                   `json:"schema"`
	Peers  map[string]CooldownEntry `json:"peers"`
}

var (
	slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

func ValidateSlug(label, s string) error {
	if !slugRe.MatchString(s) {
		return fmt.Errorf("invalid %s %q: must match %s", label, s, slugRe.String())
	}
	return nil
}

func ResolveConfigDir(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return filepath.Clean(override), nil
	}
	if env := strings.TrimSpace(os.Getenv("TDLE_CONFIG_DIR")); env != "" {
		return filepath.Clean(env), nil
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "tdle"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".config", "tdle"), nil
}

func checkNoSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink config path: %s", path)
	}
	return nil
}

func writeJSONAtomic(path string, v any) error {
	if err := checkNoSymlink(path); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".tmp-tdle-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func readJSONStrict(path string, dst any, maxBytes int64) (bool, error) {
	if err := checkNoSymlink(path); err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return true, fmt.Errorf("%s exceeds max size %d bytes", path, maxBytes)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return true, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return true, nil
}

func containsUnsafeChars(s string) bool {
	if strings.Contains(s, "$(") || strings.Contains(s, "`") {
		return true
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// ParseAndValidatePriors parses raw JSON strictly and rejects prompt-injection
// payloads, unknown keys, non-HTTPS URLs, or out-of-range scores/TTLs.
func ParseAndValidatePriors(raw []byte) (PriorsFile, error) {
	if int64(len(raw)) > MaxPriorsBytes {
		return PriorsFile{}, fmt.Errorf("priors payload exceeds %d bytes", MaxPriorsBytes)
	}
	var pf PriorsFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pf); err != nil {
		return PriorsFile{}, fmt.Errorf("invalid priors JSON (unknown fields or syntax): %w", err)
	}
	if dec.More() {
		return PriorsFile{}, errors.New("priors JSON must contain a single object")
	}
	if err := ValidatePriors(&pf); err != nil {
		return PriorsFile{}, err
	}
	return pf, nil
}

func ValidatePriors(pf *PriorsFile) error {
	if pf.Schema == "" {
		pf.Schema = "tdle-priors/v1"
	}
	if pf.Schema != "tdle-priors/v1" {
		return fmt.Errorf("unsupported priors schema %q", pf.Schema)
	}
	if pf.FetchedAt.IsZero() {
		return errors.New("priors fetched_at is required")
	}
	if pf.TTLDays == 0 {
		pf.TTLDays = DefaultPriorsTTLDays
	}
	if pf.TTLDays < 1 || pf.TTLDays > 90 {
		return fmt.Errorf("priors ttl_days %d out of range [1, 90]", pf.TTLDays)
	}
	if len(pf.Entries) == 0 {
		return errors.New("priors entries must not be empty")
	}
	seen := make(map[string]struct{}, len(pf.Entries))
	for i, e := range pf.Entries {
		if err := ValidateSlug("harness", e.Harness); err != nil {
			return fmt.Errorf("entry[%d]: %w", i, err)
		}
		if err := ValidateSlug("model_family", e.ModelFamily); err != nil {
			return fmt.Errorf("entry[%d]: %w", i, err)
		}
		if err := ValidateSlug("dimension", e.Dimension); err != nil {
			return fmt.Errorf("entry[%d]: %w", i, err)
		}
		if e.Score < 0 || e.Score > 1 {
			return fmt.Errorf("entry[%d]: score %.3f out of range [0, 1]", i, e.Score)
		}
		if containsUnsafeChars(e.SourceURL) {
			return fmt.Errorf("entry[%d]: source_url contains unsafe characters", i)
		}
		u, err := url.Parse(e.SourceURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("entry[%d]: source_url %q must be a valid https:// URL", i, e.SourceURL)
		}
		key := e.Harness + "|" + e.ModelFamily + "|" + e.Dimension
		if _, dup := seen[key]; dup {
			return fmt.Errorf("entry[%d]: duplicate key %s", i, key)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func (pf PriorsFile) IsStale(now time.Time) bool {
	if pf.FetchedAt.IsZero() {
		return true
	}
	ttl := pf.TTLDays
	if ttl <= 0 {
		ttl = DefaultPriorsTTLDays
	}
	return now.Sub(pf.FetchedAt) > time.Duration(ttl)*24*time.Hour
}

func LoadPriors(cfgDir string) (PriorsFile, bool, error) {
	var pf PriorsFile
	ok, err := readJSONStrict(filepath.Join(cfgDir, "priors.json"), &pf, MaxPriorsBytes)
	if err != nil || !ok {
		return PriorsFile{}, ok, err
	}
	if err := ValidatePriors(&pf); err != nil {
		return PriorsFile{}, true, err
	}
	return pf, true, nil
}

func SavePriors(cfgDir string, pf PriorsFile) error {
	if err := ValidatePriors(&pf); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(cfgDir, "priors.json"), pf)
}

func LoadTrust(cfgDir string) (TrustFile, error) {
	tf := TrustFile{
		Schema: "tdle-trust/v1",
		Global: map[string]TrustEntry{},
		Repos:  map[string]map[string]TrustEntry{},
	}
	ok, err := readJSONStrict(filepath.Join(cfgDir, "trust.json"), &tf, MaxPriorsBytes)
	if err != nil {
		return tf, err
	}
	if !ok {
		return tf, nil
	}
	if tf.Global == nil {
		tf.Global = map[string]TrustEntry{}
	}
	if tf.Repos == nil {
		tf.Repos = map[string]map[string]TrustEntry{}
	}
	return tf, nil
}

func SaveTrust(cfgDir string, tf TrustFile) error {
	if tf.Schema == "" {
		tf.Schema = "tdle-trust/v1"
	}
	if tf.Global == nil {
		tf.Global = map[string]TrustEntry{}
	}
	return writeJSONAtomic(filepath.Join(cfgDir, "trust.json"), tf)
}

func canonicalRepoKey(repo string) string {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return ""
	}
	if abs, err := filepath.Abs(repo); err == nil {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			return filepath.ToSlash(filepath.Clean(real))
		}
		return filepath.ToSlash(filepath.Clean(abs))
	}
	return filepath.ToSlash(filepath.Clean(repo))
}

// EffectiveTrust resolves fail-closed trust status for a peer in repo (repo overrides global).
func (tf TrustFile) EffectiveTrust(repo, peerID string) TrustMode {
	if rk := canonicalRepoKey(repo); rk != "" {
		if rm, ok := tf.Repos[rk]; ok {
			if entry, exists := rm[peerID]; exists {
				return entry.Mode
			}
		}
	}
	if entry, exists := tf.Global[peerID]; exists {
		return entry.Mode
	}
	return ModeUntrusted
}

// Allows checks whether the effective trust mode permits executing requestedMode.
func Allows(effective, requested TrustMode) bool {
	switch requested {
	case ModeReadOnly:
		return effective == ModeReadOnly || effective == ModeIsolatedWrite
	case ModeIsolatedWrite:
		return effective == ModeIsolatedWrite
	default:
		return false
	}
}

func SetTrust(cfgDir, scope, repo, peerID string, mode TrustMode, note string, now time.Time) (TrustFile, error) {
	if err := ValidateSlug("peer", peerID); err != nil {
		return TrustFile{}, err
	}
	if mode != ModeReadOnly && mode != ModeIsolatedWrite && mode != ModeDenied {
		return TrustFile{}, fmt.Errorf("invalid trust mode %q", mode)
	}
	if containsUnsafeChars(note) {
		return TrustFile{}, errors.New("note contains unsafe characters")
	}
	tf, err := LoadTrust(cfgDir)
	if err != nil {
		return TrustFile{}, err
	}
	entry := TrustEntry{Mode: mode, GrantedAt: now.UTC(), Note: note}
	switch scope {
	case "", "global":
		tf.Global[peerID] = entry
	case "repo":
		rk := canonicalRepoKey(repo)
		if rk == "" {
			return TrustFile{}, errors.New("repo scope requires non-empty repo path")
		}
		if tf.Repos == nil {
			tf.Repos = map[string]map[string]TrustEntry{}
		}
		if tf.Repos[rk] == nil {
			tf.Repos[rk] = map[string]TrustEntry{}
		}
		tf.Repos[rk][peerID] = entry
	default:
		return TrustFile{}, fmt.Errorf("invalid trust scope %q (want global or repo)", scope)
	}
	if err := SaveTrust(cfgDir, tf); err != nil {
		return TrustFile{}, err
	}
	return tf, nil
}

func RevokeTrust(cfgDir, scope, repo, peerID string) (TrustFile, error) {
	tf, err := LoadTrust(cfgDir)
	if err != nil {
		return TrustFile{}, err
	}
	switch scope {
	case "", "global":
		delete(tf.Global, peerID)
	case "repo":
		rk := canonicalRepoKey(repo)
		if rm, ok := tf.Repos[rk]; ok {
			delete(rm, peerID)
			if len(rm) == 0 {
				delete(tf.Repos, rk)
			}
		}
	default:
		return TrustFile{}, fmt.Errorf("invalid trust scope %q (want global or repo)", scope)
	}
	if err := SaveTrust(cfgDir, tf); err != nil {
		return TrustFile{}, err
	}
	return tf, nil
}

func AppendTelemetry(cfgDir string, entry TelemetryEntry) error {
	path := filepath.Join(cfgDir, "telemetry.jsonl")
	if err := checkNoSymlink(path); err != nil {
		return err
	}
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		return err
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}
	entry.Repo = canonicalRepoKey(entry.Repo)
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

func LoadTelemetry(cfgDir string) ([]TelemetryEntry, error) {
	path := filepath.Join(cfgDir, "telemetry.jsonl")
	if err := checkNoSymlink(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var out []TelemetryEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 8192), MaxTelemetryLineBytes)
	for sc.Scan() {
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		var e TelemetryEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func LoadCooldowns(cfgDir string) (CooldownFile, error) {
	cf := CooldownFile{Schema: "tdle-cooldown/v1", Peers: map[string]CooldownEntry{}}
	ok, err := readJSONStrict(filepath.Join(cfgDir, "cooldown.json"), &cf, MaxPriorsBytes)
	if err != nil || !ok {
		return cf, err
	}
	if cf.Peers == nil {
		cf.Peers = map[string]CooldownEntry{}
	}
	return cf, nil
}

func RecordFailure(cfgDir, peerID, reason string, cooldownSec int, now time.Time) error {
	if cooldownSec <= 0 {
		cooldownSec = DefaultCooldownSec
	}
	cf, err := LoadCooldowns(cfgDir)
	if err != nil {
		cf = CooldownFile{Schema: "tdle-cooldown/v1", Peers: map[string]CooldownEntry{}}
	}
	if len(reason) > 240 {
		reason = reason[:240]
	}
	cf.Peers[peerID] = CooldownEntry{
		FailedAt:    now.UTC(),
		Reason:      reason,
		CooldownSec: cooldownSec,
	}
	return writeJSONAtomic(filepath.Join(cfgDir, "cooldown.json"), cf)
}

func ClearCooldown(cfgDir, peerID string) error {
	cf, err := LoadCooldowns(cfgDir)
	if err != nil {
		return nil
	}
	if _, ok := cf.Peers[peerID]; !ok {
		return nil
	}
	delete(cf.Peers, peerID)
	return writeJSONAtomic(filepath.Join(cfgDir, "cooldown.json"), cf)
}

func (cf CooldownFile) RemainingSeconds(peerID string, now time.Time) (int, string) {
	e, ok := cf.Peers[peerID]
	if !ok {
		return 0, ""
	}
	ttl := e.CooldownSec
	if ttl <= 0 {
		ttl = DefaultCooldownSec
	}
	rem := time.Duration(ttl)*time.Second - now.Sub(e.FailedAt)
	if rem <= 0 {
		return 0, ""
	}
	return int(rem.Seconds()) + 1, e.Reason
}
