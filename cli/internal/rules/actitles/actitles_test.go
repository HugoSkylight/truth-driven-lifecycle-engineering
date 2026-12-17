package actitles_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/cli"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/actitles"
)

const sampleStory = `# US-0001 示例故事

## 3. C3 Confirmation

| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |
|---|---|---|---|---|
| AC-01 | 提交订单 | 库存充足 | 确认订单 | 显示订单号 |
| AC-02 | 缺货提示 | 库存不足 | 确认订单 | 显示缺货商品 |

| EX ID | AC | 前置 | 动作 | 结果 |
|---|---|---|---|---|
| EX-01 | AC-02 | 单件商品缺货 | 确认订单 | 显示缺货商品名 |
`

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

func runGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func seedRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "docs/user-story/US-0001-sample.md", sampleStory)
	return root
}

func findingKinds(t *testing.T, root, against string) []string {
	t.Helper()
	findings, err := actitles.Scan(root, against)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	out := make([]string, len(findings))
	for i, f := range findings {
		out[i] = f.Kind
	}
	return out
}

func TestValidTitlesAndExemptionsPass(t *testing.T) {
	root := seedRepo(t)
	writeFile(t, root, "docs/contracts/m/c-contract.md", strings.Join([]string{
		"| FT-01 | `US-0001/AC-01`〔提交订单〕; `US-0001/EX-01`〔缺货提示〕 | ok |",
		"| `US-0001/AC-01` | 锚点列保持裸 ID，正文引用 `US-0001/AC-02`〔缺货提示〕 |",
		"未知引用 `US-9999/AC-99` 不报错。",
	}, "\n")+"\n")
	writeFile(t, root, "docs/user-story/US-0002-other.md", "Story 内跨引用 `US-0001/AC-01` 免检。\n")

	if kinds := findingKinds(t, root, ""); len(kinds) != 0 {
		t.Fatalf("expected 0 findings, got %v", kinds)
	}
}

