package domain_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/cli"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/report"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/rules/domain"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(strings.TrimSpace(body)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replaceInFile(t *testing.T, root, rel, oldStr, newStr string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, oldStr) {
		t.Fatalf("%s does not contain %q", rel, oldStr)
	}
	if err := os.WriteFile(full, []byte(strings.Replace(text, oldStr, newStr, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	fullArgs := append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid"}, args...)
	cmd := exec.Command("git", fullArgs...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func gitInitCommit(t *testing.T, root string) string {
	t.Helper()
	runGit(t, root, "init", "-q")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")
	return runGit(t, root, "rev-parse", "HEAD")
}

func writeSeamPage(t *testing.T, root, carrier, ctx, capName, runtime, ownershipBody, seamRows string) {
	t.Helper()
	if ownershipBody == "" {
		ownershipBody = "- **Owns**: 模块职责。\n- **Does not own**: 相邻职责。"
	}
	seamsBlock := "无。"
	if strings.TrimSpace(seamRows) != "" {
		seamsBlock = "| Direction | Peer carrier | Seam | Value / Fact |\n|---|---|---|---|\n" + strings.TrimSpace(seamRows)
	}
	body := "# " + carrier + "\n\n" +
		"- **Carrier**: `" + carrier + "`\n" +
		"- **Context**: " + ctx + "\n" +
		"- **Capability**: " + capName + "\n" +
		"- **Runtime**: `" + runtime + "`\n\n" +
		"## Ownership\n\n" + ownershipBody + "\n\n" +
		"## Module architecture\n\n逻辑组件。\n\n" +
		"## Seams\n\n" + seamsBlock
	writeFile(t, root, "docs/architecture/modules/"+carrier+".md", body)
}

func seedFullValidRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "docs/user-story/US-0001-order.md", `
# US-0001: Order
## 3. C3 Confirmation
### Acceptance Criteria
| AC ID | 场景类型 | 可二元判定的业务验收条件 |
|---|---|---|
| `+"`AC-01`"+` | 主路径 | 客户提交订单 |
### Concrete Examples
| EX ID | AC | Given | When | Then |
|---|---|---|---|---|
| `+"`EX-01`"+` | `+"`AC-01`"+` | 未提交 | 提交订单 | 已提交 |
`)
	writeFile(t, root, "docs/domain/README.md", `
# Domains
## Bounded Context 总表（派生索引）
| Bounded Context | Subdomain |
|---|---|
| [Order Management](order-management.md) | Sales |
`)
	writeFile(t, root, "docs/domain/order-management.md", `
# Order Management Context
## Context 使命
Orders.
## 所有权边界
Orders own lifecycle.
## 统一语言
Submitted.
## 已确认领域模型
State.
## 不变量
- `+"`INV-01`"+`：订单编号唯一。
## 本地业务规则与状态
| L2 验收 | 本地承载说明 |
|---|---|
| `+"`US-0001/AC-01`"+` | 提交订单后形成唯一订单 |
`)
	writeFile(t, root, "docs/architecture/system-overview.md", `
# Architecture
## 架构能力闭集
| Stable capability | 架构能力 | 责任 | 不拥有 |
|---|---|---|---|
| protocol-translation | Protocol Translation | translation | domain rules |
## 生产执行拓扑闭集
| Stable execution | Kind | 生命周期关系 | 当前职责 | 不拥有 |
|---|---|---|---|---|
| primary-runtime | resident-process | host | composition | domain rules |
`)
	writeFile(t, root, "docs/architecture/ownership.md", `
# Registry
## 运行载体闭集
| runtime | Root | 含义 |
|---|---|---|
| primary-runtime | `+"`src/primary`"+` | Primary Runtime |
| worker-runtime | `+"`src/worker`"+` | Worker Runtime |
## 存储组件闭集
| Component | Namespace syntax | 含义 |
|---|---|---|
| document-store | document-store:<prefix>* | 项目自选文档存储 |
## 承载登记表
| Carrier | Context | Capability | Runtime | Backing Components | External Providers |
|---|---|---|---|---|---|
| protocol-adapter | - | protocol-translation | primary-runtime | none | none |
| order-runtime | order-management | - | worker-runtime | none | none |
## 生产组合根闭集
| Process | Composition Root Carrier | Runtime | Kind | 组装责任 | 负边界 |
|---|---|---|---|---|---|
| primary-runtime | protocol-adapter | primary-runtime | pure | composition | domain rules |
`)
	writeSeamPage(t, root, "protocol-adapter", "-", "`protocol-translation`", "primary-runtime", "", "| produces | `order-runtime` | publish-order | 订单事实 |")
	writeSeamPage(t, root, "order-runtime", "`order-management`", "-", "worker-runtime", "", "| consumes | `protocol-adapter` | consume-order | `protocol-adapter#publish-order` |")
	gitInitCommit(t, root)
	return root
}

func removeProcessTopology(t *testing.T, root string) {
	t.Helper()
	replaceInFile(t, root, "docs/architecture/system-overview.md", `## 生产执行拓扑闭集
| Stable execution | Kind | 生命周期关系 | 当前职责 | 不拥有 |
|---|---|---|---|---|
| primary-runtime | resident-process | host | composition | domain rules |`, "")
}

func removeCompositionRoots(t *testing.T, root string) {
	t.Helper()
	replaceInFile(t, root, "docs/architecture/ownership.md", `## 生产组合根闭集
| Process | Composition Root Carrier | Runtime | Kind | 组装责任 | 负边界 |
|---|---|---|---|---|---|
| primary-runtime | protocol-adapter | primary-runtime | pure | composition | domain rules |`, "")
}

func verifyMsgs(t *testing.T, root, against string) []string {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	vs, err := domain.Verify(root, cfg, against)
	if err != nil {
		t.Fatalf("domain.Verify failed: %v", err)
	}
	msgs := make([]string, len(vs))
	for i, v := range vs {
		msgs[i] = v.Msg
	}
	return msgs
}

func prodMsgs(t *testing.T, root string) []string {
	t.Helper()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	vs, err := domain.VerifyProductionOwnership(root, cfg)
	if err != nil {
		t.Fatalf("VerifyProductionOwnership failed: %v", err)
	}
	msgs := make([]string, len(vs))
	for i, v := range vs {
		msgs[i] = v.Msg
	}
	return msgs
}

func hasSub(msgs []string, sub string) bool {
	for _, m := range msgs {
		if strings.Contains(m, sub) {
			return true
		}
	}
	return false
}

func TestValidFullFixturePasses(t *testing.T) {
	root := seedFullValidRepo(t)
	if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
		t.Fatalf("expected clean, got %v", msgs)
	}
}

func TestArchitectureCapabilitiesAreRequiredOnlyWhenUsed(t *testing.T) {
	root := seedFullValidRepo(t)
	removeProcessTopology(t, root)
	removeCompositionRoots(t, root)
	writeFile(t, root, "docs/architecture/system-overview.md", "# Architecture\n")
	if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "architecture capability 不在闭集: protocol-translation") {
		t.Fatalf("expected undeclared capability error, got %v", msgs)
	}
	replaceInFile(t, root, "docs/architecture/ownership.md", "| protocol-adapter | - | protocol-translation | primary-runtime | none | none |\n", "")
	if err := os.Remove(filepath.Join(root, "docs/architecture/modules/protocol-adapter.md")); err != nil {
		t.Fatal(err)
	}
	writeSeamPage(t, root, "order-runtime", "`order-management`", "-", "worker-runtime", "", "")
	if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
		t.Fatalf("expected Context-only architecture to pass, got %v", msgs)
	}
}

