package story_test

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
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/story"
)

const (
	fixtureOutcome = `# OC-0001:下单成功

## 1. 谁
买家。
`
	fixtureJourney = `# UJ-01:下单成功

## 1. 基本信息
| 关联 Outcome | [` + "`OC-0001`" + `](../outcome/OC-0001-orders.md) |

## 3. 业务流程图与决策点

` + "```mermaid" + `
flowchart TD
    S01["UJ-01.S01 提交订单"] --> D01{"UJ-01.D01 库存充足?"}
    D01 -->|是| S02["UJ-01.S02 收到订单确认"]
    D01 -->|否| D02{"UJ-01.D02 商品已补货?"}
` + "```" + `

| 节点 | 类型 | 说明 |
|---|---|---|
| ` + "`UJ-01.S01`" + ` | step | 买家提交订单 |
| ` + "`UJ-01.D01`" + ` | decision | 库存是否充足 |
| ` + "`UJ-01.D02`" + ` | decision | 商品是否已补货 |
| ` + "`UJ-01.S02`" + ` | step | 买家收到订单确认 |
`
	fixturePathStory = `# US-0001:买家提交订单

## 1. C1 Card
**As a** 买家，**I want** 提交订单，**so that** 我能买到需要的商品。

- **关联 Outcome**:[` + "`OC-0001`" + `](../outcome/OC-0001-orders.md)

## 2. 旅程锚点与切分类型
| 切分类型 | 锚点 |
|---|---|
| Path | [` + "`UJ-01`" + `](../user-journey/01-checkout.md) |

## 3. C3 Confirmation

### Acceptance Criteria

| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |
|---|---|---|---|---|
| ` + "`AC-01`" + ` | 主路径 | 购物车含有商品且库存充足 | 买家提交订单 | 买家收到订单确认。 |
| ` + "`AC-02`" + ` | 规则 | 有商品缺货 | 买家尝试下单 | 买家看到缺货商品和数量 @UJ-01.D01。 |
`
	fixtureRuleStory = `# US-0002:买家重试下单

## 1. C1 Card
**As a** 买家，**I want** 重试下单，**so that** 我能买到已补货的商品。

- **关联 Outcome**:` + "`OC-0001`" + `

## 2. 旅程锚点与切分类型
| 切分类型 | 锚点 |
|---|---|
| Rule | ` + "`UJ-01.D02`" + ` |

## 3. C3 Confirmation

### Acceptance Criteria

| AC ID | 规则名 | 前置条件 | 触发 | 系统响应 |
|---|---|---|---|---|
| ` + "`AC-01`" + ` | 重试下单 | UJ-01.D02 商品已补货 | 买家重试下单 | 补货后买家收到订单确认。 |

### Concrete Examples

| EX ID | AC | Given | When | Then |
|---|---|---|---|---|
| ` + "`EX-01`" + ` | ` + "`AC-01`" + ` | UJ-01.D02 所需商品已补货两件 | 买家重试下单 | 显示订单确认 |
`
	fixtureReadme = "| Story | Name |\n|---|---|\n| `US-0001` | 下单 |\n| `US-0002` | 重试 |\n"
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
	writeFile(t, root, "docs/outcome/OC-0001-orders.md", fixtureOutcome)
	writeFile(t, root, "docs/user-journey/01-checkout.md", fixtureJourney)
	writeFile(t, root, "docs/user-story/US-0001-submit-order.md", fixturePathStory)
	writeFile(t, root, "docs/user-story/US-0002-retry-order.md", fixtureRuleStory)
	writeFile(t, root, "docs/user-story/README.md", fixtureReadme)
	return root
}

func verifyMsgs(t *testing.T, root string) []string {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	vs, err := story.Verify(root, cfg, "")
	if err != nil {
		t.Fatalf("story.Verify failed: %v", err)
	}
	msgs := make([]string, len(vs))
	for i, v := range vs {
		msgs[i] = v.Msg
	}
	return msgs
}