func TestDetectsMissingMismatchNestedIDAndAnchorCell(t *testing.T) {
	root := seedRepo(t)
	writeFile(t, root, "docs/domain/sample.md", strings.Join([]string{
		"- 缺少标题：`US-0001/AC-01`",
		"- 错标题：`US-0001/AC-02`〔旧规则名〕",
		"- 含内嵌 ID：`US-0001/EX-01`〔AC-02 缺货提示〕",
		"- 含内嵌 EX ID：`US-0001/EX-01`〔EX-01 缺货提示〕",
		"| `US-0001/AC-01`〔提交订单〕 | 锚点列误加标题 |",
	}, "\n")+"\n")

	got := findingKinds(t, root, "")
	want := []string{"missing", "mismatch", "nested-id", "nested-id", "anchor-cell"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
}

func TestUnsafeStoryRuleNamesRejectedAndWithheldFromFix(t *testing.T) {
	for _, bad := range []string{"规则〔非法〕", "规则〕非法", "含 AC-02 编号", "含 EX-01 编号", "重试 AC-０２"} {
		t.Run(bad, func(t *testing.T) {
			root := seedRepo(t)
			writeFile(t, root, "docs/user-story/US-0001-sample.md", strings.Replace(sampleStory, "缺货提示", bad, 1))
			writeFile(t, root, "docs/domain/sample.md", "引用 `US-0001/AC-02`\n")

			findings, err := actitles.Scan(root, "")
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			if len(findings) != 1 || findings[0].Kind != "unsafe-rule-name" || findings[0].Path != "docs/user-story/US-0001-sample.md" || findings[0].Line != 8 {
				t.Fatalf("unexpected findings: %+v", findings)
			}

			rewritten, err := actitles.Fix(root, "")
			if err != nil {
				t.Fatalf("Fix failed: %v", err)
			}
			if len(rewritten) != 0 {
				t.Fatalf("unsafe title must not be written downstream, rewrote %v", rewritten)
			}
		})
	}
}

func TestCanonicalStoryTableNotOverriddenByIllustrativeTable(t *testing.T) {
	root := t.TempDir()
	storyWithIllustrative := sampleStory + strings.Join([]string{
		"",
		"### 示意对照表",
		"",
		"| AC ID | 规则名 | 备注 |",
		"|---|---|---|",
		"| AC-01 | 非规范覆盖名 | 示意 |",
		"",
		"## 4. 补充说明",
		"",
		"| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |",
		"|---|---|---|---|---|",
		"| AC-01 | 节外伪造名 | a | b | c |",
	}, "\n") + "\n"
	writeFile(t, root, "docs/user-story/US-0001-sample.md", storyWithIllustrative)
	writeFile(t, root, "docs/domain/sample.md", "引用 `US-0001/AC-01`\n")

	rewritten, err := actitles.Fix(root, "")
	if err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	if len(rewritten) != 1 {
		t.Fatalf("rewritten = %v, want 1 file", rewritten)
	}
	want := "引用 `US-0001/AC-01`〔提交订单〕\n"
	if got := readFile(t, root, "docs/domain/sample.md"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSymlinksOutsideRepoAndIntoStoriesAreSkipped(t *testing.T) {
	root := seedRepo(t)
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "shared.md")
	outsideOrig := "仓外引用 `US-0001/AC-01`\n"
	if err := os.WriteFile(outsideFile, []byte(outsideOrig), 0o644); err != nil {
		t.Fatal(err)
	}
	storyCopy := readFile(t, root, "docs/user-story/US-0001-sample.md") + "\n引用 `US-0001/AC-01`\n"
	writeFile(t, root, "docs/user-story/US-0001-sample.md", storyCopy)

	if err := os.MkdirAll(filepath.Join(root, "docs", "domain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(root, "docs", "domain", "outside-link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "docs", "user-story", "US-0001-sample.md"), filepath.Join(root, "docs", "domain", "story-link.md")); err != nil {
		t.Fatal(err)
	}

	if findings, err := actitles.Scan(root, ""); err != nil || len(findings) != 0 {
		t.Fatalf("symlinks must be skipped by Scan, got findings=%+v err=%v", findings, err)
	}
	if rewritten, err := actitles.Fix(root, ""); err != nil || len(rewritten) != 0 {
		t.Fatalf("symlinks must be skipped by Fix, got rewritten=%v err=%v", rewritten, err)
	}
	gotOutside, err := os.ReadFile(outsideFile)
	if err != nil || string(gotOutside) != outsideOrig {
		t.Fatalf("outside symlink target was modified: got=%q err=%v", string(gotOutside), err)
	}
	if gotStory := readFile(t, root, "docs/user-story/US-0001-sample.md"); gotStory != storyCopy {
		t.Fatalf("story symlink target was modified: got=%q", gotStory)
	}
}

func TestLineEndingsPreservedAndConsistentBetweenScanAndFix(t *testing.T) {
	t.Run("mixed-clean-no-write", func(t *testing.T) {
		root := seedRepo(t)
		orig := "line1\r\nline2\nno-newline"
		writeFile(t, root, "docs/domain/mixed.md", orig)
		rewritten, err := actitles.Fix(root, "")
		if err != nil || len(rewritten) != 0 {
			t.Fatalf("clean mixed-ending file must not be rewritten: %v err=%v", rewritten, err)
		}
		if got := readFile(t, root, "docs/domain/mixed.md"); got != orig {
			t.Fatalf("got %q, want %q", got, orig)
		}
	})

	t.Run("crlf-mixed-and-cr-fix-parity", func(t *testing.T) {
		root := seedRepo(t)
		writeFile(t, root, "docs/domain/crlf.md", "a `US-0001/AC-01`\r\nb `US-0001/AC-02`")
		writeFile(t, root, "docs/domain/mixed.md", "keep\r\nfix `US-0001/AC-01`\nlast `US-0001/AC-02`")
		writeFile(t, root, "docs/domain/cr.md", "head\r| `US-0001/AC-01`〔提交订单〕 | body `US-0001/AC-02` |")

		rewritten, err := actitles.Fix(root, "")
		if err != nil || len(rewritten) != 3 {
			t.Fatalf("expected 3 rewritten files, got %v err=%v", rewritten, err)
		}
		if got, want := readFile(t, root, "docs/domain/crlf.md"), "a `US-0001/AC-01`〔提交订单〕\r\nb `US-0001/AC-02`〔缺货提示〕"; got != want {
			t.Fatalf("crlf got %q, want %q", got, want)
		}
		if got, want := readFile(t, root, "docs/domain/mixed.md"), "keep\r\nfix `US-0001/AC-01`〔提交订单〕\nlast `US-0001/AC-02`〔缺货提示〕"; got != want {
			t.Fatalf("mixed got %q, want %q", got, want)
		}
		if got, want := readFile(t, root, "docs/domain/cr.md"), "head\r| `US-0001/AC-01` | body `US-0001/AC-02`〔缺货提示〕 |"; got != want {
			t.Fatalf("cr got %q, want %q", got, want)
		}
		if kinds := findingKinds(t, root, ""); len(kinds) != 0 {
			t.Fatalf("expected 0 findings after fixing CRLF/mixed/CR files, got %v", kinds)
		}
	})
}

func TestUnicodeDigitReferencesDetected(t *testing.T) {
	root := t.TempDir()
	story := strings.Replace(sampleStory, "| AC-01 |", "| AC-０１ |", 1)
	writeFile(t, root, "docs/user-story/US-0001-sample.md", story)
	writeFile(t, root, "docs/domain/sample.md", "引用 `US-0001/AC-０１`\n")

	if kinds := findingKinds(t, root, ""); strings.Join(kinds, ",") != "missing" {
		t.Fatalf("expected Unicode digit AC ref to be flagged missing, got %v", kinds)
	}
}

func TestInvalidUTF8FailsWithExit2AndLeavesDownstreamUntouched(t *testing.T) {
	root := seedRepo(t)
	badStory := append([]byte(sampleStory), 0xff, 0xfe, '\n')
	if err := os.WriteFile(filepath.Join(root, "docs", "user-story", "US-0001-sample.md"), badStory, 0o644); err != nil {
		t.Fatal(err)
	}
	downstreamOrig := "引用 `US-0001/AC-01`\n"
	writeFile(t, root, "docs/domain/sample.md", downstreamOrig)

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "ac-titles", "--repo", root, "--fix", "--json"}, &out, &errBuf)
	if code != cli.ExitError || errBuf.Len() != 0 {
		t.Fatalf("expected exit 2 json error, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || !strings.Contains(rep.Error, "docs/user-story/US-0001-sample.md") {
		t.Fatalf("unexpected error report: %q err=%v", out.String(), err)
	}
	if got := readFile(t, root, "docs/domain/sample.md"); got != downstreamOrig {
		t.Fatalf("downstream file must remain untouched on UTF-8 error, got %q", got)
	}
}

func TestFixIsIdempotentAndHandlesAnchorCellAndEX(t *testing.T) {
	root := seedRepo(t)
	writeFile(t, root, "docs/domain/sample.md", strings.Join([]string{
		"| `US-0001/AC-01`〔提交订单〕 | 引用 `US-0001/AC-02` 与 `US-0001/EX-01`〔旧标题〕 |",
		"裸引用 US-0001/AC-01 和未知 `US-9999/AC-01`",
	}, "\n")+"\n")

	rewritten, err := actitles.Fix(root, "")
	if err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	if len(rewritten) != 1 || rewritten[0] != "docs/domain/sample.md" {
		t.Fatalf("rewritten = %v, want [docs/domain/sample.md]", rewritten)
	}
	want := strings.Join([]string{
		"| `US-0001/AC-01` | 引用 `US-0001/AC-02`〔缺货提示〕 与 `US-0001/EX-01`〔缺货提示〕 |",
		"裸引用 US-0001/AC-01〔提交订单〕 和未知 `US-9999/AC-01`",
	}, "\n") + "\n"
	if got := readFile(t, root, "docs/domain/sample.md"); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if kinds := findingKinds(t, root, ""); len(kinds) != 0 {
		t.Fatalf("expected 0 findings after Fix, got %v", kinds)
	}
	rewritten2, err := actitles.Fix(root, "")
	if err != nil || len(rewritten2) != 0 {
		t.Fatalf("Fix not idempotent: rewrote %v, err=%v", rewritten2, err)
	}
}

func TestIncrementalAgainstWidensWhenStoryChangesAndRejectsBadRefs(t *testing.T) {
	root := seedRepo(t)
	writeFile(t, root, "docs/domain/a.md", "基线旧缺标题 `US-0001/AC-01`\n")
	writeFile(t, root, "docs/domain/b.md", "正常 `US-0001/AC-01`〔提交订单〕\n")
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.name", "Test")
	runGit(t, root, "config", "user.email", "test@example.invalid")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")
	base := runGit(t, root, "rev-parse", "HEAD")

	for _, badRef := range []string{"--independent", "nonexistent-ref-xyz"} {
		var out, errBuf bytes.Buffer
		code := cli.Execute([]string{"verify", "ac-titles", "--repo", root, "--against=" + badRef, "--json"}, &out, &errBuf)
		if code != cli.ExitError || errBuf.Len() != 0 {
			t.Fatalf("against=%q expected exit 2 json error, got code=%d out=%q err=%q", badRef, code, out.String(), errBuf.String())
		}
		var rep report.Report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || rep.Error == "" {
			t.Fatalf("against=%q unexpected json report: %q err=%v", badRef, out.String(), err)
		}
	}

	writeFile(t, root, "docs/domain/b.md", "正常 `US-0001/AC-01`〔提交订单〕 补充说明\n")
	if kinds := findingKinds(t, root, base); len(kinds) != 0 {
		t.Fatalf("expected 0 incremental findings on untouched a.md, got %v", kinds)
	}

	writeFile(t, root, "docs/user-story/US-0001-sample.md", strings.Replace(sampleStory, "提交订单", "确认订单", 1))
	findings, err := actitles.Scan(root, base)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(findings) != 2 ||
		findings[0].Path != "docs/domain/a.md" || findings[0].Kind != "missing" ||
		findings[1].Path != "docs/domain/b.md" || findings[1].Kind != "mismatch" {
		t.Fatalf("expected widened scan to flag a.md(missing) and b.md(mismatch), got %+v", findings)
	}
}

func TestCLITextJSONAndFixFlagsNeverLeakAcrossFailedExecute(t *testing.T) {
	root := seedRepo(t)
	orig := "引用 `US-0001/AC-01`\n"
	writeFile(t, root, "docs/domain/sample.md", orig)

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "ac-titles", "--repo", root, "--fix", "unexpected-arg"}, &out, &errBuf)
	if code != cli.ExitError {
		t.Fatalf("expected exit 2 on extra arg, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "ac-titles", "--repo", root}, &out, &errBuf)
	if code != cli.ExitViolations {
		t.Fatalf("fix flag leaked after failed NoArgs Execute: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if got := readFile(t, root, "docs/domain/sample.md"); got != orig {
		t.Fatalf("read-only Execute after failed --fix modified file: got=%q", got)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "ac-titles", "--repo", root, "--json"}, &out, &errBuf)
	if code != cli.ExitViolations || errBuf.Len() != 0 {
		t.Fatalf("expected exit 1 json report, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || len(rep.Violations) != 1 || rep.Violations[0].Rule != "ac-titles.missing" {
		t.Fatalf("unexpected json report: %q err=%v", out.String(), err)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "ac-titles", "--repo", root, "--fix"}, &out, &errBuf)
	if code != cli.ExitOK || !strings.Contains(out.String(), "rewrote 1 file(s)") || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("expected --fix pass, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	writeFile(t, root, "docs/domain/sample.md", orig)
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "ac-titles", "--repo", root}, &out, &errBuf)
	if code != cli.ExitViolations {
		t.Fatalf("fix flag leaked after successful --fix Execute: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
}

func TestHardlinkIsolationAndSymlinkStoryDirRejected(t *testing.T) {
	root := seedRepo(t)
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.md")
	orig := "硬链接引用 US-0001/AC-01\n"
	if err := os.WriteFile(outsideFile, []byte(orig), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	inRepo := filepath.Join(root, "docs", "domain", "linked.md")
	if err := os.MkdirAll(filepath.Dir(inRepo), 0o755); err != nil {
		t.Fatalf("mkdir domain: %v", err)
	}
	if err := os.Link(outsideFile, inRepo); err != nil {
		t.Fatalf("hardlink: %v", err)
	}
	rewritten, err := actitles.Fix(root, "")
	if err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	if len(rewritten) != 1 || rewritten[0] != "docs/domain/linked.md" {
		t.Fatalf("unexpected rewritten: %v", rewritten)
	}
	outsideAfter, err := os.ReadFile(outsideFile)
	if err != nil {
		t.Fatalf("read outside: %v", err)
	}
	if string(outsideAfter) != orig {
		t.Fatalf("Fix mutated outside hardlink: %q", string(outsideAfter))
	}

	symRoot := t.TempDir()
	outsideStory := t.TempDir()
	writeFile(t, outsideStory, "US-0001-sample.md", sampleStory)
	if err := os.MkdirAll(filepath.Join(symRoot, "docs"), 0o755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.Symlink(outsideStory, filepath.Join(symRoot, "docs", "user-story")); err != nil {
		t.Fatalf("symlink user-story: %v", err)
	}
	if _, err := actitles.Scan(symRoot, ""); err == nil || !strings.Contains(err.Error(), "symlink directory") {
		t.Fatalf("expected symlink directory error for docs/user-story, got %v", err)
	}
}

func TestQualifiedEXCellRefBoundariesIndentedAnchorAndUnknownIDs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/user-story/US-0001-sample.md", strings.Replace(sampleStory, "| EX-01 | AC-02 |", "| EX-01 | `US-0001/AC-02` |", 1))
	doc := strings.Join([]string{
		"长编号 US-0001/AC-010 与前缀 XUS-0001/AC-01 保持原样",
		"未知引用 US-9999/EX-01〔AC-02 旧说明〕 不报错也不改写",
		"| `US-9999/AC-01`〔旧〕 | 未知首列锚点保持原样 |",
		"  | `US-0001/AC-01`〔多余标题〕 | 缩进首列锚点去掉标题 |",
		"完整 EX 父引用 US-0001/EX-01 补齐标题",
	}, "\n") + "\n"
	writeFile(t, root, "docs/domain/edge.md", doc)

	findings, err := actitles.Scan(root, "")
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(findings) != 2 || findings[0].Kind != "anchor-cell" || findings[1].Ref != "US-0001/EX-01" || findings[1].Kind != "missing" {
		t.Fatalf("expected only indented anchor-cell and US-0001/EX-01 missing, got %+v", findings)
	}

	if _, err := actitles.Fix(root, ""); err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	want := strings.Join([]string{
		"长编号 US-0001/AC-010 与前缀 XUS-0001/AC-01 保持原样",
		"未知引用 US-9999/EX-01〔AC-02 旧说明〕 不报错也不改写",
		"| `US-9999/AC-01`〔旧〕 | 未知首列锚点保持原样 |",
		"  | `US-0001/AC-01` | 缩进首列锚点去掉标题 |",
		"完整 EX 父引用 US-0001/EX-01〔缺货提示〕 补齐标题",
	}, "\n") + "\n"
	if got := readFile(t, root, "docs/domain/edge.md"); got != want {
		t.Fatalf("unexpected fixed content:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if after, err := actitles.Scan(root, ""); err != nil || len(after) != 0 {
		t.Fatalf("expected clean post-fix scan, got err=%v findings=%+v", err, after)
	}
}

func TestAnnotatedEXParentACAndPipeOmittedTableAnchorCell(t *testing.T) {
	root := seedRepo(t)
	story := strings.Replace(sampleStory, "| EX-01 | AC-02 |", "| EX-01 | AC-02（失败恢复） |", 1)
	writeFile(t, root, "docs/user-story/US-0001-sample.md", story)
	doc := strings.Join([]string{
		"锚点 | 说明",
		"---|---",
		"`US-0001/AC-01` | 无前导竖线表格首列保持裸 ID",
		"`US-0001/AC-02`〔旧标题〕 | 无前导竖线表格首列去掉标题",
		"",
		"US-0001/AC-01 | 非表格正文仍需补齐标题",
		"带说明 EX 父引用 US-0001/EX-01",
	}, "\n") + "\n"
	writeFile(t, root, "docs/domain/pipe-omitted.md", doc)

	findings, err := actitles.Scan(root, "")
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(findings) != 3 ||
		findings[0].Line != 4 || findings[0].Kind != "anchor-cell" ||
		findings[1].Line != 6 || findings[1].Kind != "missing" ||
		findings[2].Line != 7 || findings[2].Ref != "US-0001/EX-01" || findings[2].Kind != "missing" {
		t.Fatalf("unexpected findings: %+v", findings)
	}

	if _, err := actitles.Fix(root, ""); err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	want := strings.Join([]string{
		"锚点 | 说明",
		"---|---",
		"`US-0001/AC-01` | 无前导竖线表格首列保持裸 ID",
		"`US-0001/AC-02` | 无前导竖线表格首列去掉标题",
		"",
		"US-0001/AC-01〔提交订单〕 | 非表格正文仍需补齐标题",
		"带说明 EX 父引用 US-0001/EX-01〔缺货提示〕",
	}, "\n") + "\n"
	if got := readFile(t, root, "docs/domain/pipe-omitted.md"); got != want {
		t.Fatalf("unexpected fixed content:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if after, err := actitles.Scan(root, ""); err != nil || len(after) != 0 {
		t.Fatalf("expected clean post-fix scan, got err=%v findings=%+v", err, after)
	}
}

func TestAmbiguousEXParentCellAndPipeOmittedHeaderStayUntouched(t *testing.T) {
	root := seedRepo(t)
	story := strings.Replace(sampleStory, "| EX-01 | AC-02 |", "| EX-01 | AC-01/AC-02 |", 1)
	writeFile(t, root, "docs/user-story/US-0001-sample.md", story)
	doc := strings.Join([]string{
		"US-0001/AC-01 | 锚点说明",
		"---|---",
		"值 | 正文 US-0001/AC-02",
		"",
		"歧义父 AC 的实例 US-0001/EX-01 不补标题",
	}, "\n") + "\n"
	writeFile(t, root, "docs/domain/ambiguous.md", doc)

	findings, err := actitles.Scan(root, "")
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(findings) != 1 || findings[0].Line != 3 || findings[0].Ref != "US-0001/AC-02" || findings[0].Kind != "missing" {
		t.Fatalf("expected only the row-3 missing title, got %+v", findings)
	}
	if _, err := actitles.Fix(root, ""); err != nil {
		t.Fatalf("Fix failed: %v", err)
	}
	want := strings.Join([]string{
		"US-0001/AC-01 | 锚点说明",
		"---|---",
		"值 | 正文 US-0001/AC-02〔缺货提示〕",
		"",
		"歧义父 AC 的实例 US-0001/EX-01 不补标题",
	}, "\n") + "\n"
	if got := readFile(t, root, "docs/domain/ambiguous.md"); got != want {
		t.Fatalf("unexpected fixed content:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