func TestTopologySectionsOptInAsPair(t *testing.T) {
	t.Run("both-absent-pass-real-verify-domain", func(t *testing.T) {
		root := seedFullValidRepo(t)
		removeProcessTopology(t, root)
		removeCompositionRoots(t, root)
		var out, errBuf bytes.Buffer
		code := cli.Execute([]string{"verify", "domain", "--repo", root}, &out, &errBuf)
		if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-domain verification clean." || errBuf.Len() != 0 {
			t.Fatalf("verify domain without topology failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
	})

	t.Run("both-absent-still-check-ownership", func(t *testing.T) {
		root := seedFullValidRepo(t)
		removeProcessTopology(t, root)
		removeCompositionRoots(t, root)
		replaceInFile(t, root, "docs/architecture/ownership.md", "| order-runtime | order-management | - | worker-runtime |", "| order-runtime | order-management | - | unknown-runtime |")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "runtime 不在闭集: unknown-runtime") {
			t.Fatalf("expected runtime check without topology, got %v", msgs)
		}
	})

	t.Run("process-without-composition-roots-fails", func(t *testing.T) {
		root := seedFullValidRepo(t)
		removeCompositionRoots(t, root)
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "缺少 '## 生产组合根闭集' 节") {
			t.Fatalf("expected missing composition roots, got %v", msgs)
		}
	})

	t.Run("composition-roots-without-process-fails", func(t *testing.T) {
		root := seedFullValidRepo(t)
		removeProcessTopology(t, root)
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "缺少 '## 生产执行拓扑闭集' 节") {
			t.Fatalf("expected missing process topology, got %v", msgs)
		}
	})
}

