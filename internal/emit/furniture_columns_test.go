package emit

import (
	"strings"
	"testing"

	"github.com/kevinzehnder/docc/internal/docx"
	"github.com/kevinzehnder/docc/internal/ir"
	"github.com/kevinzehnder/docc/internal/theme"
)

func columnsTestLength(t *testing.T, s string) theme.Length {
	t.Helper()
	l, err := theme.ParseLength(s)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestFurnitureColumnsWrapSeparatelyAndOmitMissingLines(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{Columns: []theme.LineColumn{
		{Width: columnsTestLength(t, "100mm"), Lines: []theme.Line{
			{Style: "Standard", Text: "{{ recipient.name }}"},
			{Style: "Standard", Text: "represented by {{ vertreter }}", IfNonempty: "vertreter"},
		}},
		{Width: columnsTestLength(t, "50mm"), PaddingLeft: columnsTestLength(t, "5mm"), Lines: []theme.Line{
			{Style: "Standard", Text: "{{ recipient.organization }}"},
		}},
	}}}

	for _, withRep := range []bool{false, true} {
		meta := map[string]any{"recipient": map[string]any{"name": "A Long Party Name", "organization": "Respondent and Counterclaimant"}}
		if withRep {
			meta["vertreter"] = "Counsel's name"
		}
		doc, err := Build(&ir.Document{Meta: meta}, testSchema(), th, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Body) != 1 {
			t.Fatalf("got %d blocks, want one furniture row", len(doc.Body))
		}
		table, ok := doc.Body[0].(docx.Table)
		if !ok || len(table.Rows) != 1 || !table.Rows[0].CantSplit || len(table.Rows[0].Cells) != 2 {
			t.Fatalf("want one borderless two-cell row, got %#v", doc.Body[0])
		}
		left, right := table.Rows[0].Cells[0], table.Rows[0].Cells[1]
		wantLeft := 1
		if withRep {
			wantLeft++
		}
		if len(left.Blocks) != wantLeft {
			t.Errorf("withRep = %v: got %d left paragraphs, want %d", withRep, len(left.Blocks), wantLeft)
		}
		if len(right.Blocks) != 1 || right.Margins.Left != docx.Mm(5) {
			t.Fatalf("right cell lost text or padding: %+v", right)
		}
		body := xml(t, doc)
		if !strings.Contains(body, "A Long Party Name") || !strings.Contains(body, "Respondent and Counterclaimant") ||
			strings.Contains(body, "represented by Counsel's name") != withRep || strings.Contains(body, "<w:tab/>") {
			t.Errorf("unexpected furniture contents: %s", body)
		}
	}
}

func TestFurnitureColumnsRejectOverflowAndUnknownFields(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{Columns: []theme.LineColumn{
		{Width: columnsTestLength(t, "100mm"), Lines: []theme.Line{{Text: "{{ recipient.nmae }}"}}},
		{Width: columnsTestLength(t, "90mm"), Lines: []theme.Line{{Text: "Role"}}},
	}}}
	err := Validate(testSchema(), th)
	if err == nil || !strings.Contains(err.Error(), "wider than the available section text width") || !strings.Contains(err.Error(), "recipient.nmae") {
		t.Errorf("want both the invalid geometry and field name diagnosed, got %v", err)
	}
}
