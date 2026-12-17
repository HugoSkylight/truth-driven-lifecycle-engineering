package outcome_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/cli"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/outcome"
)

const (
	fixtureMission = "# Mission\n\nHelp shoppers place orders and confirm what they bought.\n"
	fixtureOutcome = `# OC-0001:买家确认下单结果

| 结果编号 | ` + "`OC-0001`" + ` |
| 使命引用 | [` + "`MIS-ACME-ORDERS-001@1.0`" + `](../MISSION.md) |

## 1. 谁
买家从购物车提交订单。

## 2. 当前怎样
买家提交后偶尔看不到订单确认。

## 3. 目标怎样
买家提交后看到订单编号和商品明细。

## 4. 如何计算
以显示确认的订单数除以有效提交数。

## 5. 何时达标
每周至少 99% 的有效提交显示订单确认。

## 6. 绝不能牺牲什么
同一次提交只创建一张订单。
`
	fixtureJourney = `# UJ-01:提交订单

## 1. 基本信息
| 使命引用 | [` + "`MIS-ACME-ORDERS-001@1.0`" + `](../MISSION.md) |
| 关联 Outcome | [` + "`OC-0001`" + `](../outcome/OC-0001-orders.md) |

## 2. 旅程边界
起点与终点可观察。

## 3. 业务流程图与决策点

` + "```mermaid" + `
flowchart TD
    S01["UJ-01.S01 提交购物车"] --> D01{"UJ-01.D01 库存充足?"}
    D01 -->|是| S02["UJ-01.S02 查看订单确认"]
    D01 -->|否| S01
` + "```" + `

| 节点 | 类型 | 说明 |
|---|---|---|
| ` + "`UJ-01.S01`" + ` | step | 买家提交购物车 |
| ` + "`UJ-01.D01`" + ` | decision | 库存是否充足 |
| ` + "`UJ-01.S02`" + ` | step | 买家查看订单确认 |

## 4. Outcome 对齐
| Outcome | 受影响节点 | 可观察的用户行为信号 |
|---|---|---|
| ` + "`OC-0001`" + ` | ` + "`UJ-01.S01`、`UJ-01.D01`、`UJ-01.S02`" + ` | 买家提交购物车 |
`
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "docs/MISSION.md", fixtureMission)
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", fixtureOutcome)
	writeFile(t, root, "docs/user-journey/01-checkout.md", fixtureJourney)
	writeFile(t, root, "docs/outcome/README.md", "# Outcomes\nOC-0001\n")
	writeFile(t, root, "docs/user-journey/README.md", "# Journeys\nUJ-01\n")
	return root
}

func verifyMsgs(t *testing.T, root string) []string {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	vs, err := outcome.Verify(root, cfg, "")
	if err != nil {
		t.Fatalf("outcome.Verify failed: %v", err)
	}
	msgs := make([]string, len(vs))
	for i, v := range vs {
		msgs[i] = v.Msg
	}
	return msgs
}

func journeyMsgs(t *testing.T, journey string) []string {
	t.Helper()
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/user-journey/01-checkout.md", journey)
	return verifyMsgs(t, root)
}

func hasSubstring(msgs []string, sub string) bool {
	for _, m := range msgs {
		if strings.Contains(m, sub) {
			return true
		}
	}
	return false
}

func TestFixtureWithoutDownstreamLayersPasses(t *testing.T) {
	root := makeFixtureRoot(t)
	if msgs := verifyMsgs(t, root); len(msgs) != 0 {
		t.Fatalf("expected clean, got %v", msgs)
	}
}

func TestMissingMissionAndLayerDirectoriesAreReported(t *testing.T) {
	msgs := verifyMsgs(t, t.TempDir())
	for _, want := range []string{
		"docs/MISSION.md is missing",
		"docs/outcome directory is missing",
		"docs/user-journey directory is missing",
	} {
		if !hasSubstring(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}
}

func TestInvalidFilenameAndMalformedH1AreNotSkipped(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/outcome/OC-0002-Bad_Name.md", strings.ReplaceAll(fixtureOutcome, "OC-0001", "OC-0002"))
	writeFile(t, root, "docs/user-journey/02-other.md", strings.Replace(fixtureJourney, "# UJ-01", "# UJ-99", 1))
	writeFile(t, root, "docs/user-journey/03-malformed.md", "not an H1\n")
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "invalid filename") {
		t.Fatalf("expected invalid filename in %v", msgs)
	}
	if !hasSubstring(msgs, "missing or malformed H1") {
		t.Fatalf("expected malformed H1 in %v", msgs)
	}
	if !hasSubstring(msgs, "docs/user-journey/02-other.md H1 must use UJ-02") {
		t.Fatalf("expected H1 mismatch in %v", msgs)
	}
}

func TestDuplicateIDAndUncoveredOutcomeAreReported(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/outcome/OC-0001-other.md", fixtureOutcome)
	writeFile(t, root, "docs/outcome/OC-0002-other.md", strings.ReplaceAll(fixtureOutcome, "OC-0001", "OC-0002"))
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "Duplicate Outcome ID OC-0001") {
		t.Fatalf("expected duplicate outcome in %v", msgs)
	}
	if !hasSubstring(msgs, "OC-0002 must be referenced by at least one Journey") {
		t.Fatalf("expected unreferenced outcome in %v", msgs)
	}
}