func TestOwnershipClosedSetsAndComponentRegistry(t *testing.T) {
	t.Run("missing-registry", func(t *testing.T) {
		msgs := verifyMsgs(t, t.TempDir(), "")
		if !slices.Contains(msgs, "docs/architecture/ownership.md: 文件不存在") {
			t.Fatalf("expected missing ownership.md, got %v", msgs)
		}
	})

	t.Run("overlap-and-external-provider-evidence", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/ownership.md", "| none | none |", "| document-store:shared_* | external:supplier |")
		replaceInFile(t, root, "docs/architecture/ownership.md", "| none | none |", "| document-store:shared_* | external:supplier |")
		msgs := verifyMsgs(t, root, "")
		if !hasSub(msgs, "overlapping backing namespaces") {
			t.Fatalf("expected namespace overlap, got %v", msgs)
		}
		if !hasSub(msgs, "no external Seam evidence") {
			t.Fatalf("expected external Seam evidence violation, got %v", msgs)
		}
	})

	t.Run("explicit-none-and-unregistered-component", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/ownership.md", "| none | none |", "| - | none |")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "explicit none") {
			t.Fatalf("expected explicit none violation, got %v", msgs)
		}

		root2 := seedFullValidRepo(t)
		replaceInFile(t, root2, "docs/architecture/ownership.md",
			"| order-runtime | order-management | - | worker-runtime | none | none |",
			"| order-runtime | order-management | - | worker-runtime | document-store:orders_* | none |",
		)
		if msgs := verifyMsgs(t, root2, ""); len(msgs) != 0 {
			t.Fatalf("expected valid component, got %v", msgs)
		}
		replaceInFile(t, root2, "docs/architecture/ownership.md", "document-store:orders_*", "unknown-store:orders_*")
		if msgs := verifyMsgs(t, root2, ""); !hasSub(msgs, "unregistered component unknown-store") {
			t.Fatalf("expected unregistered component, got %v", msgs)
		}
	})

	t.Run("duplicate-carrier-unknown-runtime-and-bad-root-carrier", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/ownership.md",
			"| protocol-adapter | - | protocol-translation | primary-runtime | none | none |",
			"| protocol-adapter | - | protocol-translation | unknown-rt | none | none |",
		)
		replaceInFile(t, root, "docs/architecture/ownership.md",
			"| order-runtime | order-management | - | worker-runtime | none | none |",
			"| order-runtime | order-management | - | worker-runtime | none | none |\n| order-runtime | order-management | - | worker-runtime | none | none |",
		)
		replaceInFile(t, root, "docs/architecture/ownership.md", "| primary-runtime | protocol-adapter |", "| primary-runtime | missing-root |")
		msgs := verifyMsgs(t, root, "")
		for _, want := range []string{"carrier 重复登记", "runtime 不在闭集", "未在承载登记表登记: missing-root"} {
			if !hasSub(msgs, want) {
				t.Fatalf("expected %q in %v", want, msgs)
			}
		}
	})

	t.Run("retired-context-needs-no-carrier-and-may-not-register", func(t *testing.T) {
		root := seedFullValidRepo(t)
		writeFile(t, root, "docs/domain/old-decision.md", `
# Old
类别:**退役 Context**
## Context 使命
x
## 所有权边界
x
## 统一语言
x
## 已确认领域模型
x
## 不变量
无编号退役说明。
## 本地业务规则与状态
`)
		replaceInFile(t, root, "docs/domain/README.md", "| [Order Management](order-management.md) | Sales |", "| [Order Management](order-management.md) | Sales |\n| [Old](old-decision.md) | Legacy |")
		if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
			t.Fatalf("retired context should pass unregistered, got %v", msgs)
		}
		replaceInFile(t, root, "docs/architecture/ownership.md", "| order-runtime | order-management |", "| order-runtime | order-management, old-decision |")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "退役 Context 不得登记 carrier: old-decision") {
			t.Fatalf("expected retired context violation, got %v", msgs)
		}
	})
}

func TestReadComponentRegistryStandalone(t *testing.T) {
	src := strings.Join([]string{
		"## 组件闭集",
		"| Component | 含义 |",
		"|---|---|",
		"| document-store | 项目选择 |",
		"| queue | 项目选择 |",
		"## 承载登记表",
		"| Carrier | Backing Components | External Providers |",
		"|---|---|---|",
		"| orders | document-store:orders_*, queue | none |",
		"| bad-row | only-two |",
	}, "\n")
	doc := mdmodel.Parse("docs/architecture/ownership.md", []byte(src))
	reg, errs := domain.ReadComponentRegistry(doc)
	if len(errs) != 1 || !strings.Contains(errs[0].Msg, "malformed registration row '| bad-row | only-two |'") {
		t.Fatalf("unexpected errs: %+v", errs)
	}
	if !slices.Equal(reg.Entries["orders"].BackingComponents, []string{"document-store:orders_*", "queue"}) {
		t.Fatalf("unexpected backing: %+v", reg.Entries["orders"])
	}
}

func TestCarrierCardinalityAndCompositionRootKind(t *testing.T) {
	t.Run("two-contexts-and-pending-split", func(t *testing.T) {
		root := seedFullValidRepo(t)
		writeFile(t, root, "docs/domain/second-context.md", `
# Second Context
## Context 使命
Sample.
## 所有权边界
Owns.
## 统一语言
Word.
## 已确认领域模型
Model.
## 不变量
- `+"`INV-01`"+`：领域不变量。
## 本地业务规则与状态
| L2 验收 | 本地承载说明 |
|---|---|
`)
		replaceInFile(t, root, "docs/domain/README.md", "| [Order Management](order-management.md) | Sales |", "| [Order Management](order-management.md) | Sales |\n| [Second](second-context.md) | Core |")
		replaceInFile(t, root, "docs/architecture/ownership.md", "| order-runtime | order-management |", "| order-runtime | order-management, second-context |")
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Context**: `order-management`", "- **Context**: `order-management`, `second-context`")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "至多承载 1 个 Context") {
			t.Fatalf("expected cardinality violation, got %v", msgs)
		}
		replaceInFile(t, root, "docs/architecture/ownership.md", "order-management, second-context", "order-management, second-context, `pending-split`")
		if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
			t.Fatalf("expected pending-split pass, got %v", msgs)
		}
	})

	t.Run("pure-vs-process-module-and-unknown-kind", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/ownership.md",
			"| protocol-adapter | - | protocol-translation | primary-runtime | none | none |",
			"| protocol-adapter | order-management | protocol-translation | primary-runtime | none | none |",
		)
		replaceInFile(t, root, "docs/architecture/modules/protocol-adapter.md", "- **Context**: -", "- **Context**: `order-management`")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "纯组装 carrier protocol-adapter 的 Context 必须为 -") {
			t.Fatalf("expected pure composition violation, got %v", msgs)
		}

		replaceInFile(t, root, "docs/architecture/ownership.md", "| primary-runtime | protocol-adapter | primary-runtime | pure |", "| primary-runtime | protocol-adapter | primary-runtime | process-module |")
		if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
			t.Fatalf("expected process-module pass, got %v", msgs)
		}

		replaceInFile(t, root, "docs/architecture/ownership.md", "| process-module |", "| mystery |")
		if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "Kind 必须是 pure 或 process-module") {
			t.Fatalf("expected unknown kind violation, got %v", msgs)
		}
	})
}