func writeStoryMsgs(t *testing.T, name, body string) []string {
	t.Helper()
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/user-story/"+name, body)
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

func TestLegalPathAndRuleStoriesPass(t *testing.T) {
	if msgs := verifyMsgs(t, makeFixtureRoot(t)); len(msgs) != 0 {
		t.Fatalf("expected clean, got %v", msgs)
	}
}

func TestMissingDirectoriesAreReported(t *testing.T) {
	msgs := verifyMsgs(t, t.TempDir())
	for _, want := range []string{
		"docs/user-story directory is missing",
		"docs/user-journey directory is missing",
		"docs/outcome directory is missing",
	} {
		if !hasSubstring(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}
}

func TestInvalidFilenameAndMalformedH1AreReported(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/user-story/01-legacy.md", strings.ReplaceAll(fixturePathStory, "US-0001", "US-0003"))
	writeFile(t, root, "docs/user-story/US-0004-bad.md", "not an H1\n")
	writeFile(t, root, "docs/user-story/US-0005-mismatch.md", strings.Replace(fixturePathStory, "# US-0001:", "# US-0099:", 1))
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "invalid filename") {
		t.Fatalf("expected invalid filename in %v", msgs)
	}
	if !hasSubstring(msgs, "missing or malformed H1") {
		t.Fatalf("expected malformed H1 in %v", msgs)
	}
	if !slices.Contains(msgs, "docs/user-story/US-0005-mismatch.md H1 must use US-0005") {
		t.Fatalf("expected H1 mismatch in %v", msgs)
	}
}

func TestUnexpectedSectionIsRejected(t *testing.T) {
	extra := strings.Replace(fixturePathStory, "## 2. 旅程锚点与切分类型", "## 额外章节\n内容\n\n## 2. 旅程锚点与切分类型", 1)
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", extra)
	if !slices.Contains(msgs, "US-0001 has unexpected section ## 额外章节") {
		t.Fatalf("expected unexpected section in %v", msgs)
	}
}

func TestStoryMustNotReferenceOtherStory(t *testing.T) {
	body := strings.Replace(fixtureRuleStory, "收到订单确认。", "收到 US-0001/AC-01 的订单确认。", 1)
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	if !slices.Contains(msgs, "US-0002 must not reference another User Story US-0001") {
		t.Fatalf("expected cross-story violation in %v", msgs)
	}
}

func TestPathAnchorMustBeExistingJourney(t *testing.T) {
	body := strings.Replace(fixturePathStory, "| Path | [`UJ-01`](../user-journey/01-checkout.md) |", "| Path | `UJ-09` |", 1)
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body)
	if !slices.Contains(msgs, "US-0001 references missing Journey UJ-09") {
		t.Fatalf("expected missing journey in %v", msgs)
	}
	if !slices.Contains(msgs, "UJ-01 has no Path User Story") {
		t.Fatalf("expected uncovered journey in %v", msgs)
	}
}

func TestPathAnchorMustNotBeANode(t *testing.T) {
	body := strings.Replace(fixturePathStory, "| Path | [`UJ-01`](../user-journey/01-checkout.md) |", "| Path | `UJ-01.S01` |", 1)
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body)
	if !hasSubstring(msgs, "Path anchor must be exactly one UJ-NN") {
		t.Fatalf("expected path anchor error in %v", msgs)
	}
}

func TestRuleAnchorMustResolveToDecisionNode(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", strings.Replace(fixtureRuleStory, "| Rule | `UJ-01.D02` |", "| Rule | `UJ-01.D09` |", 1))
	if !slices.Contains(msgs, "US-0002 Rule anchor references missing decision node UJ-01.D09") {
		t.Fatalf("expected missing decision node in %v", msgs)
	}
	if !slices.Contains(msgs, "UJ-01.D02 is covered by neither a Rule User Story anchor nor an @UJ-01.D02 Path AC row") {
		t.Fatalf("expected uncovered decision in %v", msgs)
	}

	msgs2 := writeStoryMsgs(t, "US-0002-retry-order.md", strings.Replace(fixtureRuleStory, "| Rule | `UJ-01.D02` |", "| Rule | `UJ-01.S01` |", 1))
	if !hasSubstring(msgs2, "Rule anchor must list one or more UJ-NN.DXX") {
		t.Fatalf("expected invalid rule anchor in %v", msgs2)
	}
}

func TestUncoveredDecisionIsRejected(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", strings.Replace(fixturePathStory, " @UJ-01.D01", "", 1))
	if !slices.Contains(msgs, "UJ-01.D01 is covered by neither a Rule User Story anchor nor an @UJ-01.D01 Path AC row") {
		t.Fatalf("expected uncovered decision in %v", msgs)
	}
}

