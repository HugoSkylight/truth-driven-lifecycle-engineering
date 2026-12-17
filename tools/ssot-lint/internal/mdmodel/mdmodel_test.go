package mdmodel

import (
	"reflect"
	"strings"
	"testing"
)

func TestSectionsIgnoreHeadingsInsideCodeFences(t *testing.T) {
	src := strings.Join([]string{
		"# Title",
		"",
		"## 1. First",
		"body one",
		"```markdown",
		"## 1. Fake Heading",
		"| Fake | Table |",
		"|---|---|",
		"| a | b |",
		"```",
		"still body one",
		"",
		"## 2. Second",
		"### 2.1 Sub",
		"sub body",
		"",
	}, "\n")

	doc := Parse("test.md", []byte(src))
	if len(doc.Sections) != 4 {
		t.Fatalf("got %d sections: %+v, want 4", len(doc.Sections), doc.Sections)
	}
	if doc.Sections[1].Heading != "## 1. First" || doc.Sections[1].Title != "1. First" || doc.Sections[1].Level != 2 {
		t.Fatalf("unexpected section 1: %+v", doc.Sections[1])
	}
	body1 := string(doc.SectionBody(doc.Sections[1]))
	if !strings.Contains(body1, "## 1. Fake Heading") || !strings.Contains(body1, "still body one") {
		t.Fatalf("section 1 body truncated at fenced heading: %q", body1)
	}
	if len(doc.Tables) != 0 {
		t.Fatalf("expected 0 tables (table inside fence ignored), got %+v", doc.Tables)
	}
	if len(doc.CodeBlocks) != 1 || doc.CodeBlocks[0].Lang != "markdown" {
		t.Fatalf("unexpected code blocks: %+v", doc.CodeBlocks)
	}
	if doc.CodeBlocks[0].SectionIdx != 1 {
		t.Fatalf("code block owner=%d, want 1", doc.CodeBlocks[0].SectionIdx)
	}

	body2 := string(doc.SectionBody(doc.Sections[2]))
	if !strings.Contains(body2, "### 2.1 Sub") || !strings.Contains(body2, "sub body") {
		t.Fatalf("section 2 body should include level-3 subsection: %q", body2)
	}
}

func TestTablesCaptureValidMalformedAndEscapedPipes(t *testing.T) {
	src := strings.Join([]string{
		"# Doc",
		"",
		"## 3. Flow",
		"| 节点 | 类型 | 说明 |",
		"|---|---|---|",
		"| `UJ-01.S01` | step | 开始 \\| 重试 |",
		"| `UJ-01.S02` | step | 正常 | 多余列 |",
		"",
		"## 4. BadSep",
		"| 节点 | 类型 | 说明 |",
		"|---|---|---|---|",
		"| `UJ-01.S01` | step | 正常 |",
		"",
	}, "\n")

	doc := Parse("flow.md", []byte(src))
	if len(doc.Tables) != 2 {
		t.Fatalf("got %d tables: %+v, want 2", len(doc.Tables), doc.Tables)
	}

	t0 := doc.Tables[0]
	if !reflect.DeepEqual(t0.Headers, []string{"节点", "类型", "说明"}) {
		t.Fatalf("t0 headers=%v", t0.Headers)
	}
	if len(t0.Rows) != 1 || t0.Rows[0].Cells[2] != "开始 | 重试" {
		t.Fatalf("t0 rows=%+v", t0.Rows)
	}
	if len(t0.Malformed) != 1 || len(t0.Malformed[0].Cells) != 4 {
		t.Fatalf("t0 malformed=%+v", t0.Malformed)
	}
	if t0.SectionIdx < 0 || t0.SectionIdx >= len(doc.Sections) || doc.Sections[t0.SectionIdx].Heading != "## 3. Flow" {
		t.Fatalf("t0 section index=%d sections=%+v", t0.SectionIdx, doc.Sections)
	}

	t1 := doc.Tables[1]
	if len(t1.Malformed) != 1 || t1.Malformed[0].Raw != "|---|---|---|---|" {
		t.Fatalf("t1 malformed=%+v", t1.Malformed)
	}
	if len(t1.Rows) != 1 || t1.Rows[0].Cells[0] != "`UJ-01.S01`" {
		t.Fatalf("t1 rows=%+v", t1.Rows)
	}
}

func TestCRLFNormalizedWithoutBreakingOffsets(t *testing.T) {
	src := "# H1\r\n\r\n## 1. A\r\n```mermaid\r\nflowchart TD\r\n```\r\n"
	doc := Parse("crlf.md", []byte(src))
	if strings.Contains(string(doc.Source), "\r") {
		t.Fatal("expected CRLF normalized to LF")
	}
	if len(doc.Sections) != 2 || doc.Sections[1].Line != 3 {
		t.Fatalf("unexpected sections: %+v", doc.Sections)
	}
	if len(doc.CodeBlocks) != 1 || doc.CodeBlocks[0].Lang != "mermaid" || doc.CodeBlocks[0].Body != "flowchart TD\n" {
		t.Fatalf("unexpected code blocks: %+v", doc.CodeBlocks)
	}
}

func TestSplitTableCellsEscapedPipes(t *testing.T) {
	cells := SplitTableCells(`| a \| b | c | d \|`, true)
	want := []string{"a | b", "c", "d |"}
	if !reflect.DeepEqual(cells, want) {
		t.Fatalf("got %q, want %q", cells, want)
	}
}

func TestHeaderOnlyTableAndEmptyCodeFence(t *testing.T) {
	src := strings.Join([]string{
		"# Doc",
		"",
		"## 1. Empty",
		"| A | B |",
		"|---|---|",
		"",
		"```",
		"```",
		"",
	}, "\n")

	doc := Parse("empty.md", []byte(src))
	if len(doc.Tables) != 1 || !reflect.DeepEqual(doc.Tables[0].Headers, []string{"A", "B"}) || len(doc.Tables[0].Rows) != 0 {
		t.Fatalf("unexpected header-only table: %+v", doc.Tables)
	}
	if len(doc.CodeBlocks) != 1 || doc.CodeBlocks[0].Body != "" || doc.CodeBlocks[0].Lang != "" {
		t.Fatalf("unexpected empty code block: %+v", doc.CodeBlocks)
	}
}
