package symbols

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

type NotRunError struct {
	Lang   string
	Tool   string
	Reason string
}

func (e *NotRunError) Error() string {
	if e.Lang == "" {
		return fmt.Sprintf("NOT_RUN: %s unavailable: %s", e.Tool, e.Reason)
	}
	return fmt.Sprintf("NOT_RUN: %s unavailable for %s: %s", e.Tool, e.Lang, e.Reason)
}

type DeclKind string

const (
	KindFunc   DeclKind = "func"
	KindMethod DeclKind = "method"
	KindType   DeclKind = "type"
	KindVar    DeclKind = "var"
	KindConst  DeclKind = "const"
	KindClass  DeclKind = "class"
	KindTest   DeclKind = "test"
	KindExport DeclKind = "export"
)

type Decl struct {
	Name      string
	Kind      DeclKind
	StartByte int
	EndByte   int
}

var astGrepIdentityCache sync.Map

func isAstGrep(path string) bool {
	if cached, ok := astGrepIdentityCache.Load(path); ok {
		return cached.(bool)
	}
	out, err := exec.Command(path, "--version").Output()
	valid := err == nil && strings.Contains(strings.ToLower(string(out)), "ast-grep")
	astGrepIdentityCache.Store(path, valid)
	return valid
}

func FindAstGrep() (string, error) {
	if v, ok := os.LookupEnv("AST_GREP_BIN"); ok {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" || trimmed == "__MISSING__" {
			return "", &NotRunError{Tool: "ast-grep", Reason: "AST_GREP_BIN marks ast-grep as missing"}
		}
		resolved, err := exec.LookPath(trimmed)
		if err != nil {
			return "", &NotRunError{Tool: "ast-grep", Reason: fmt.Sprintf("AST_GREP_BIN=%q is not executable: %v", v, err)}
		}
		return resolved, nil
	}
	for _, name := range []string{"ast-grep", "sg"} {
		if p, err := exec.LookPath(name); err == nil && isAstGrep(p) {
			return p, nil
		}
	}
	return "", &NotRunError{Tool: "ast-grep", Reason: "neither ast-grep nor sg found in PATH"}
}

var astGrepSuffixes = map[string]bool{
	".ts":  true,
	".tsx": true,
	".js":  true,
	".jsx": true,
	".mjs": true,
	".rs":  true,
	".py":  true,
}

func SupportsAstGrep(filePath string) bool {
	return astGrepSuffixes[fileSuffix(filePath)]
}

func fileSuffix(filePath string) string {
	base := filepath.Base(filePath)
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot+1 >= len(base) {
		return ""
	}
	return base[dot:]
}

func ListDecls(filePath, text string) ([]Decl, error) {
	suffix := fileSuffix(filePath)
	if suffix == ".go" {
		return listGoDecls(filePath, text)
	}
	if !astGrepSuffixes[suffix] {
		return nil, nil
	}
	bin, err := FindAstGrep()
	if err != nil {
		var nr *NotRunError
		if errors.As(err, &nr) {
			return nil, &NotRunError{Lang: suffix, Tool: nr.Tool, Reason: nr.Reason}
		}
		return nil, err
	}
	lang := langForSuffix(suffix)
	matches, err := runAstGrepStdin(bin, lang, text)
	if err != nil {
		return nil, err
	}
	return declsFromMatches(lang, matches), nil
}

func MatchesSymbol(declName, symbol string) bool {
	if declName == symbol {
		return true
	}
	if strings.Contains(symbol, "::") {
		return strings.TrimPrefix(symbol, "crate::") == declName
	}
	if strings.Contains(symbol, ".") {
		return false
	}
	short := declName
	if i := strings.LastIndex(short, "::"); i >= 0 {
		short = short[i+2:]
	}
	if i := strings.LastIndexByte(short, '.'); i >= 0 {
		short = short[i+1:]
	}
	return short == symbol
}
