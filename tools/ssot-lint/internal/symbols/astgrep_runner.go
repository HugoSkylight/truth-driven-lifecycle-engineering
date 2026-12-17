package symbols

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

type AstGrepByteOffset struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type AstGrepRange struct {
	ByteOffset AstGrepByteOffset `json:"byteOffset"`
}

type AstGrepMetaVar struct {
	Text  string       `json:"text"`
	Range AstGrepRange `json:"range"`
}

type AstGrepMatch struct {
	RuleID        string       `json:"ruleId"`
	File          string       `json:"file"`
	Text          string       `json:"text"`
	Range         AstGrepRange `json:"range"`
	MetaVariables struct {
		Single map[string]AstGrepMetaVar   `json:"single"`
		Multi  map[string][]AstGrepMetaVar `json:"multi"`
	} `json:"metaVariables"`
}

type astGrepCacheKey struct {
	bin      string
	ruleHash [32]byte
	textHash [32]byte
}

var (
	astGrepScanMu    sync.RWMutex
	astGrepScanCache = make(map[astGrepCacheKey][]AstGrepMatch)
)

const astGrepBatchChunkSize = 80

func LangForSuffix(suffix string) string {
	switch suffix {
	case ".ts":
		return "TypeScript"
	case ".tsx":
		return "Tsx"
	case ".js", ".jsx", ".mjs":
		return "JavaScript"
	case ".rs":
		return "Rust"
	case ".py":
		return "Python"
	default:
		return ""
	}
}

