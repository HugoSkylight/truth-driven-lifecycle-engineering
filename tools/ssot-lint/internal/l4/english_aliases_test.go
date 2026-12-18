package l4

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func englishStandaloneContract() string {
	return `# Order Core L4 Contract

## 1. Contract Boundary
- **Contract slug**: ` + "`order-core`" + `
- **Non-goals**: Transport protocol parsing.
- **Implementation freedom**: Internal storage structure and ID generation.

### Invariants & Non-Negotiables
- ` + "`INV-01`" + `: Persisted order amounts must be strictly positive; non-positive inputs must never mutate state.

## 2. Design Diagrams
### Class Diagram
` + "```mermaid" + `
classDiagram
    class OrderService {
        <<seam>>
        +create(amount int) Order
    }
` + "```" + `

## 3. Verification Ledger
### FT
| ID | Seam & Upstream Anchors | Rules & Rejects |
|---|---|---|
| ` + "`FT-01`" + ` | ` + "`OrderService`" + ` | Positive amount creates an order and reads back the exact amount. Reject: returns zero amount or drops write |
| ` + "`FT-02`" + ` | ` + "`OrderService`" + ` | Zero or negative amount raises an error without mutating state. Reject: silently accepts non-positive amount |

### PBT
| ID | Invariant Anchor | ForAll | Hold |
|---|---|---|---|
| ` + "`PBT-01`" + ` | ` + "`INV-01`" + ` | Any integer ` + "`amount <= 0`" + ` | ` + "`OrderService.create(amount)`" + ` rejects and ledger length stays unchanged |
`
}

func TestEnglishContractAliasesAccepted(t *testing.T) {
	root := t.TempDir()
	contractPath := filepath.Join(root, "docs", "contracts", "order-core-contract.md")
	if err := os.MkdirAll(filepath.Dir(contractPath), 0o755); err != nil {
		t.Fatal(err)
	}
	body := englishStandaloneContract()
	if err := os.WriteFile(contractPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := ParseContract(contractPath)
	if err != nil {
		t.Fatalf("ParseContract failed: %v", err)
	}
	if c.Slug != "order-core" {
		t.Fatalf("expected slug order-core, got %q", c.Slug)
	}
	if len(c.Diagrams) != 1 {
		t.Fatalf("expected 1 diagram, got %d", len(c.Diagrams))
	}
	if len(c.Tests) != 3 {
		t.Fatalf("expected 3 canonical tests (2 FT + 1 PBT), got %d", len(c.Tests))
	}
	for _, tc := range c.Tests {
		if !tc.Canonical {
			t.Fatalf("expected test %s to be marked canonical", tc.Identity)
		}
	}
	invs := declaredInvariants(body)
	if len(invs) != 1 || invs[0] != "INV-01" {
		t.Fatalf("expected declared invariant INV-01, got %v", invs)
	}

	errs, err := VerifyContract(root, c, VerifyOptions{})
	if err != nil {
		t.Fatalf("VerifyContract returned error: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("expected 0 verification errors for canonical English contract, got: %v", errs)
	}
}

func TestEnglishContractAliasesRejectInvalidCases(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(string) string
		wantErr string
	}{
		{
			name: "mixed chinese and english H2 sections rejected",
			mutate: func(s string) string {
				return strings.Replace(s, "## 2. Design Diagrams", "## 2. 设计图", 1)
			},
			wantErr: "expected three sections",
		},
		{
			name: "missing invariants subsection rejected",
			mutate: func(s string) string {
				return strings.Replace(s, "### Invariants & Non-Negotiables\n- `INV-01`: Persisted order amounts must be strictly positive; non-positive inputs must never mutate state.\n", "", 1)
			},
			wantErr: "Invariants & Non-Negotiables",
		},
		{
			name: "english Storage Model subheading rejected",
			mutate: func(s string) string {
				return strings.Replace(s, "### Class Diagram", "### Storage Model\n- orders table\n\n### Class Diagram", 1)
			},
			wantErr: "erDiagram are forbidden",
		},
		{
			name: "invalid FT header rejected",
			mutate: func(s string) string {
				return strings.Replace(s, "| ID | Seam & Upstream Anchors | Rules & Rejects |", "| ID | Seam | Rule |", 1)
			},
			wantErr: "FT table header must be",
		},
		{
			name: "invalid PBT header rejected",
			mutate: func(s string) string {
				return strings.Replace(s, "| ID | Invariant Anchor | ForAll | Hold |", "| ID | Anchor | ForAll | Hold |", 1)
			},
			wantErr: "PBT table header must be",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			contractPath := filepath.Join(root, "docs", "contracts", "order-core-contract.md")
			if err := os.MkdirAll(filepath.Dir(contractPath), 0o755); err != nil {
				t.Fatal(err)
			}
			body := tc.mutate(englishStandaloneContract())
			if err := os.WriteFile(contractPath, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := ParseContract(contractPath)
			if err != nil {
				t.Fatalf("ParseContract failed: %v", err)
			}
			errs, err := VerifyContract(root, c, VerifyOptions{})
			if err != nil {
				t.Fatalf("VerifyContract returned error: %v", err)
			}
			joined := strings.Join(errs, "\n")
			if !strings.Contains(joined, tc.wantErr) {
				t.Fatalf("expected error containing %q, got:\n%s", tc.wantErr, joined)
			}
		})
	}
}