func TestSplitTypeMustBePathOrRule(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", strings.Replace(fixtureRuleStory, "| Rule |", "| Step |", 1))
	if !slices.Contains(msgs, "US-0002 切分类型 must be Path or Rule: Step") {
		t.Fatalf("expected split type error in %v", msgs)
	}
}

func TestExampleMustReferenceExistingAC(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", strings.Replace(fixtureRuleStory, "| `EX-01` | `AC-01` |", "| `EX-01` | `AC-07` |", 1))
	if !slices.Contains(msgs, "US-0002 Example EX-01 references AC not defined by this Story: AC-07") {
		t.Fatalf("expected unknown AC error in %v", msgs)
	}
}

func TestACRowRequiresFiveNonEmptyColumns(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", strings.Replace(fixturePathStory, "| 主路径 |", "|  |", 1))
	if !slices.Contains(msgs, "US-0001 AC-01 must have 5 non-empty columns") {
		t.Fatalf("expected 5 non-empty columns error in %v", msgs)
	}
}

func TestCardRequiresOutcomeAndForbidsCode(t *testing.T) {
	body := strings.Replace(fixturePathStory, "- **关联 Outcome**:[`OC-0001`](../outcome/OC-0001-orders.md)", "", 1) +
		"\nSee `services/demo.go:12`.\n"
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body)
	if !slices.Contains(msgs, "US-0001 C1 Card must reference at least one Outcome") {
		t.Fatalf("expected missing outcome in %v", msgs)
	}
	if !hasSubstring(msgs, "L3 paths, code paths, or line numbers") {
		t.Fatalf("expected forbidden ref in %v", msgs)
	}
}

func TestUnexpectedStorySectionIsRejected(t *testing.T) {
	body := strings.Replace(fixturePathStory, "## 3. C3 Confirmation", "## 3. 订单备注\n\n## 4. C3 Confirmation", 1)
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body)
	for _, want := range []string{
		"US-0001 must include ## 3. C3 Confirmation",
		"US-0001 has unexpected section ## 3. 订单备注",
		"US-0001 has unexpected section ## 4. C3 Confirmation",
	} {
		if !slices.Contains(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}
}

func TestDomainPriorityAndDeadlineTermsAllowedWhileProcessFieldsRejected(t *testing.T) {
	allowed := strings.Replace(fixturePathStory, "我能买到需要的商品。", "我能买到需要的商品，并看到发货优先级与配送截止日期。", 1)
	if msgs := writeStoryMsgs(t, "US-0001-submit-order.md", allowed); len(msgs) != 0 {
		t.Fatalf("expected allowed domain terms clean, got %v", msgs)
	}
	tableField := writeStoryMsgs(t, "US-0001-submit-order.md", allowed+"\n| 优先级 | P0 |\n")
	if !hasSubstring(tableField, "delivery process state") {
		t.Fatalf("expected table priority rejected, got %v", tableField)
	}
	listField := writeStoryMsgs(t, "US-0001-submit-order.md", allowed+"\n- 优先级: P0\n")
	if !hasSubstring(listField, "delivery process state") {
		t.Fatalf("expected list priority rejected, got %v", listField)
	}
}

func TestMultipleAnchorRowsAreRejected(t *testing.T) {
	extraRow := strings.Replace(
		fixturePathStory,
		"| Path | [`UJ-01`](../user-journey/01-checkout.md) |\n",
		"| Path | [`UJ-01`](../user-journey/01-checkout.md) |\n| Rule | `UJ-01.D01` |\n",
		1,
	)
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", extraRow)
	if !slices.Contains(msgs, "US-0001 must declare exactly one 切分类型 | 锚点 row") {
		t.Fatalf("expected multiple anchor rows error in %v", msgs)
	}
}

func TestRuleStoryMustReferenceAnchoredDecisionInConfirmationAndExampleGiven(t *testing.T) {
	body := strings.Replace(fixtureRuleStory, "UJ-01.D02 商品已补货", "商品已补货", 1)
	body = strings.Replace(body, "UJ-01.D02 所需商品已补货两件", "所需商品已补货两件", 1)
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	if !slices.Contains(msgs, "US-0002 Rule anchor UJ-01.D02 must be referenced in ## 3. C3 Confirmation") {
		t.Fatalf("expected rule anchor unreferenced in %v", msgs)
	}
	if !slices.Contains(msgs, "US-0002 Rule Example EX-01 Given must reference decision anchor ['UJ-01.D02']") {
		t.Fatalf("expected rule example given missing anchor in %v", msgs)
	}
}

