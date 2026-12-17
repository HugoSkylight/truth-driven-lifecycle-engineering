package l4

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

func TestOrphanAcceptanceViolations(t *testing.T) {
	t.Run("covered acceptance passes", func(t *testing.T) {
		fx := newRepoFixture(t)
		errs, err := OrphanAcceptanceViolations(fx.root)
		if err != nil || len(errs) != 0 {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
	t.Run("acceptance without contract row rejected", func(t *testing.T) {
		fx := newRepoFixture(t)
		fx.write("docs/user-story/US-0001-sample.md", fx.read("docs/user-story/US-0001-sample.md")+"| AC-02 | Rule | 拒绝错代际 |\n")
		errs, err := OrphanAcceptanceViolations(fx.root)
		if err != nil || !slices.Equal(errs, []string{"US-0001/AC-02: no Contract FT/PBT row proves this User Story acceptance"}) {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
	t.Run("design_blocked row is not proof", func(t *testing.T) {
		fx := newRepoFixture(t)
		row := "| FT-01 | View; US-0001/AC-01; sample-module#read-view | 有效输入读回提交结果；Reject: 错代际 |"
		fx.rewrite(row, strings.Replace(row, " | 有效", " | `design_blocked`：有效", 1))
		errs, err := OrphanAcceptanceViolations(fx.root)
		if err != nil || !slices.Equal(errs, []string{"US-0001/AC-01: no Contract FT/PBT row proves this User Story acceptance"}) {
			t.Fatalf("got %v, %v", errs, err)
		}
	})
}

func TestPBTAntiFakeGreen(t *testing.T) {
	newPBTFixture := func(t *testing.T) *repoFixture {
		t.Helper()
		fx := newRepoFixture(t)
		fx.rewrite(
			"### PBT\n\n| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|",
			"### PBT\n\n| ID | 不变量锚点 | ForAll | Hold |\n|---|---|---|---|\n| PBT-01 | US-0001/AC-01 | 任意结果 | 结果读回一致 |",
		)
		return fx
	}
	checkPBT := func(t *testing.T, fx *repoFixture, rel, body string) []string {
		t.Helper()
		marker := "//"
		if strings.HasSuffix(rel, ".py") {
			marker = "#"
		}
		fx.write(rel, strings.ReplaceAll(body, "{covers}", marker+" @covers(sample/PBT-01)"))
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyImplementationReadiness(fx.root, c, ReadinessOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range errs {
			if strings.Contains(e, "PBT-01") {
				out = append(out, e)
			}
		}
		return out
	}

	t.Run("row without covers claim rejected", func(t *testing.T) {
		fx := newPBTFixture(t)
		c, err := ParseContract(fx.contract)
		if err != nil {
			t.Fatal(err)
		}
		errs, err := VerifyImplementationReadiness(fx.root, c, ReadinessOptions{})
		if err != nil || !slices.Contains(errs, "sample/PBT-01: no @covers(sample/PBT-01) claim in any test source") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})

	t.Run("python property requires @given", func(t *testing.T) {
		fx := newPBTFixture(t)
		errs := checkPBT(t, fx, "pkg/sample/property_test.py", "import unittest\n\n\nclass P(unittest.TestCase):\n    {covers}\n    def test_property(self):\n        assert True\n")
		if len(errs) == 0 || !strings.Contains(errs[0], "not-property") {
			t.Fatalf("expected not-property, got %v", errs)
		}
		errsOK := checkPBT(t, fx, "pkg/sample/property_test.py", "from hypothesis import given\nimport unittest\n\n\nclass P(unittest.TestCase):\n    {covers}\n    @given(1)\n    def test_property(self, value):\n        assert value\n")
		if len(errsOK) != 0 {
			t.Fatalf("expected clean readiness, got %v", errsOK)
		}
	})

	t.Run("go property requires rapid and non-hollow body", func(t *testing.T) {
		fx := newPBTFixture(t)
		if errs := checkPBT(t, fx, "pkg/sample/property_test.go", "package tests\n\n{covers}\nfunc TestProperty(t *testing.T) { _ = 1 }\n"); len(errs) == 0 {
			t.Fatal("expected error without rapid")
		}
		hollowErrs := checkPBT(t, fx, "pkg/sample/property_test.go", "package tests\n\nimport \"pgregory.net/rapid\"\n\n{covers}\nfunc TestProperty(t *testing.T) { rapid.Check(t, func(t *rapid.T) {}) }\n")
		if !containsSubstring(hollowErrs, "is hollow (no assertion can fail)") {
			t.Fatalf("expected hollow error, got %v", hollowErrs)
		}
		okErrs := checkPBT(t, fx, "pkg/sample/property_test.go", "package tests\n\nimport \"pgregory.net/rapid\"\n\n{covers}\nfunc TestProperty(t *testing.T) {\n\trapid.Check(t, func(rt *rapid.T) {\n\t\tif rapid.Int().Draw(rt, \"n\") < 0 {\n\t\t\trt.Fatal(\"neg\")\n\t\t}\n\t})\n}\n")
		if len(okErrs) != 0 {
			t.Fatalf("expected clean Go rapid property, got %v", okErrs)
		}
	})

	t.Run("typescript and rust anchors are language specific", func(t *testing.T) {
		fx := newPBTFixture(t)
		if errs := checkPBT(t, fx, "pkg/sample/property.ts", "{covers}\nfunction testProperty() { expect(actual).toBe(1); }\n"); len(errs) == 0 {
			t.Fatal("expected TS non-property error")
		}
		if errs := checkPBT(t, fx, "pkg/sample/property.ts", "{covers}\nfunction testProperty() { fc.assert(fc.property(fc.integer(), (n) => n === n)); }\n"); len(errs) != 0 {
			t.Fatalf("expected clean TS fast-check, got %v", errs)
		}
		_ = os.Remove(filepath.Join(fx.root, "pkg/sample/property.ts"))

		if errs := checkPBT(t, fx, "pkg/sample/property.rs", "{covers}\n#[test]\nfn test_property() { assert!(actual > 0); }\n"); len(errs) == 0 {
			t.Fatal("expected Rust non-property error")
		}
		if errs := checkPBT(t, fx, "pkg/sample/property.rs", "proptest! {\n    {covers}\n    #[test]\n    fn test_property(x in 0..10i32) { prop_assert!(x >= 0); }\n}\n"); len(errs) != 0 {
			t.Fatalf("expected clean Rust proptest, got %v", errs)
		}
	})
}

func newE2EFixture(t *testing.T) *repoFixture {
	t.Helper()
	fx := newRepoFixture(t)
	fx.write("docs/.ssot.json", `{"scan_roots":["pkg","capabilities","testkit","apps","suites"]}`)
	fx.write(
		"docs/architecture/ownership.md",
		"# 归属\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
			"| orders | `capabilities/orders` | Orders |\n"+
			"| inventory | `capabilities/inventory` | Inventory |\n\n"+
			"## 承载登记表\n\n| Carrier | Context | Runtime |\n|---|---|---|\n"+
			"| order-carrier | order-context | orders |\n"+
			"| inventory-carrier | inventory-context | inventory |\n",
	)
	fx.write(
		"docs/architecture/system-overview.md",
		"# System Overview\n\n## 端到端跨载体主链路\n\n### E2E-01 跨载体主路径\n\n"+
			"```mermaid\nsequenceDiagram\n    participant order-carrier\n    participant inventory-carrier\n"+
			"    order-carrier->>inventory-carrier: reserve\n```\n",
	)
	return fx
}

func TestE2EMultiCarrierRedline(t *testing.T) {
	t.Run("single carrier Go rejected and multi-carrier passes", func(t *testing.T) {
		fx := newE2EFixture(t)
		fx.write("capabilities/orders/order_flow_test.go", "package orders\n\nimport \"testing\"\n\n// @covers(E2E-01)\nfunc TestOrderOnly(t *testing.T) {\n\tt.Fatal(\"orders\")\n}\n")
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "must cross at least 2 runtime/carrier boundaries") {
			t.Fatalf("got %v, %v", errs, err)
		}
		fx.write("capabilities/orders/order_flow_test.go", "package orders\n\nimport (\n\t\"testing\"\n\t_ \"example.com/shop/capabilities/inventory/client\"\n)\n\n// @covers(E2E-01)\nfunc TestOrderToInventory(t *testing.T) {\n\tt.Fatal(\"inventory\")\n}\n")
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean closure, got %v, %v", errs, err)
		}
	})

	t.Run("TS E2E claim checks carrier boundaries", func(t *testing.T) {
		fx := newE2EFixture(t)
		fx.write("capabilities/orders/order_flow.test.ts", "// @covers(E2E-01)\nit(\"order_only_ts_flow\", () => {\n  expect(actual).toBe(1);\n});\n")
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "must cross at least 2 runtime/carrier boundaries") {
			t.Fatalf("got %v, %v", errs, err)
		}
		fx.write("capabilities/orders/order_flow.test.ts", "import { reserveStock } from \"capabilities/inventory/client\";\n\n// @covers(E2E-01)\nit(\"order_to_inventory_ts_flow\", { timeout: 5000 }, async ({ page }) => {\n  expect(reserveStock(page)).toBe(1);\n});\n")
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected clean TS closure, got %v, %v", errs, err)
		}
	})

	t.Run("unclaimed E2E flow rejected", func(t *testing.T) {
		fx := newE2EFixture(t)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !slices.Contains(errs, "E2E-01: L3 flow is not claimed by any @covers(E2E-01) test") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})

	t.Run("configured harness on arbitrary path rejects single runtime and fake hints", func(t *testing.T) {
		fx := newE2EFixture(t)
		fx.write(
			"docs/architecture/ownership.md",
			"# 归属\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
				"| orders | `capabilities/orders` | Orders |\n"+
				"| inventory | `capabilities/inventory` | Inventory |\n"+
				"| journey-runner | `testkit/journey` | Harness |\n\n"+
				"## 承载登记表\n\n| Carrier | Context | Runtime |\n|---|---|---|\n"+
				"| order-carrier | order-context | orders |\n"+
				"| inventory-carrier | inventory-context | inventory |\n",
		)
		fx.write("docs/.ssot.json", `{"scan_roots":["pkg","capabilities","testkit"],"e2e_harness_runtimes":["journey-runner"]}`)
		fx.write(
			"testkit/journey/single/flow_test.go",
			"package single\n\nimport (\n\t\"testing\"\n\t_ \"example.com/shop/capabilities/orders/client\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestSingleHarnessMock(t *testing.T) {\n"+
				"\tcases := []string{\n\t\t\"capabilities/inventory\",\n\t}\n"+
				"\tif len(cases) == 0 { t.Fatal(\"empty\") } // calls inventory via http.NewRequest\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "must cross at least 2 runtime/carrier boundaries") {
			t.Fatalf("got %v, %v", errs, err)
		}
	})

	t.Run("function-scoped E2E rejects uncalled helper and local unit", func(t *testing.T) {
		fx := newE2EFixture(t)
		fx.write(
			"docs/architecture/ownership.md",
			"# 归属\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
				"| orders | `capabilities/orders` | Orders |\n"+
				"| inventory | `capabilities/inventory` | Inventory |\n"+
				"| billing | `capabilities/billing` | Billing |\n"+
				"| journey-runner | `testkit/journey` | Harness |\n\n"+
				"## 承载登记表\n\n| Carrier | Context | Runtime |\n|---|---|---|\n"+
				"| order-carrier | order-context | orders |\n"+
				"| inventory-carrier | inventory-context | inventory |\n",
		)
		cfgBytes, _ := json.Marshal(map[string]any{
			"scan_roots":           []string{"pkg", "capabilities", "testkit"},
			"e2e_harness_runtimes": []string{"journey-runner"},
			"e2e_runtime_peer_patterns": map[string]string{
				"inventory": `\bObserveInventory(?=Daemon)`,
			},
			"e2e_proto_service_map": map[string]string{
				"shop/contracts/inventory/v1": "inventory",
				"billing":                     "billing",
			},
		})
		fx.write("docs/.ssot.json", string(cfgBytes))

		fx.write(
			"testkit/journey/fulfillment/host_observation.go",
			"package fulfillment\n\nimport \"os/exec\"\n\n"+
				"func ObserveInventoryDaemon() {\n"+
				"\t_ = exec.Command(\"true\").Run()\n}\n",
		)
		flowTest := fx.write(
			"testkit/journey/fulfillment/flow_test.go",
			"package fulfillment\n\nimport (\n\t\"testing\"\n"+
				"\t_ \"shop/orders/internal/fulfillment\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestOrderFulfillment(t *testing.T) {\n\tt.Fatal(\"orders\")\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "flow_test.go") {
			t.Fatalf("expected uncalled exec helper rejected, got %v, %v", errs, err)
		}
		_ = os.Remove(flowTest)

		fx.write(
			"testkit/journey/settlement/order_driver.go",
			"package settlement\n\nimport (\n\t\"google.golang.org/grpc\"\n"+
				"\tinventoryv1 \"shop/contracts/inventory/v1\"\n"+
				"\tbillingv1 \"shop/contracts/billing/v1\"\n)\n\n"+
				"type OrderDriver struct{}\n"+
				"func (d *OrderDriver) Close() error { return nil }\n"+
				"func NewOrderDriver() *OrderDriver {\n"+
				"\tconn, _ := grpc.NewClient(\"passthrough:///x\")\n"+
				"\t_ = inventoryv1.NewInventoryServiceClient(conn)\n"+
				"\t_ = billingv1.NewBillingServiceClient(conn)\n"+
				"\treturn &OrderDriver{}\n}\n",
		)
		unitTest := fx.write(
			"testkit/journey/settlement/receipt_writer_test.go",
			"package settlement\n\nimport \"testing\"\n\n"+
				"type localCloser struct{}\nfunc (localCloser) Close() error { return nil }\n\n"+
				"// @covers(E2E-01)\nfunc TestReceiptWriterCloses(t *testing.T) {\n"+
				"\tvar c localCloser\n\tif err := c.Close(); err != nil { t.Fatal(err) }\n}\n",
		)
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "receipt_writer_test.go") {
			t.Fatalf("expected local unit rejected, got %v, %v", errs, err)
		}
		fx.write(
			"testkit/journey/settlement/receipt_writer_test.go",
			"package settlement\n\nimport \"testing\"\n\n"+
				"// @covers(E2E-01)\nfunc TestOrderDriverRunsE2E(t *testing.T) {\n"+
				"\td := NewOrderDriver()\n\tif err := d.Close(); err != nil { t.Fatal(err) }\n}\n",
		)
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected custom-path mapped proto E2E pass, got %v, %v", errs, err)
		}
		_ = os.Remove(unitTest)

	})

	t.Run("mapped proto descriptor without RPC dial does not count", func(t *testing.T) {
		fx := newE2EFixture(t)
		cfgBytes, _ := json.Marshal(map[string]any{
			"scan_roots":            []string{"pkg", "capabilities"},
			"e2e_proto_service_map": map[string]string{"shop/contracts/inventory/v1": "inventory"},
		})
		fx.write("docs/.ssot.json", string(cfgBytes))
		fx.write(
			"capabilities/orders/descriptor_test.go",
			"package orders\n\nimport (\n\t\"testing\"\n"+
				"\tinventoryv1 \"shop/contracts/inventory/v1\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestMappedProtoDescriptorOnly(t *testing.T) {\n"+
				"\tif inventoryv1.Descriptor == nil { t.Fatal(\"nil\") }\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "descriptor_test.go") {
			t.Fatalf("expected mapped bare descriptor rejected, got %v, %v", errs, err)
		}
	})

	t.Run("unregistered proto and peer targets do not count", func(t *testing.T) {
		fx := newE2EFixture(t)
		cfgBytes, _ := json.Marshal(map[string]any{
			"scan_roots":                []string{"pkg", "capabilities"},
			"e2e_proto_service_map":     map[string]string{"shop/contracts/inventory/v1": "missing"},
			"e2e_runtime_peer_patterns": map[string]string{"missing": `\bObserveMissing(?=Daemon)`},
		})
		fx.write("docs/.ssot.json", string(cfgBytes))
		fx.write(
			"capabilities/orders/unregistered_test.go",
			"package orders\n\nimport (\n\t\"testing\"\n\t\"google.golang.org/grpc\"\n"+
				"\tinventoryv1 \"shop/contracts/inventory/v1\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestUnregisteredProtoTarget(t *testing.T) {\n"+
				"\tconn, err := grpc.NewClient(\"passthrough:///x\")\n\tif err != nil { t.Fatal(err) }\n"+
				"\t_ = inventoryv1.NewInventoryClient(conn)\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "unregistered_test.go") {
			t.Fatalf("expected unregistered proto target rejected, got %v, %v", errs, err)
		}
		fx.write(
			"capabilities/orders/unregistered_test.go",
			"package orders\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n"+
				"func ObserveMissingDaemon() {}\n\n"+
				"// @covers(E2E-01)\nfunc TestUnregisteredPeerTarget(t *testing.T) {\n"+
				"\tif err := exec.Command(\"true\").Run(); err != nil { t.Fatal(err) }\n\tObserveMissingDaemon()\n}\n",
		)
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "unregistered_test.go") {
			t.Fatalf("expected unregistered peer target rejected, got %v, %v", errs, err)
		}
	})

	t.Run("project config peer patterns and full import path precedence", func(t *testing.T) {
		fx := newE2EFixture(t)
		execTest := fx.write(
			"capabilities/orders/exec_test.go",
			"package orders\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\n"+
				"func ObserveInventoryDaemon() {}\n\n"+
				"// @covers(E2E-01)\nfunc TestExecPeerBoundary(t *testing.T) {\n"+
				"\tif err := exec.Command(\"true\").Run(); err != nil { t.Fatal(err) }\n\tObserveInventoryDaemon()\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "must cross at least 2 runtime/carrier boundaries") {
			t.Fatalf("expected exec peer rejected without config, got %v, %v", errs, err)
		}
		cfgBytes, _ := json.Marshal(map[string]any{
			"scan_roots":                []string{"pkg", "capabilities", "apps"},
			"e2e_runtime_peer_patterns": map[string]string{"inventory": `\bObserveInventory(?=Daemon)`},
			"e2e_proto_service_map": map[string]string{
				"inventory":                   "orders",
				"shop/contracts/inventory/v1": "inventory",
			},
		})
		fx.write("docs/.ssot.json", string(cfgBytes))
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected exec peer accepted with config, got %v, %v", errs, err)
		}

		fx.write(
			"capabilities/orders/exec_test.go",
			"package orders\n\nimport (\n\t\"testing\"\n\t\"google.golang.org/grpc\"\n"+
				"\tinventoryv1 \"shop/contracts/inventory/v1\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestMappedProtoDial(t *testing.T) {\n"+
				"\tconn, err := grpc.NewClient(\"passthrough:///x\")\n\tif err != nil { t.Fatal(err) }\n"+
				"\t_ = inventoryv1.NewInventoryClient(conn)\n}\n",
		)
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected exact custom import path mapping to win, got %v, %v", errs, err)
		}

		fx.write(
			"docs/architecture/ownership.md",
			"# 归属\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
				"| orders | `apps/orders/service` | Orders |\n"+
				"| inventory | `apps/inventory/service` | Inventory |\n\n"+
				"## 承载登记表\n\n| Carrier | Context | Runtime |\n|---|---|---|\n"+
				"| order-carrier | order-context | orders |\n"+
				"| inventory-carrier | inventory-context | inventory |\n",
		)
		_ = os.Remove(execTest)
		fx.write(
			"apps/orders/service/ambiguous_test.go",
			"package orders\n\nimport (\n\t\"testing\"\n\t_ \"shop/service/internal/helper\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestAmbiguousTailDoesNotGuess(t *testing.T) {\n\tt.Fatal(\"ambiguous\")\n}\n",
		)
		errs, err = CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || !containsSubstring(errs, "ambiguous_test.go") {
			t.Fatalf("expected ambiguous tail rejected, got %v, %v", errs, err)
		}
	})

	t.Run("runtime without Context is not inferred as harness from e2e path", func(t *testing.T) {
		fx := newE2EFixture(t)
		fx.write(
			"docs/architecture/ownership.md",
			"# 归属\n\n## 运行载体闭集\n\n| runtime | Root | 含义 |\n|---|---|---|\n"+
				"| orders | `capabilities/orders` | Orders |\n"+
				"| inventory | `capabilities/inventory` | Inventory |\n"+
				"| auditing | `suites/e2e/auditing` | Auditing |\n\n"+
				"## 承载登记表\n\n| Carrier | Context | Runtime |\n|---|---|---|\n"+
				"| order-carrier | order-context | orders |\n"+
				"| inventory-carrier | inventory-context | inventory |\n"+
				"| audit-carrier | - | auditing |\n",
		)
		fx.write(
			"suites/e2e/auditing/audit_flow_test.go",
			"package auditing\n\nimport (\n\t\"testing\"\n\t_ \"example.com/shop/capabilities/inventory/client\"\n)\n\n"+
				"// @covers(E2E-01)\nfunc TestAuditToInventory(t *testing.T) {\n\tt.Fatal(\"inventory\")\n}\n",
		)
		errs, err := CoversClosureViolations(fx.root, CoversClosureOptions{})
		if err != nil || len(errs) != 0 {
			t.Fatalf("expected no-Context business runtime to remain productive, got %v, %v", errs, err)
		}
	})
}

func TestDedicatedHarnessRuntimesValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		runtime string
		want    string
	}{
		{name: "unknown runtime", runtime: "missing", want: `unknown runtime "missing"`},
		{name: "production runtime conflict", runtime: "orders", want: `runtime "orders" is a production carrier`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newE2EFixture(t)
			rtRoots, _, _, _, err := OwnershipRuntimeRoots(fx.root)
			if err != nil {
				t.Fatal(err)
			}
			_, err = DedicatedHarnessRuntimes(fx.root, rtRoots, []string{tc.runtime})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
	t.Run("empty runtime root", func(t *testing.T) {
		fx := newE2EFixture(t)
		ownership := fx.read("docs/architecture/ownership.md")
		fx.write(
			"docs/architecture/ownership.md",
			strings.Replace(ownership, "\n\n## 承载登记表", "\n| journey-runner | `-` | Harness |\n\n## 承载登记表", 1),
		)
		rtRoots, _, _, _, err := OwnershipRuntimeRoots(fx.root)
		if err != nil {
			t.Fatal(err)
		}
		_, err = DedicatedHarnessRuntimes(fx.root, rtRoots, []string{"journey-runner"})
		want := `runtime "journey-runner" has no non-empty Root`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, err)
		}
	})
}

func TestSymbolLookupNotRunErrorPropagation(t *testing.T) {
	fx := newRepoFixture(t)
	c, err := ParseContract(fx.contract)
	if err != nil {
		t.Fatal(err)
	}
	notRunLookup := func(filePath, text, symbol string) (bool, error) {
		return false, &symbols.NotRunError{Lang: ".py", Tool: "ast-grep", Reason: "missing"}
	}

	_, err = VerifyImplementationReadiness(fx.root, c, ReadinessOptions{SymbolLookup: notRunLookup})
	var nr *symbols.NotRunError
	if !errors.As(err, &nr) {
		t.Fatalf("VerifyImplementationReadiness expected *symbols.NotRunError, got %v", err)
	}

	_, _, err = AuditLandings(fx.root, []string{fx.contract}, ReadinessOptions{SymbolLookup: notRunLookup}, nil)
	if !errors.As(err, &nr) {
		t.Fatalf("AuditLandings expected *symbols.NotRunError, got %v", err)
	}

	e2eFx := newE2EFixture(t)
	e2eFx.write("capabilities/orders/lookup_flow.test.ts", "import { reserveStock } from \"capabilities/inventory/client\";\n// @covers(E2E-01)\nit(\"flow\", () => { expect(reserveStock()).toBe(1); });\n")
	_, err = CoversClosureViolations(e2eFx.root, CoversClosureOptions{SymbolLookup: notRunLookup})
	if !errors.As(err, &nr) {
		t.Fatalf("CoversClosureViolations expected *symbols.NotRunError, got %v", err)
	}
}