func TestExternalContextMayNotOwnAcceptance(t *testing.T) {
	root := seedFullValidRepo(t)
	writeFile(t, root, "docs/domain/outside-context.md", `
# Outside Context
## Context 使命
Outside.
## 所有权边界
Outside.
## 统一语言
Word.
## 已确认领域模型
Model.
## 不变量
- `+"`INV-01`"+`：外部不变量。
## 本地业务规则与状态
| L2 验收 | 本地承载说明 |
|---|---|
| `+"`US-0001/AC-01`"+` | 外部不该拥有 |
`)
	replaceInFile(t, root, "docs/domain/README.md", "| [Order Management](order-management.md) | Sales |", "| [Order Management](order-management.md) | Sales |\n| [Outside](outside-context.md) | External |\n\n### External Context\n| 外部边界 | Context |\n|---|---|\n| Outside | [Outside](outside-context.md) |")
	if msgs := verifyMsgs(t, root, ""); !hasSub(msgs, "外部 Context 不得拥有 L2 AC：US-0001/AC-01") {
		t.Fatalf("expected external context violation, got %v", msgs)
	}
}

func TestModulePagesPrefixesAndSeams(t *testing.T) {
	t.Run("module-metadata-and-does-not-own-self", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Runtime**: `worker-runtime`", "- **Runtime**: `primary-runtime`")
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Does not own**: 相邻职责。", "- **Does not own**: 任务归 `order-runtime`")
		msgs := verifyMsgs(t, root, "")
		if !hasSub(msgs, "runtime 与承载登记表不一致: page=primary-runtime; registry=worker-runtime") {
			t.Fatalf("expected runtime mismatch, got %v", msgs)
		}
		if !hasSub(msgs, "Does not own 不得指向自身 `order-runtime`") {
			t.Fatalf("expected self does-not-own, got %v", msgs)
		}
	})

	t.Run("module-context-frozenset-mismatch-and-prefix-table", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Context**: `order-management`", "- **Context**: -")
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "逻辑组件。", "逻辑组件。\n\n### 路径前缀\n| 前缀 |\n|---|\n| `src/worker` |")
		msgs := verifyMsgs(t, root, "")
		if !hasSub(msgs, "context 与承载登记表不一致: page=frozenset(); registry=frozenset({'order-management'})") {
			t.Fatalf("expected frozenset mismatch, got %v", msgs)
		}
		if !hasSub(msgs, "不得维护 ### 路径前缀 表") {
			t.Fatalf("expected path prefix violation, got %v", msgs)
		}
	})

	t.Run("seam-reciprocity-and-single-source-pointers", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "`protocol-adapter#publish-order`", "模型散文")
		msgs := verifyMsgs(t, root, "")
		if !hasSub(msgs, "内部 consumes 的 Value / Fact 必须且只能是 `<peer>#<peer-seam>` 引用") {
			t.Fatalf("expected prose consumes rejection, got %v", msgs)
		}
		if !hasSub(msgs, "内部 produces 接缝 `protocol-adapter#publish-order` 未被") {
			t.Fatalf("expected unconsumed produces rejection, got %v", msgs)
		}

		root2 := seedFullValidRepo(t)
		replaceInFile(t, root2, "docs/architecture/modules/protocol-adapter.md", "订单事实", "`order-runtime#consume-order`")
		if msgs2 := verifyMsgs(t, root2, ""); !hasSub(msgs2, "produces 或 external 接缝的 Value / Fact 必须是领域事实描述") {
			t.Fatalf("expected pure ref in produces rejection, got %v", msgs2)
		}

		root3 := seedFullValidRepo(t)
		replaceInFile(t, root3, "docs/architecture/modules/order-runtime.md",
			"| Direction | Peer carrier | Seam | Value / Fact |\n|---|---|---|---|",
			"| Direction | Peer carrier | Seam | Value / Fact | Peer seam |\n|---|---|---|---|---|",
		)
		if msgs3 := verifyMsgs(t, root3, ""); !hasSub(msgs3, "Seams 表头不符合列契约") {
			t.Fatalf("expected retired 5-col seam header rejection, got %v", msgs3)
		}
	})
}