func TestBundledACAndExampleAreRejected(t *testing.T) {
	bundled := strings.Replace(
		fixtureRuleStory,
		"| `AC-01` | 重试下单 | UJ-01.D02 商品已补货 | 买家重试下单 | 补货后买家收到订单确认。 |",
		"| `AC-01` | 重试下单 | UJ-01.D02 商品已补货 | 买家重试下单 | （1）情况一；（2）情况二。 |",
		1,
	)
	bundled = strings.Replace(
		bundled,
		"| `EX-01` | `AC-01` | UJ-01.D02 所需商品已补货两件 | 买家重试下单 | 显示订单确认 |",
		"| `EX-01` | `AC-01` | UJ-01.D02 商品已补货 | （1）动作一；（2）动作二 | 显示订单确认 |",
		1,
	)
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", bundled)
	if !hasSubstring(msgs, "AC-01 must not bundle (1)/(2) sub-cases") {
		t.Fatalf("expected bundled AC error in %v", msgs)
	}
	if !hasSubstring(msgs, "Example EX-01 must be a single scenario without (1)/(2) bundling") {
		t.Fatalf("expected bundled example error in %v", msgs)
	}
}

func TestCustomSourceRootsFromProjectConfig(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/.ssot.json", `{"source_roots": ["backend"]}`)
	writeFile(t, root, "docs/user-story/US-0001-submit-order.md", fixturePathStory+"\nSee backend/handler.go.\n")
	msgs := verifyMsgs(t, root)
	if !hasSubstring(msgs, "code paths, or line numbers") {
		t.Fatalf("expected custom source_roots violation in %v", msgs)
	}
}

func TestRuleACPreconditionMustReferenceAnchor(t *testing.T) {
	body := strings.Replace(fixtureRuleStory, "UJ-01.D02 商品已补货", "商品已补货", 1)
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	if !slices.Contains(msgs, "US-0002 AC-01 Rule AC 前置条件 must reference an anchored decision node ['UJ-01.D02']") {
		t.Fatalf("expected rule AC precondition violation in %v", msgs)
	}
}

func TestRuleACRequiresConcreteExample(t *testing.T) {
	body := strings.Replace(
		fixtureRuleStory,
		"### Concrete Examples\n\n| EX ID | AC | Given | When | Then |\n|---|---|---|---|---|\n"+
			"| `EX-01` | `AC-01` | UJ-01.D02 所需商品已补货两件 | 买家重试下单 | 显示订单确认 |\n",
		"",
		1,
	)
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	if !slices.Contains(msgs, "US-0002 Rule AC AC-01 must have at least one Concrete Example") {
		t.Fatalf("expected missing concrete example in %v", msgs)
	}
}

func TestReadmeIndexMustMatchAndRejectDuplicates(t *testing.T) {
	msgs := writeStoryMsgs(t, "README.md", "| Story |\n|---|\n| `US-0001` |\n")
	if !slices.Contains(msgs, "docs/user-story/README.md index differs: expected=['US-0001', 'US-0002']; actual=['US-0001']") {
		t.Fatalf("expected readme drift in %v", msgs)
	}
	dupMsgs := writeStoryMsgs(t, "README.md", fixtureReadme+"| `US-0001` | 重复 |\n")
	if !slices.Contains(dupMsgs, "docs/user-story/README.md contains duplicate index rows") {
		t.Fatalf("expected readme duplicate in %v", dupMsgs)
	}
}

func TestHeadingInsideCodeFenceAndEscapedPipeInTableCellPass(t *testing.T) {
	body := strings.Replace(
		fixturePathStory,
		"购物车含有商品且库存充足",
		`购物车含有商品 \| 库存充足`,
		1,
	) + "\n```markdown\n## 1. C1 Card\n```\n"
	if msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body); len(msgs) != 0 {
		t.Fatalf("expected parser fixes to pass cleanly, got %v", msgs)
	}
}