func TestCodeLineAndL3PathLeakageIsReported(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", fixtureOutcome+"\nSee cmd/demo/main.go and docs/domain/example.md.\n")
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "must not reference code paths or line numbers") {
		t.Fatalf("expected line ref violation in %v", msgs)
	}
	if !hasSubstring(msgs, "must not reference L3 paths") {
		t.Fatalf("expected L3 path violation in %v", msgs)
	}
}

func TestTSXCodePathLeakageIsReported(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", fixtureOutcome+"\nSee src/view.tsx.\n")
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "must not reference code paths or line numbers") {
		t.Fatalf("expected .tsx path violation in %v", msgs)
	}
}

func TestCustomSourceRootsFromProjectConfig(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/.ssot.json", `{"source_roots": ["backend"]}`)
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", fixtureOutcome+"\nSee backend/handler.go.\n")
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "code paths or line numbers") {
		t.Fatalf("expected code path violation in %v", msgs)
	}
}

func TestMissingRequiredSectionIsRejected(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(fixtureJourney, "## 3. 业务流程图与决策点\n", "", 1))
	if !hasSubstring(msgs, "must include ## 3. 业务流程图与决策点") {
		t.Fatalf("expected missing section in %v", msgs)
	}
}

func TestMissingMissionLinkAndNodeTableHeaderAreRejected(t *testing.T) {
	j := strings.Replace(fixtureJourney, "../MISSION.md", "../README.md", 1)
	j = strings.Replace(j, "| 节点 | 类型 | 说明 |", "| 节点 | 类型 |", 1)
	msgs := journeyMsgs(t, j)
	if !slices.Contains(msgs, "UJ-01 must link directly to Mission") {
		t.Fatalf("expected mission link violation in %v", msgs)
	}
	if !hasSubstring(msgs, "missing `| 节点 | 类型 | 说明 |` header") {
		t.Fatalf("expected missing table header in %v", msgs)
	}
}

func TestLegacyFourColumnNodeTableIsRejected(t *testing.T) {
	legacyHeader := journeyMsgs(t, strings.Replace(
		fixtureJourney,
		"| 节点 | 类型 | 说明 |\n|---|---|---|",
		"| 节点 | 类型 | 说明 | 结局 |\n|---|---|---|---|",
		1,
	))
	if !hasSubstring(legacyHeader, "missing `| 节点 | 类型 | 说明 |` header") {
		t.Fatalf("expected legacy header rejection in %v", legacyHeader)
	}

	fourColRow := journeyMsgs(t, strings.Replace(
		fixtureJourney,
		"| `UJ-01.S01` | step | 买家提交购物车 |",
		"| `UJ-01.S01` | step | 买家提交购物车 | 进入判断 |",
		1,
	))
	if !slices.Contains(fourColRow, "UJ-01 node table has malformed row UJ-01.S01") {
		t.Fatalf("expected 4-col row rejection in %v", fourColRow)
	}
}

func TestNodeWithoutOutcomeAlignmentIsRejected(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(fixtureJourney, "`UJ-01.S01`、`UJ-01.D01`、`UJ-01.S02`", "`UJ-01.S01`、`UJ-01.S02`", 1))
	if !slices.Contains(msgs, "UJ-01.D01 must map at least one Outcome") {
		t.Fatalf("expected unmapped node violation in %v", msgs)
	}
}

func TestNodeTableAndDiagramMustAgree(t *testing.T) {
	missingRow := journeyMsgs(t, strings.Replace(fixtureJourney, "| `UJ-01.S02` | step | 买家查看订单确认 |\n", "", 1))
	if !hasSubstring(missingRow, "Mermaid node UJ-01.S02 is missing from the node table") {
		t.Fatalf("expected missing table row in %v", missingRow)
	}

	wrongShape := journeyMsgs(t, strings.Replace(fixtureJourney, `D01{"UJ-01.D01 库存充足?"}`, `D01["UJ-01.D01 库存充足?"]`, 1))
	if !hasSubstring(wrongShape, "Mermaid node UJ-01.D01 must use") {
		t.Fatalf("expected wrong shape in %v", wrongShape)
	}

	wrongKind := journeyMsgs(t, strings.Replace(fixtureJourney, "| `UJ-01.D01` | decision |", "| `UJ-01.D01` | step |", 1))
	if !hasSubstring(wrongKind, "node UJ-01.D01 type must be decision") {
		t.Fatalf("expected wrong kind in %v", wrongKind)
	}
}

func TestJourneyMustNotReferenceUserStory(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(fixtureJourney, "起点与终点可观察。", "起点由 US-0101 实现。", 1))
	if !hasSubstring(msgs, "must not reference downstream ID US-0101") {
		t.Fatalf("expected downstream ID violation in %v", msgs)
	}
}

