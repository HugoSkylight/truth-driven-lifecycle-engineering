package peer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultPeersTTLHours = 24
	MaxConfigBytes       = 512 * 1024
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

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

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

func LoadTrust(cfgDir string) (TrustFile, error) {
	tf := TrustFile{
		Schema: "tdle-trust/v1",
		Global: map[string]TrustEntry{},
		Repos:  map[string]map[string]TrustEntry{},
	}
	ok, err := readJSONStrict(filepath.Join(cfgDir, "trust.json"), &tf, MaxConfigBytes)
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