func TestSharedRuntimeRequiresOwnedDeclaration(t *testing.T) {
	root := seedFullValidRepo(t)
	replaceInFile(t, root, "docs/architecture/ownership.md",
		"| worker-runtime | `src/worker` | Worker Runtime |",
		"| worker-runtime | `src/worker` | Worker Runtime |\n| virtual-runtime | `-` | Virtual Runtime |",
	)
	replaceInFile(t, root, "docs/architecture/ownership.md",
		"| order-runtime | order-management | - | worker-runtime | none | none |",
		"| order-runtime | order-management | - | worker-runtime | none | none |\n"+
			"| primary-extra | - | protocol-translation | primary-runtime | none | none |\n"+
			"| virtual-a | - | protocol-translation | virtual-runtime | none | none |\n"+
			"| virtual-b | - | protocol-translation | virtual-runtime | none | none |",
	)
	replaceInFile(t, root, "docs/architecture/modules/protocol-adapter.md",
		"## Module architecture\n\n逻辑组件。",
		"## Module architecture\n\n逻辑组件。\n\n| 归属 | 代码目录 |\n|---|---|\n| owned | `<Root>/internal/protocol/**` |",
	)
	writeSeamPage(t, root, "primary-extra", "-", "`protocol-translation`", "primary-runtime", "", "")
	writeSeamPage(t, root, "virtual-a", "-", "`protocol-translation`", "virtual-runtime", "", "")
	writeSeamPage(t, root, "virtual-b", "-", "`protocol-translation`", "virtual-runtime", "", "")

	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	vs, err := domain.Verify(root, cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Rule != "module.owned-missing" || vs[0].File != "docs/architecture/modules/primary-extra.md" {
		t.Fatalf("expected only primary-extra module.owned-missing, got %+v", vs)
	}

	replaceInFile(t, root, "docs/architecture/modules/primary-extra.md",
		"## Module architecture\n\n逻辑组件。",
		"## Module architecture\n\n逻辑组件。\n\n| 归属 | 代码目录 |\n|---|---|\n| owned | `<Root>/internal/extra/**` |",
	)
	vs, err = domain.Verify(root, cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("expected clean after adding owned row, got %+v", vs)
	}
}

func TestClosureInvariantsAndAnchors(t *testing.T) {
	root := seedFullValidRepo(t)
	replaceInFile(t, root, "docs/domain/order-management.md", "- `INV-01`：订单编号唯一。", "- `INV-01`：规则一。\n- `INV-01`：规则二。")
	replaceInFile(t, root, "docs/domain/order-management.md", "State.", "State references `US-0001/AC-09`.")
	replaceInFile(t, root, "docs/domain/order-management.md", "## 统一语言", "## Data Flow 锚点\n## 统一语言")
	replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "逻辑组件。", "逻辑组件。\n\n## E2E topology\n\n- old")
	msgs := verifyMsgs(t, root, "")
	for _, want := range []string{
		"duplicate invariant ID INV-01",
		"references missing L2 acceptance US-0001/AC-09",
		"must not include retired section ## Data Flow 锚点",
		"must not include retired section ## E2E topology",
	} {
		if !hasSub(msgs, want) {
			t.Fatalf("expected %q in %v", want, msgs)
		}
	}
}

func TestProductionOwnershipRules(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/architecture/ownership.md", `
# Registry
## 运行载体闭集
| runtime | Root | 含义 |
|---|---|---|
| alpha | `+"`services/alpha`"+` | Alpha |
| core | `+"`apps/core`"+` | Core |
`)
	writeFile(t, root, "services/alpha/main.go", "package alpha\n")
	writeFile(t, root, "services/stray/stray_test.go", "package stray\n")
	writeFile(t, root, "services/stray/gen.go", "// Code generated by tool. DO NOT EDIT.\npackage stray\n")
	writeFile(t, root, "apps/console/src/legacy/page.tsx", "export const x = 1;\n")
	writeFile(t, root, "docs/.ssot.json", `{"unowned_pending": {"apps/console/src/legacy": "待裁决"}}`)
	gitInitCommit(t, root)

	if msgs := prodMsgs(t, root); len(msgs) != 0 {
		t.Fatalf("expected clean production ownership, got %v", msgs)
	}

	writeFile(t, root, "services/beta/cmd/beta/wire_gen.go", "package beta\n")
	writeFile(t, root, "custom/stray.go", "package custom\n")
	runGit(t, root, "add", "services/beta/cmd/beta/wire_gen.go", "custom/stray.go")

	msgs := prodMsgs(t, root)
	if !hasSub(msgs, "services/beta/cmd/beta/wire_gen.go: 生产源文件不在") {
		t.Fatalf("wire_gen.go must be owned, got %v", msgs)
	}
	if hasSub(msgs, "custom/stray.go") {
		t.Fatalf("custom/ should not be scanned when not in derived product_roots, got %v", msgs)
	}

	writeFile(t, root, "docs/.ssot.json", `{"product_roots": ["services/", "custom/"], "unowned_pending": {"apps/console/src/legacy": "待裁决", "services/alpha": "stale"}}`)
	msgs2 := prodMsgs(t, root)
	if !hasSub(msgs2, "custom/stray.go: 生产源文件不在") {
		t.Fatalf("custom/stray.go must fail with explicit product_roots, got %v", msgs2)
	}
	if !hasSub(msgs2, "须从待裁决清单 unowned_pending 删除 services/alpha") {
		t.Fatalf("covered pending entry must fail, got %v", msgs2)
	}
	if !hasSub(msgs2, "待裁决清单 unowned_pending 条目 apps/console/src/legacy 已无未归属的生产源文件") {
		t.Fatalf("stale pending entry must fail, got %v", msgs2)
	}
}

func TestIncrementalHygieneAndMergeBase(t *testing.T) {
	root := seedFullValidRepo(t)
	replaceInFile(t, root, "docs/domain/order-management.md", "Orders.", "Orders. 存量行可含 WorkerRuntime。")
	replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Owns**: 模块职责。\n- **Does not own**: 相邻职责。", "存量无结构长段落。")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "seed legacy")
	defaultBranch := runGit(t, root, "rev-parse", "--abbrev-ref", "HEAD")

	runGit(t, root, "checkout", "-qb", "feature")
	writeFile(t, root, "README.md", "# branch")
	runGit(t, root, "add", "README.md")
	runGit(t, root, "commit", "-qm", "branch note")

	runGit(t, root, "checkout", "-q", defaultBranch)
	replaceInFile(t, root, "docs/domain/order-management.md", "存量行可含 WorkerRuntime。", "主干已清理技术词。")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "master cleanup")

	runGit(t, root, "checkout", "-q", "feature")
	if msgs := verifyMsgs(t, root, defaultBranch); len(msgs) != 0 {
		t.Fatalf("merge-base should ignore diverged master cleanup, got %v", msgs)
	}

	replaceInFile(t, root, "docs/domain/order-management.md", "Submitted.", "Submitted via WorkerRuntime.")
	replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "存量无结构长段落。", "- **Owns**: 仅写拥有项。")
	msgs := verifyMsgs(t, root, defaultBranch)
	if !hasSub(msgs, "Domain must not introduce technical term `WorkerRuntime`") {
		t.Fatalf("expected tech term violation, got %v", msgs)
	}
	if !hasSub(msgs, "## Ownership must include both `- **Owns**:` and `- **Does not own**:`") {
		t.Fatalf("expected ownership shape violation, got %v", msgs)
	}

	cfg, _ := config.Load(root)
	if _, err := domain.Verify(root, cfg, "no-such-ref"); err == nil {
		t.Fatal("expected error for invalid git ref")
	}
}

func TestDerivedTitleAnnotationsDoNotTripIncrementalRatchets(t *testing.T) {
	root := seedFullValidRepo(t)
	replaceInFile(t, root, "docs/domain/order-management.md", "Orders.", "Orders. 存量行引用 `US-0001/AC-01` 且含 WorkerRuntime。")
	replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "- **Owns**: 模块职责。\n- **Does not own**: 相邻职责。", "存量无结构长段落，承接 `US-0001/AC-01`。")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "seed legacy")
	base := runGit(t, root, "rev-parse", "HEAD")

	replaceInFile(t, root, "docs/domain/order-management.md", "`US-0001/AC-01`", "`US-0001/AC-01`〔含 WorkerRuntime 规则名〕")
	replaceInFile(t, root, "docs/architecture/modules/order-runtime.md", "`US-0001/AC-01`", "`US-0001/AC-01`〔主路径〕")
	if msgs := verifyMsgs(t, root, base); len(msgs) != 0 {
		t.Fatalf("derived title annotations on legacy lines must not trip incremental ratchets, got %v", msgs)
	}

	rawModule, err := os.ReadFile(filepath.Join(root, "docs", "architecture", "modules", "order-runtime.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "docs/architecture/modules/order-runtime.md", string(rawModule)+"\n补充非 Ownership 节说明。\n")
	if msgs := verifyMsgs(t, root, base); len(msgs) != 0 {
		t.Fatalf("derived title inside untouched legacy ## Ownership must not trip ratchet when another section changes, got %v", msgs)
	}
}

func TestCodeFenceHandling(t *testing.T) {
	root := seedFullValidRepo(t)
	replaceInFile(t, root, "docs/domain/order-management.md", "Submitted.", "Submitted.\n\n```markdown\n## 领域服务\n```")
	if msgs := verifyMsgs(t, root, ""); len(msgs) != 0 {
		t.Fatalf("expected code-fenced heading ignored, got %v", msgs)
	}
}