func TestJourneyRequiresOneFlowchartTD(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(fixtureJourney, "flowchart TD", "flowchart LR", 1))
	if !slices.Contains(msgs, "UJ-01 Mermaid must be flowchart TD") {
		t.Fatalf("expected flowchart TD violation in %v", msgs)
	}
}

func TestDecisionNodeRequiresAtLeastTwoOutgoingBranches(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(fixtureJourney, "    D01 -->|否| S01\n", "", 1))
	if !hasSubstring(msgs, "decision node UJ-01.D01 must have at least 2 outgoing branches") {
		t.Fatalf("expected branch violation in %v", msgs)
	}
}

func TestFourColumnSeparatorRowIsRejected(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(
		fixtureJourney,
		"| 节点 | 类型 | 说明 |\n|---|---|---|",
		"| 节点 | 类型 | 说明 |\n|---|---|---|---|",
		1,
	))
	if !slices.Contains(msgs, "UJ-01 node table has malformed row |---|---|---|---|") {
		t.Fatalf("expected 4-col separator rejection in %v", msgs)
	}
}

func TestUnicodeWordBoundaryDoesNotMatchCJKAdjacentID(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/MISSION.md", fixtureMission+"\n中文中OC-0001不是引用。\n")
	if msgs := verifyMsgs(t, root); len(msgs) != 0 {
		t.Fatalf("expected 中OC-0001 not to match downstream ID, got %v", msgs)
	}
}

func TestHeadingInsideCodeFenceDoesNotTerminateSection(t *testing.T) {
	root := makeFixtureRoot(t)
	withFence := strings.Replace(
		fixtureOutcome,
		"买家提交后偶尔看不到订单确认。",
		"```markdown\n## 2. 当前怎样\n```\n实际说明仍在节内。",
		1,
	)
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", withFence)
	if msgs := verifyMsgs(t, root); len(msgs) != 0 {
		t.Fatalf("expected fenced heading ignored, got %v", msgs)
	}
}

func TestEscapedPipeInNodeTableCellIsAccepted(t *testing.T) {
	msgs := journeyMsgs(t, strings.Replace(
		fixtureJourney,
		"| `UJ-01.S01` | step | 买家提交购物车 |",
		"| `UJ-01.S01` | step | 买家首次提交 \\| 重试提交 |",
		1,
	))
	if len(msgs) != 0 {
		t.Fatalf("expected escaped pipe accepted in GFM table, got %v", msgs)
	}
}

func TestCLITextJSONAndExitCodes(t *testing.T) {
	root := makeFixtureRoot(t)

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "outcome", "--repo", root, "--against", "origin/master"}, &out, &errBuf)
	if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-outcome verification clean." || errBuf.Len() != 0 {
		t.Fatalf("clean text run failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "outcome", "--repo", root, "--json"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("clean json run failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v (%q)", err, out.String())
	}
	if rep.Schema != report.Schema || rep.Command != "verify outcome" || !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("unexpected clean report: %+v", rep)
	}

	writeFile(t, root, "docs/MISSION.md", fixtureMission+"\nReferences OC-0001.\n")
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "outcome", "--repo", root}, &out, &errBuf)
	if code != cli.ExitViolations || out.Len() != 0 || !strings.Contains(errBuf.String(), "FAIL: to-outcome verification found violations:\n  - Mission must not reference downstream ID OC-0001\n") {
		t.Fatalf("violation text run failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "outcome", "--repo", root, "--json"}, &out, &errBuf)
	if code != cli.ExitViolations || errBuf.Len() != 0 {
		t.Fatalf("violation json run failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	rep = report.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid violation json: %v", err)
	}
	if rep.OK || len(rep.Violations) != 1 || rep.Violations[0].Msg != "Mission must not reference downstream ID OC-0001" {
		t.Fatalf("unexpected violation report: %+v", rep)
	}

	writeFile(t, root, "docs/.ssot.json", "{invalid-json")
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "outcome", "--repo", root, "--json"}, &out, &errBuf)
	if code != cli.ExitError || errBuf.Len() != 0 {
		t.Fatalf("bad config json run failed: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	rep = report.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid error json: %v", err)
	}
	if rep.OK || rep.Error == "" {
		t.Fatalf("unexpected error report: %+v", rep)
	}
}

func TestSecondMalformedJourneyTableIsNotIgnored(t *testing.T) {
	second := "\n| 节点 | 类型 | 说明 | 额外 |\n|---|---|---|---|\n| `UJ-01.S01` | step | 重复节点 |\n"
	journey := strings.Replace(fixtureJourney, "\n## 4. Outcome 对齐", second+"\n## 4. Outcome 对齐", 1)
	msgs := journeyMsgs(t, journey)
	if !slices.Contains(msgs, "UJ-01 node table has malformed row | 节点 | 类型 | 说明 | 额外 |") {
		t.Fatalf("expected malformed second header in %v", msgs)
	}
	if !slices.Contains(msgs, "UJ-01 node table defines UJ-01.S01 more than once") {
		t.Fatalf("expected duplicate from second table in %v", msgs)
	}
}