func TestUnicodeWordBoundaryIgnoresCJKAdjacentIDs(t *testing.T) {
	body := fixturePathStory + "\n中文中US-0002与TestFoo与Assignee不应命中。\n"
	if msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body); len(msgs) != 0 {
		t.Fatalf("expected CJK-adjacent tokens not to trip word-boundary checks, got %v", msgs)
	}
}

func TestCLIVerifyStoryTextAndJSON(t *testing.T) {
	cleanRoot := makeFixtureRoot(t)
	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "story", "--repo", cleanRoot}, &out, &errBuf)
	if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-story verification clean." || errBuf.Len() != 0 {
		t.Fatalf("clean text: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "story", "--repo", cleanRoot, "--json"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("clean json: code=%d stderr=%q", code, errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if rep.Schema != report.Schema || rep.Command != "verify story" || !rep.OK || len(rep.Violations) != 0 {
		t.Fatalf("unexpected clean report: %+v", rep)
	}

	writeFile(t, cleanRoot, "docs/user-story/US-0001-submit-order.md", strings.Replace(fixturePathStory, " @UJ-01.D01", "", 1))
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "story", "--repo", cleanRoot}, &out, &errBuf)
	if code != cli.ExitViolations || out.Len() != 0 || !strings.Contains(errBuf.String(), "FAIL: to-story verification found violations:") {
		t.Fatalf("fail text: code=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "story", "--repo", cleanRoot, "--json"}, &out, &errBuf)
	if code != cli.ExitViolations || errBuf.Len() != 0 {
		t.Fatalf("fail json: code=%d stderr=%q", code, errBuf.String())
	}
	rep = report.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid fail json: %v", err)
	}
	if rep.OK || len(rep.Violations) != 1 || rep.Violations[0].Rule != "journey.uncovered-decision" {
		t.Fatalf("unexpected fail report: %+v", rep)
	}
}

func TestDuplicateStoryIDAndMissingReadmeAndSectionOrder(t *testing.T) {
	root := makeFixtureRoot(t)
	writeFile(t, root, "docs/user-story/US-0001-copy.md", fixturePathStory)
	if err := os.Remove(filepath.Join(root, "docs/user-story/README.md")); err != nil {
		t.Fatal(err)
	}
	msgs := verifyMsgs(t, root)
	if !slices.Contains(msgs, "Duplicate User Story ID US-0001: docs/user-story/US-0001-copy.md, docs/user-story/US-0001-submit-order.md") {
		t.Fatalf("expected duplicate story ID in %v", msgs)
	}
	if !slices.Contains(msgs, "docs/user-story/README.md is missing") {
		t.Fatalf("expected missing readme in %v", msgs)
	}

	reordered := "# US-0001:顺序错误\n\n## 2. 旅程锚点与切分类型\n| 切分类型 | 锚点 |\n|---|---|\n| Path | `UJ-01` |\n\n## 1. C1 Card\n`OC-0001`\n\n## 3. C3 Confirmation\n"
	orderMsgs := writeStoryMsgs(t, "US-0001-submit-order.md", reordered)
	if !slices.Contains(orderMsgs, "US-0001 required sections must be in order") {
		t.Fatalf("expected section order error in %v", orderMsgs)
	}
	if !slices.Contains(orderMsgs, "US-0001 section ## 3. C3 Confirmation must not be empty") {
		t.Fatalf("expected empty section error in %v", orderMsgs)
	}
}