func writeTempRuleFile(rulesYAML string) (string, error) {
	file, err := os.CreateTemp("", "ssot-lint-ast-grep-*.yml")
	if err != nil {
		return "", err
	}
	name := file.Name()
	if _, err := file.WriteString(rulesYAML); err != nil {
		_ = file.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func wrapNotRun(lang string, err error) error {
	var nr *NotRunError
	if errors.As(err, &nr) {
		return &NotRunError{Lang: lang, Tool: nr.Tool, Reason: nr.Reason}
	}
	return err
}

func ScanAstGrep(fileSuffix, lang, rulesYAML, text string) ([]AstGrepMatch, error) {
	findLang := fileSuffix
	if findLang == "" {
		findLang = lang
	}
	bin, err := FindAstGrep()
	if err != nil {
		return nil, wrapNotRun(findLang, err)
	}
	ruleHash := sha256.Sum256([]byte(rulesYAML))
	textHash := sha256.Sum256([]byte(text))
	key := astGrepCacheKey{bin: bin, ruleHash: ruleHash, textHash: textHash}

	astGrepScanMu.RLock()
	if cached, ok := astGrepScanCache[key]; ok {
		astGrepScanMu.RUnlock()
		return cached, nil
	}
	astGrepScanMu.RUnlock()

	ruleFile, err := writeTempRuleFile(rulesYAML)
	if err != nil {
		return nil, &NotRunError{Lang: lang, Tool: "ast-grep", Reason: fmt.Sprintf("write rules: %v", err)}
	}
	defer func() { _ = os.Remove(ruleFile) }()

	cmd := exec.Command(bin, "scan", "--stdin", "--json=compact", "--rule", ruleFile)
	cmd.Stdin = strings.NewReader(text)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, &NotRunError{Lang: lang, Tool: "ast-grep", Reason: fmt.Sprintf("scan failed: %v: %s", err, strings.TrimSpace(stderr.String()))}
	}
	matches, err := decodeAstGrepMatches(stdout.Bytes())
	if err != nil {
		return nil, &NotRunError{Lang: lang, Tool: "ast-grep", Reason: err.Error()}
	}

	astGrepScanMu.Lock()
	astGrepScanCache[key] = matches
	astGrepScanMu.Unlock()
	return matches, nil
}

func PreloadAstGrep(paths []string, rulesForLang func(lang string) string) error {
	type fileEntry struct {
		cleanPath string
		textHash  [32]byte
	}
	byLang := make(map[string][]string)
	firstSuffix := ""
	for _, p := range paths {
		suf := fileSuffix(p)
		lang := LangForSuffix(suf)
		if lang == "" || rulesForLang(lang) == "" {
			continue
		}
		if firstSuffix == "" {
			firstSuffix = suf
		}
		byLang[lang] = append(byLang[lang], p)
	}
	if len(byLang) == 0 {
		return nil
	}

	bin, err := FindAstGrep()
	if err != nil {
		return wrapNotRun(firstSuffix, err)
	}

	for lang, group := range byLang {
		rulesYAML := rulesForLang(lang)
		ruleHash := sha256.Sum256([]byte(rulesYAML))

		seenPaths := make(map[string]struct{}, len(group))
		seenHashes := make(map[[32]byte]struct{}, len(group))
		var pending []fileEntry
		for _, p := range group {
			clean := filepath.Clean(p)
			if _, dup := seenPaths[clean]; dup {
				continue
			}
			seenPaths[clean] = struct{}{}
			raw, readErr := os.ReadFile(clean)
			if readErr != nil || bytes.IndexByte(raw, '\r') >= 0 || bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) || !utf8.Valid(raw) {
				continue
			}
			textHash := sha256.Sum256(raw)
			if _, dup := seenHashes[textHash]; dup {
				continue
			}
			seenHashes[textHash] = struct{}{}
			key := astGrepCacheKey{bin: bin, ruleHash: ruleHash, textHash: textHash}
			astGrepScanMu.RLock()
			_, cached := astGrepScanCache[key]
			astGrepScanMu.RUnlock()
			if cached {
				continue
			}
			pending = append(pending, fileEntry{cleanPath: clean, textHash: textHash})
		}
		if len(pending) == 0 {
			continue
		}

		ruleFile, err := writeTempRuleFile(rulesYAML)
		if err != nil {
			return &NotRunError{Lang: lang, Tool: "ast-grep", Reason: fmt.Sprintf("write rules: %v", err)}
		}
		for start := 0; start < len(pending); start += astGrepBatchChunkSize {
			end := min(start+astGrepBatchChunkSize, len(pending))
			chunk := pending[start:end]
			args := make([]string, 0, 16+len(chunk))
			args = append(args,
				"scan",
				"--no-ignore", "hidden",
				"--no-ignore", "dot",
				"--no-ignore", "exclude",
				"--no-ignore", "global",
				"--no-ignore", "parent",
				"--no-ignore", "vcs",
				"--json=compact",
				"--rule", ruleFile,
			)
			for _, item := range chunk {
				args = append(args, item.cleanPath)
			}
			cmd := exec.Command(bin, args...)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Run(); err != nil {
				_ = os.Remove(ruleFile)
				return &NotRunError{Lang: lang, Tool: "ast-grep", Reason: fmt.Sprintf("batch scan failed: %v: %s", err, strings.TrimSpace(stderr.String()))}
			}
			matches, err := decodeAstGrepMatches(stdout.Bytes())
			if err != nil {
				_ = os.Remove(ruleFile)
				return &NotRunError{Lang: lang, Tool: "ast-grep", Reason: err.Error()}
			}
			grouped := make(map[string][]AstGrepMatch, len(chunk))
			for _, m := range matches {
				f := filepath.Clean(m.File)
				grouped[f] = append(grouped[f], m)
			}
			astGrepScanMu.Lock()
			for _, item := range chunk {
				key := astGrepCacheKey{bin: bin, ruleHash: ruleHash, textHash: item.textHash}
				if ms, ok := grouped[item.cleanPath]; ok {
					astGrepScanCache[key] = ms
				} else {
					astGrepScanCache[key] = []AstGrepMatch{}
				}
			}
			astGrepScanMu.Unlock()
		}
		_ = os.Remove(ruleFile)
	}
	return nil
}

func PreloadFiles(paths []string) error {
	return PreloadAstGrep(paths, inlineRulesForLang)
}

func decodeAstGrepMatches(raw []byte) ([]AstGrepMatch, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("invalid ast-grep response: empty output")
	}
	var matches []AstGrepMatch
	if err := json.Unmarshal(trimmed, &matches); err != nil {
		return nil, fmt.Errorf("decode ast-grep json: %w", err)
	}
	if matches == nil {
		return nil, fmt.Errorf("invalid ast-grep response: expected an array")
	}
	for i, match := range matches {
		if match.RuleID == "" || match.Text == "" || match.Range.ByteOffset.End <= match.Range.ByteOffset.Start {
			return nil, fmt.Errorf("invalid ast-grep response: match %d is missing required fields", i)
		}
	}
	return matches, nil
}
