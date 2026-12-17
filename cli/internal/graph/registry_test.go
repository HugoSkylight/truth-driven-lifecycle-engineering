package graph

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestComponentRegistrySelectsProductsWithoutSchemaOrDatabase(t *testing.T) {
	root := t.TempDir()
	regPath := filepath.Join(root, filepath.FromSlash(RegistryPath))
	if err := os.MkdirAll(filepath.Dir(regPath), 0o755); err != nil {
		t.Fatal(err)
	}
	content := `## 组件闭集
| Component | 含义 |
|---|---|
| document-store | 项目选择 |
| queue | 项目选择 |
## 承载登记表
| Carrier | Backing Components | External Providers |
|---|---|---|
| orders | document-store:orders_*, queue | none |
`
	if err := os.WriteFile(regPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	regs, errs := ReadRegistry(root)
	if len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
	wantBacking := []string{"document-store:orders_*", "queue"}
	if !slices.Equal(regs["orders"].BackingComponents, wantBacking) {
		t.Fatalf("backing=%v, want %v", regs["orders"].BackingComponents, wantBacking)
	}

	mutated := strings.Replace(content, "document-store:orders_*", "unregistered:orders_*", 1)
	if err := os.WriteFile(regPath, []byte(mutated), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errs = ReadRegistry(root)
	found := false
	for _, e := range errs {
		if strings.Contains(e.Detail, "unregistered component") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected unregistered component error, got %v", errs)
	}
}

func TestComponentRegistryValidationErrors(t *testing.T) {
	missingRoot := t.TempDir()
	_, errs := ReadRegistry(missingRoot)
	if len(errs) != 1 || errs[0].Detail != "missing carrier registration table" {
		t.Fatalf("missing file errs=%v", errs)
	}

	_, errs = ReadRegistryText("# Empty\n")
	if len(errs) != 1 || errs[0].Detail != "missing component registration columns" {
		t.Fatalf("missing cols errs=%v", errs)
	}

	body := `## 组件闭集
| Component | 含义 |
|---|---|
| postgresql | db |
| redis | cache |

## 承载登记表
| Carrier | Backing Components | External Providers |
|---|---|---|
| alpha | postgresql:app_*, none | - |
| alpha | postgresql:app_orders | bad:provider |
| malformed-only-two | col2 |
`
	_, errs = ReadRegistryText(body)
	details := make([]string, len(errs))
	for i, e := range errs {
		details[i] = e.Detail
	}
	for _, wantSub := range []string{
		"duplicate carrier alpha",
		"empty component cell must be explicit none",
		"none cannot accompany components",
		"overlapping backing namespaces",
		"invalid external provider 'bad:provider'",
		"malformed registration row",
	} {
		matched := false
		for _, d := range details {
			if strings.Contains(d, wantSub) {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("expected error containing %q in %v", wantSub, details)
		}
	}
}
