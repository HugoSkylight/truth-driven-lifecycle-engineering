package l4

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	fixtureRelContract = "docs/contracts/sample-module/sample-contract.md"

	fixtureContract = `# 示例 L4 Contract

## 1. 契约边界

- **Contract slug**: ` + "`sample`" + `
- **L3 module**: ` + "`sample-module`" + `
- **Seams**: ` + "`sample-module#read-view`" + `
- **Non-goals**: 不实现 ` + "`peer-module`" + ` 的写入面。
- **Implementation freedom**: 内部数据结构自由。

### 不变量与禁止漂移

- 读回与已提交结果一致。

## 2. 设计图

### 类图

` + "```mermaid" + `
classDiagram
    class View {
        <<seam>>
        +read() Result
    }
` + "```" + `

## 3. 验证账本

### FT

| ID | Seam 与上游锚点 | 规则与防线 |
|---|---|---|
| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |

### PBT

| ID | 不变量锚点 | ForAll | Hold |
|---|---|---|---|
`

	fixtureModule = `# 示例模块

- **Carrier**: ` + "`sample-module`" + `

## Ownership

| 类型 | 路径前缀 |
|---|---|
| owned | ` + "`src/**`" + ` |
| owned | ` + "`pkg/sample/**`" + ` |

## Seams

| Direction | Peer carrier | Seam | Value / Fact |
|---|---|---|---|
| produces | external:caller | read-view | 当前读回 |
`

	fixtureStory = `# US-0001 示例

| AC ID | 场景类型 | 验收 |
|---|---|---|
| AC-01 | Path | 读回一致 |
`

	fixtureTestSamplePy = `import unittest

class Sample(unittest.TestCase):
    def test_result(self):
        actual = 1
        self.assertEqual(actual, 1)

# @covers(sample/FT-01)
def test_full_mock_e2e():
    actual = 1
    assert actual == 1
`
)

type repoFixture struct {
	t        *testing.T
	root     string
	contract string
	claimed  string
}

func newRepoFixture(t *testing.T) *repoFixture {
	t.Helper()
	root := t.TempDir()
	f := &repoFixture{
		t:        t,
		root:     root,
		contract: filepath.Join(root, filepath.FromSlash(fixtureRelContract)),
	}
	f.write(fixtureRelContract, fixtureContract)
	f.write("docs/architecture/modules/sample-module.md", fixtureModule)
	f.write("docs/user-story/US-0001-sample.md", fixtureStory)
	f.write("src/sample/view.py", "class View:\n    def read(self):\n        return None\n")
	f.write("pkg/sample/test_sample.py", fixtureTestSamplePy)
	return f
}

func (f *repoFixture) write(rel, body string) string {
	f.t.Helper()
	full := filepath.Join(f.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		f.t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", rel, err)
	}
	return full
}

func (f *repoFixture) read(rel string) string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func (f *repoFixture) rewrite(oldStr, newStr string) {
	f.t.Helper()
	body := f.read(fixtureRelContract)
	if !strings.Contains(body, oldStr) {
		f.t.Fatalf("contract does not contain %q", oldStr)
	}
	f.write(fixtureRelContract, strings.Replace(body, oldStr, newStr, 1))
}

func (f *repoFixture) unclaim() {
	f.t.Helper()
	defRel := "pkg/sample/test_sample.py"
	body := f.read(defRel)
	f.write(defRel, strings.ReplaceAll(body, "# @covers(sample/FT-01)\n", ""))
	if f.claimed != "" {
		_ = os.Remove(f.claimed)
		f.claimed = ""
	}
}

func (f *repoFixture) claim(rel, source string, checks ...string) string {
	f.t.Helper()
	f.unclaim()
	if len(checks) == 0 {
		checks = []string{"FT-01"}
	}
	ext := filepath.Ext(rel)
	marker := "#"
	if ext == ".go" || ext == ".rs" || ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".mjs" {
		marker = "//"
	}
	ids := make([]string, len(checks))
	for i, c := range checks {
		ids[i] = "sample/" + c
	}
	content := strings.ReplaceAll(source, "{covers}", marker+" @covers("+strings.Join(ids, ", ")+")")
	p := f.write(rel, content)
	f.claimed = p
	return p
}

func (f *repoFixture) git(args ...string) string {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Harness Test", "-c", "user.email=harness@example.invalid"}, args...)...)
	cmd.Dir = f.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func (f *repoFixture) baseline() string {
	f.t.Helper()
	f.git("init", "-q", "-b", "master")
	f.git("add", ".")
	f.git("commit", "-qm", "fixture")
	return f.git("rev-parse", "HEAD")
}

func containsSubstring(items []string, needle string) bool {
	for _, item := range items {
		if strings.Contains(item, needle) {
			return true
		}
	}
	return false
}