func TestCLIVerifyDomainModes(t *testing.T) {
	root := seedFullValidRepo(t)

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "domain", "--repo", root}, &out, &errBuf)
	if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-domain verification clean." || errBuf.Len() != 0 {
		t.Fatalf("clean text failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "architecture", "--repo", root}, &out, &errBuf)
	if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-domain verification clean." || errBuf.Len() != 0 {
		t.Fatalf("architecture alias failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--json"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("clean json failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || !rep.OK || rep.Command != "verify domain" {
		t.Fatalf("unexpected clean json: %q err=%v", out.String(), err)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "US-0001/AC-01", "--trace", "US-9999/AC-99"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("trace text failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	wantTrace := "US-0001/AC-01\n  domain owner   : docs/domain/order-management.md\nUS-9999/AC-99\n  domain owner   : -\n"
	if out.String() != wantTrace {
		t.Fatalf("trace output=%q, want %q", out.String(), wantTrace)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "US-0001/AC-01", "--json"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("trace json failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	var tracePayload struct {
		Schema string               `json:"schema"`
		OK     bool                 `json:"ok"`
		Trace  []domain.TraceResult `json:"trace"`
	}
	if err := json.Unmarshal(out.Bytes(), &tracePayload); err != nil || !tracePayload.OK || len(tracePayload.Trace) != 1 || tracePayload.Trace[0].Anchor != "US-0001/AC-01" {
		t.Fatalf("unexpected trace json: %q err=%v", out.String(), err)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "BAD-ID"}, &out, &errBuf)
	if code != cli.ExitError || !strings.Contains(errBuf.String(), "FAIL: --trace expects US-NNNN/AC-XX; rejected: BAD-ID") {
		t.Fatalf("invalid trace text failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "BAD-ID", "--json"}, &out, &errBuf)
	if code != cli.ExitError || errBuf.Len() != 0 {
		t.Fatalf("invalid trace json failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	rep = report.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || !strings.Contains(rep.Error, "BAD-ID") {
		t.Fatalf("unexpected invalid trace json: %q", out.String())
	}

	writeFile(t, root, "src/stray/main.go", "package stray\n")
	runGit(t, root, "add", "src/stray/main.go")
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--production-ownership"}, &out, &errBuf)
	if code != cli.ExitViolations || !strings.Contains(errBuf.String(), "src/stray/main.go: 生产源文件不在") {
		t.Fatalf("production-ownership failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--production-ownership", "--json"}, &out, &errBuf)
	if code != cli.ExitViolations || errBuf.Len() != 0 {
		t.Fatalf("production-ownership json failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	rep = report.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || len(rep.Violations) != 1 {
		t.Fatalf("unexpected production-ownership json: %q", out.String())
	}
}

func TestTableRowsMissingTrailingPipeFailColumnCount(t *testing.T) {
	t.Run("runtime-carrier-row-missing-trailing-pipe", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(
			t,
			root,
			"docs/architecture/ownership.md",
			"| worker-runtime | `src/worker` | Worker Runtime |",
			"| worker-runtime | `src/worker` | Worker Runtime |\n| svc | `src/service` | Service",
		)
		msgs := verifyMsgs(t, root, "")
		if !hasSub(msgs, "docs/architecture/ownership.md 运行载体闭集第 5 行: 列数 2 != 3") {
			t.Fatalf("expected runtime row column-count violation, got %v", msgs)
		}
	})

	t.Run("carrier-capability-process-composition-rule-seam-rows-missing-trailing-pipe", func(t *testing.T) {
		root := seedFullValidRepo(t)
		replaceInFile(
			t,
			root,
			"docs/architecture/ownership.md",
			"| order-runtime | order-management | - | worker-runtime | none | none |",
			"| order-runtime | order-management | - | worker-runtime | none | none",
		)
		replaceInFile(
			t,
			root,
			"docs/architecture/ownership.md",
			"| primary-runtime | protocol-adapter | primary-runtime | pure | composition | domain rules |",
			"| primary-runtime | protocol-adapter | primary-runtime | pure | composition | domain rules",
		)
		replaceInFile(
			t,
			root,
			"docs/architecture/system-overview.md",
			"| protocol-translation | Protocol Translation | translation | domain rules |",
			"| protocol-translation | Protocol Translation | translation | domain rules |\n| extra-cap | Extra | duty | forbidden",
		)
		replaceInFile(
			t,
			root,
			"docs/architecture/system-overview.md",
			"| primary-runtime | resident-process | host | composition | domain rules |",
			"| primary-runtime | resident-process | host | composition | domain rules |\n| extra-proc | resident | host | duty | forbidden",
		)
		replaceInFile(
			t,
			root,
			"docs/domain/order-management.md",
			"| `US-0001/AC-01` | 提交订单后形成唯一订单 |",
			"| `US-0001/AC-01` | 提交订单后形成唯一订单",
		)
		replaceInFile(
			t,
			root,
			"docs/architecture/modules/order-runtime.md",
			"| consumes | `protocol-adapter` | consume-order | `protocol-adapter#publish-order` |",
			"| consumes | `protocol-adapter` | consume-order | `protocol-adapter#publish-order`",
		)
		msgs := verifyMsgs(t, root, "")
		for _, want := range []string{
			"docs/architecture/ownership.md 登记表第 4 行: 列数 5 != 6",
			"docs/architecture/ownership.md production composition root 表第 3 行: 列数 5 != 6",
			"docs/architecture/system-overview.md 架构能力表第 4 行: 列数 3 != 4",
			"docs/architecture/system-overview.md 生产执行拓扑表第 4 行: 列数 4 != 5",
			"docs/domain/order-management.md 本地业务规则与状态 row must reference exactly one `US-NNNN/AC-XX`",
			"docs/architecture/modules/order-runtime.md Seams 第 3 行: 列数 3 != 4",
		} {
			if !hasSub(msgs, want) {
				t.Fatalf("expected %q in %v", want, msgs)
			}
		}
	})
}

func TestUnownedPendingDeclarationOrder(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "docs/architecture/ownership.md", `
# Registry
## 运行载体闭集
| runtime | Root | 含义 |
|---|---|---|
| svc | `+"`packages/service`"+` | Service |
`)
	writeFile(t, root, "packages/service/main.go", "package svc\n")
	gitInitCommit(t, root)

	writeFile(t, root, "docs/.ssot.json", `{
  "unowned_pending": {
    "packages/service": "specific first",
    "packages": "broad second",
    "packages/z-stale": "stale z",
    "packages/a-stale": "stale a"
  }
}`)
	msgs := prodMsgs(t, root)
	wantCovered := "packages/service/main.go: 已被 docs/architecture/ownership.md 运行载体 Root 覆盖，须从待裁决清单 unowned_pending 删除 packages/service"
	if !slices.Contains(msgs, wantCovered) {
		t.Fatalf("expected JSON-first pending pick %q, got %v", wantCovered, msgs)
	}
	idxA := slices.Index(msgs, "待裁决清单 unowned_pending 条目 packages/a-stale 已无未归属的生产源文件，须删除")
	idxZ := slices.Index(msgs, "待裁决清单 unowned_pending 条目 packages/z-stale 已无未归属的生产源文件，须删除")
	if idxA < 0 || idxZ < 0 || idxA >= idxZ {
		t.Fatalf("expected stale pending entries sorted (a-stale before z-stale), got %v", msgs)
	}

	writeFile(t, root, "docs/.ssot.json", `{
  "unowned_pending": {
    "packages": "broad first",
    "packages/service": "specific second"
  }
}`)
	msgsRev := prodMsgs(t, root)
	wantRev := "packages/service/main.go: 已被 docs/architecture/ownership.md 运行载体 Root 覆盖，须从待裁决清单 unowned_pending 删除 packages"
	if !slices.Contains(msgsRev, wantRev) {
		t.Fatalf("expected reversed JSON-first pending pick %q, got %v", wantRev, msgsRev)
	}
}

func TestTraceMultiOwnerSlugOrder(t *testing.T) {
	root := seedFullValidRepo(t)
	domainBody := `
# Context
## Context 使命
M.
## 所有权边界
O.
## 统一语言
U.
## 已确认领域模型
D.
## 不变量
- ` + "`INV-01`" + `：规则。
## 本地业务规则与状态
| L2 验收 | 本地承载说明 |
|---|---|
| ` + "`US-0001/AC-01`" + ` | 承载说明 |
`
	writeFile(t, root, "docs/domain/a.md", domainBody)
	writeFile(t, root, "docs/domain/a-b.md", domainBody)

	results, err := domain.TraceAnchors(root, []string{"US-0001/AC-01", "US-9999/AC-99"})
	if err != nil {
		t.Fatal(err)
	}
	wantOwners := []string{"docs/domain/a.md", "docs/domain/a-b.md", "docs/domain/order-management.md"}
	if !slices.Equal(results[0].DomainOwners, wantOwners) {
		t.Fatalf("owners=%v, want slug order %v", results[0].DomainOwners, wantOwners)
	}
	if results[1].DomainOwners == nil || len(results[1].DomainOwners) != 0 {
		t.Fatalf("unowned trace owners=%#v, want non-nil empty slice", results[1].DomainOwners)
	}

	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "US-0001/AC-01", "--trace", "US-9999/AC-99"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("trace text failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	wantText := "US-0001/AC-01\n  domain owner   : docs/domain/a.md; docs/domain/a-b.md; docs/domain/order-management.md\nUS-9999/AC-99\n  domain owner   : -\n"
	if out.String() != wantText {
		t.Fatalf("trace text=%q, want %q", out.String(), wantText)
	}

	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "US-0001/AC-01", "--trace", "US-9999/AC-99", "--json"}, &out, &errBuf)
	if code != cli.ExitOK || errBuf.Len() != 0 {
		t.Fatalf("trace json failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if strings.Contains(out.String(), `"domain_owners":null`) {
		t.Fatalf("expected empty JSON array for unowned domain_owners, got %s", out.String())
	}
	var payload struct {
		Schema string               `json:"schema"`
		OK     bool                 `json:"ok"`
		Trace  []domain.TraceResult `json:"trace"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil || !payload.OK || len(payload.Trace) != 2 {
		t.Fatalf("unexpected trace json: %q err=%v", out.String(), err)
	}
	if !slices.Equal(payload.Trace[0].DomainOwners, wantOwners) || len(payload.Trace[1].DomainOwners) != 0 {
		t.Fatalf("unexpected trace entries: %+v", payload.Trace)
	}
}

func TestCLIExit2InputErrors(t *testing.T) {
	t.Run("invalid-against-ref", func(t *testing.T) {
		root := seedFullValidRepo(t)
		var out, errBuf bytes.Buffer
		code := cli.Execute([]string{"verify", "domain", "--repo", root, "--against", "nonexistent-ref-xyz"}, &out, &errBuf)
		if code != cli.ExitError || errBuf.Len() == 0 {
			t.Fatalf("expected exit 2 text error, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		code = cli.Execute([]string{"verify", "domain", "--repo", root, "--against", "nonexistent-ref-xyz", "--json"}, &out, &errBuf)
		if code != cli.ExitError || errBuf.Len() != 0 {
			t.Fatalf("expected exit 2 json error, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
		var rep report.Report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || rep.Error == "" || rep.Schema != report.Schema {
			t.Fatalf("unexpected exit-2 json report: %q err=%v", out.String(), err)
		}
	})

	t.Run("broken-config-json", func(t *testing.T) {
		root := seedFullValidRepo(t)
		writeFile(t, root, "docs/.ssot.json", "{broken json")
		var out, errBuf bytes.Buffer
		code := cli.Execute([]string{"verify", "domain", "--repo", root, "--json"}, &out, &errBuf)
		if code != cli.ExitError || errBuf.Len() != 0 {
			t.Fatalf("expected exit 2 json error, got code=%d out=%q err=%q", code, out.String(), errBuf.String())
		}
		var rep report.Report
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK || rep.Error == "" {
			t.Fatalf("unexpected broken-config json report: %q err=%v", out.String(), err)
		}
	})
}

func TestProductionOwnershipExemptsGeneratedFileWithLoneCR(t *testing.T) {
	root := seedFullValidRepo(t)
	writeFile(t, root, "src/stray/generated.go", "// Code generated by tool. DO NOT EDIT.\rpackage stray\r")
	runGit(t, root, "add", "src/stray/generated.go")
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	violations, err := domain.VerifyProductionOwnership(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("generated file reported as unowned: %v", violations)
	}
}

func TestExecuteValidationFailureDoesNotLeakTraceIntoFullVerification(t *testing.T) {
	root := seedFullValidRepo(t)
	var out, errBuf bytes.Buffer
	code := cli.Execute([]string{"verify", "domain", "--repo", root, "--trace", "US-0001/AC-01", "extra"}, &out, &errBuf)
	if code != cli.ExitError {
		t.Fatalf("first exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = cli.Execute([]string{"verify", "domain", "--repo", root}, &out, &errBuf)
	if code != cli.ExitOK || strings.TrimSpace(out.String()) != "PASS: to-domain verification clean." {
		t.Fatalf("second exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
	}
}

func TestIncrementalGitBatchFailureIsEnvironmentError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX fake git")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"failure", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			root := seedFullValidRepo(t)
			base := runGit(t, root, "rev-parse", "HEAD")
			binDir := t.TempDir()
			script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"cat-file\" ]; then\n  if [ \"$FAKE_GIT_MODE\" = malformed ]; then printf 'malformed\\n'; exit 0; fi\n  echo 'injected cat-file failure' >&2; exit 128\nfi\nexec %q \"$@\"\n", realGit)
			if err := os.WriteFile(filepath.Join(binDir, "git"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("FAKE_GIT_MODE", mode)
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			var out, errBuf bytes.Buffer
			code := cli.Execute([]string{"verify", "domain", "--repo", root, "--against", base}, &out, &errBuf)
			if code != cli.ExitError || !strings.Contains(errBuf.String(), "cannot read base") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errBuf.String())
			}
		})
	}
}