func TestTestSymbolsOutcomeIDsAtMentionsAndMalformedRows(t *testing.T) {
	body := strings.Replace(fixturePathStory, "`OC-0001`", "`OC-9999` `OC-7`", 1)
	body = strings.Replace(body, "@UJ-01.D01。", "@UJ-09.D01 @UJ-01.D99。", 1)
	body += "| `AC-01` | 重复 | 条件 | 触发 | 响应 |\n| BAD | 错 | 条件 | 触发 | 响应 |\n\nTestSubmitOrder 和 Assignee 不可出现。\n"
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", body)
	for _, want := range []string{
		"US-0001 references malformed Outcome ID OC-7",
		"US-0001 references missing Outcome OC-9999",
		"US-0001 must not reference test symbols: TestSubmitOrder",
		"US-0001 must not contain delivery process state: Assignee",
		"US-0001 AC-02 mentions @UJ-09.D01 outside its Path Journey",
		"US-0001 AC-02 mentions missing decision node UJ-01.D99",
		"US-0001 has malformed AC ID BAD",
		"US-0001 AC IDs must be unique",
	} {
		if !slices.Contains(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}
}

func TestExampleValidationAndCLIBadRepoExitTwo(t *testing.T) {
	body := fixtureRuleStory +
		"| `EX-01` | `AC-01` | UJ-01.D02 重复 | 触发 | 响应 |\n" +
		"| `EX-02` | `AC-01` `AC-02` | UJ-01.D02 两个 | 触发 | 响应 |\n" +
		"| `EX-03` | `AC-01` | 缺列 | 响应 |\n" +
		"| BAD-EX | `AC-01` | a | b | c |\n"
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	for _, want := range []string{
		"US-0002 Example IDs must be unique: ['EX-01']",
		"US-0002 Example EX-02 must reference exactly one AC",
		"US-0002 Example EX-02 references AC not defined by this Story: AC-02",
		"US-0002 Example EX-03 must have 5 columns",
		"US-0002 has malformed Example ID BAD-EX",
	} {
		if !slices.Contains(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "story", "--repo", "/nonexistent/story-repo-missing", "--json"}, &out, &errBuf)
	if code != cli.ExitError || errBuf.Len() != 0 {
		t.Fatalf("bad repo json: code=%d stderr=%q", code, errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid error json: %v", err)
	}
	if rep.Schema != report.Schema || rep.Command != "verify story" || rep.OK || rep.Error == "" {
		t.Fatalf("unexpected error report: %+v", rep)
	}
}

func TestReadmeStrayPipeRowOutsideTableDetectsDuplicate(t *testing.T) {
	strayDup := fixtureReadme + "\n| `US-0001` | 表外重复 |\n"
	msgs := writeStoryMsgs(t, "README.md", strayDup)
	if !slices.Contains(msgs, "docs/user-story/README.md contains duplicate index rows") {
		t.Fatalf("expected duplicate index rows for stray pipe row, got %v", msgs)
	}

	unicodeBreak := "| `US-0001` | 下单 |\u2028| `US-0002` | 重试 |\u2028| `US-0001` | 重复 |\n"
	uMsgs := writeStoryMsgs(t, "README.md", unicodeBreak)
	if !slices.Contains(uMsgs, "docs/user-story/README.md contains duplicate index rows") {
		t.Fatalf("expected duplicate index rows across U+2028 line separator, got %v", uMsgs)
	}
}

func TestEmptyExampleIDMessageMatchesPython(t *testing.T) {
	body := fixtureRuleStory + "|  | `AC-01` | UJ-01.D02 空编号 | 买家重试下单 | 显示订单确认 |\n"
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", body)
	want := "US-0002 has malformed Example ID "
	if !slices.Contains(msgs, want) {
		t.Fatalf("expected exact %q in %v", want, msgs)
	}
	if slices.Contains(msgs, "US-0002 has malformed Example ID (empty)") {
		t.Fatalf("must not emit (empty) substitute in %v", msgs)
	}
}

func TestTSXSourcePathReferenceIsRejected(t *testing.T) {
	msgs := writeStoryMsgs(t, "US-0001-submit-order.md", fixturePathStory+"\nSee src/view.tsx.\n")
	if !slices.Contains(msgs, "US-0001 must not reference L3 paths, code paths, or line numbers") {
		t.Fatalf("expected .tsx source path violation in %v", msgs)
	}
}

func TestExampleTrailingPipesDoNotSupplyMissingResult(t *testing.T) {
	original := "| `EX-01` | `AC-01` | UJ-01.D02 所需商品已补货两件 | 买家重试下单 | 显示订单确认 |"
	malformed := "| `EX-01` | `AC-01` | UJ-01.D02 所需商品已补货两件 | 买家重试下单 ||"
	msgs := writeStoryMsgs(t, "US-0002-retry-order.md", strings.Replace(fixtureRuleStory, original, malformed, 1))
	if !slices.Contains(msgs, "US-0002 Example EX-01 must have 5 columns") {
		t.Fatalf("expected column violation in %v", msgs)
	}
	if !slices.Contains(msgs, "US-0002 Rule AC AC-01 must have at least one Concrete Example") {
		t.Fatalf("malformed example must not satisfy Rule coverage: %v", msgs)
	}
}
