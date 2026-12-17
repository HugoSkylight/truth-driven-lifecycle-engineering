package l4

import (
	"slices"
	"strings"
	"testing"
)

const ownedOwnership = `# 归属

## 运行载体闭集

| runtime | Root | 含义 |
|---|---|---|
| svc | ` + "`svc`" + ` | 多模块共用进程 |
| outer | ` + "`outer`" + ` | 外层进程 |
| inner | ` + "`outer/inner`" + ` | 嵌套在外层目录内的进程 |
| solo | ` + "`solo`" + ` | 单模块进程 |

## 承载登记表

| Carrier | Context | Capability | Runtime |
|---|---|---|---|
| alpha | alpha | - | svc |
| beta | beta | - | svc |
| delta | delta | - | outer |
| epsilon | epsilon | - | inner |
| zeta | zeta | - | solo |
`

func ownedModulePage(module string, owned ...string) string {
	var page strings.Builder
	page.WriteString("# " + module + "\n\n- **Carrier**: `" + module + "`\n\n## Ownership\n\n- **Owns**: 自有事实。\n- **Does not own**: 他人事实。\n\n## Module architecture\n\n逻辑组件。\n")
	if len(owned) > 0 {
		page.WriteString("\n| 归属 | 代码目录 |\n|---|---|\n")
		for _, p := range owned {
			page.WriteString("| owned | `" + p + "` |\n")
		}
	}
	return page.String()
}

func newOwnedFixture(t *testing.T) *repoFixture {
	t.Helper()
	fx := newRepoFixture(t)
	fx.write("docs/architecture/ownership.md", ownedOwnership)
	pages := map[string][]string{
		"alpha": {"<Root>/internal/alpha/**"},
		"beta":  {"<Root>/internal/alpha/beta/**"},
		"zeta":  {"<Root>/core/**"},
	}
	for _, module := range []string{"alpha", "beta", "delta", "epsilon", "zeta"} {
		fx.write("docs/architecture/modules/"+module+".md", ownedModulePage(module, pages[module]...))
		contract := strings.NewReplacer("`sample`", "`"+module+"`", "`sample-module`", "`"+module+"`").Replace(fixtureContract)
		fx.write("docs/contracts/"+module+"/"+module+"-contract.md", contract)
	}
	return fx
}

func productionSelected(t *testing.T, fx *repoFixture, base string) []string {
	t.Helper()
	calc, err := CalculateScope(fx.root, base, ScopeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return sortedSetKeys(calc.ProductionAffected)
}

func TestProductionChangeSelectsDeclaredOwner(t *testing.T) {
	cases := []struct {
		name string
		path string
		want []string
	}{
		{"shared runtime selects only the declaring module", "svc/internal/alpha/a.go", []string{"alpha/FT-01"}},
		{"nested declaration wins over its parent directory", "svc/internal/alpha/beta/b.go", []string{"beta/FT-01"}},
		{"undeclared path in shared runtime selects no module", "svc/cmd/main.go", nil},
		{"single-module runtime falls back to its Root", "outer/x.go", []string{"delta/FT-01"}},
		{"nested runtime Root wins over the outer Root", "outer/inner/y.go", []string{"epsilon/FT-01"}},
		{"path outside the declaration of a single-module runtime", "solo/tools/z.go", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newOwnedFixture(t)
			base := fx.baseline()
			fx.write(tc.path, "package x\n")
			if got := productionSelected(t, fx, base); !slices.Equal(got, tc.want) {
				t.Fatalf("ProductionAffected for %s = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestCarrierPrefixesStayRuntimeWideWithOwnedDeclaration(t *testing.T) {
	fx := newOwnedFixture(t)
	prefixes, err := CarrierPrefixes(fx.root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(prefixes["alpha"], "svc/**") {
		t.Fatalf("CarrierPrefixes[alpha] = %v, want svc/**", prefixes["alpha"])
	}
}

func TestSharedRuntimeModuleWithoutOwnedDeclarationIsAnError(t *testing.T) {
	fx := newOwnedFixture(t)
	fx.write("docs/architecture/modules/beta.md", ownedModulePage("beta"))
	base := fx.baseline()
	fx.write("svc/internal/alpha/a.go", "package alpha\n")
	_, err := CalculateScope(fx.root, base, ScopeOptions{})
	if err == nil || !strings.Contains(err.Error(), "beta") || strings.Contains(err.Error(), "alpha (") {
		t.Fatalf("expected error naming only beta, got %v", err)
	}
}
