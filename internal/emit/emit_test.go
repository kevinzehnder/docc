package emit

import (
	"strings"
	"testing"

	"github.com/kevinzehnder/docc/internal/docx"
	"github.com/kevinzehnder/docc/internal/ir"
	"github.com/kevinzehnder/docc/internal/parse"
	"github.com/kevinzehnder/docc/internal/schema"
	"github.com/kevinzehnder/docc/internal/theme"
)

func testTheme() *theme.Theme {
	return &theme.Theme{
		Name: "test",
		Styles: map[string]theme.Style{
			"Standard":      {Name: "Standard", Default: true},
			"Ueberschrift1": {Name: "heading 1", BasedOn: "Standard", Bold: ptrTo(true)},
			"Listenabsatz":  {Name: "List Paragraph", BasedOn: "Standard"},
			"Evidence":      {Name: "Evidence", BasedOn: "Standard", Italic: ptrTo(true)},
			"EvidenceLabel": {Name: "Evidence Label", Type: "character"},
			"Formularzeile": {Name: "Formularzeile", BasedOn: "Standard"},
			"Feldname":      {Name: "Feldname", Type: "character"},
			"Firma":         {Name: "Firma", Type: "character", Bold: ptrTo(true)},
		},
		Numbering: map[string]theme.NumFormat{
			"Nummerierung": {Format: "decimal", Text: "%1.", Style: "Listenabsatz"},
		},
	}
}

func testSchema() *schema.Schema {
	return &schema.Schema{
		Type: "test",
		Styles: map[string]string{
			"h1":                 "Ueberschrift1",
			"paragraph":          "Standard",
			"ordered_list":       "Nummerierung",
			"div.evidence":       "Evidence",
			"div.evidence.label": "EvidenceLabel",
			"div.feld":           "Formularzeile",
			"div.feld.field":     "Feldname",
			"span.firma":         "Firma",
		},
		Spans: map[string]schema.SpanSpec{"firma": {}},
		// The furniture tests below interpolate these. Validate rejects a theme
		// that names a field the schema does not declare, so the test schema has
		// to declare them for the same reason a real one does.
		Frontmatter: schema.Fields{
			"recipient":   {Type: "recipient"},
			"vertreter":   {Type: "string"},
			"attachments": {Type: "list<string>"},
		},
		Types: map[string]schema.Fields{
			"recipient": {
				"name":         {Type: "string"},
				"organization": {Type: "string"},
			},
		},
	}
}

func build(t *testing.T, source string) *docx.Document {
	t.Helper()
	f, ds := parse.Parse("t.md", []byte(source))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	doc := ir.Build(f, "test", map[string]any{})
	built, err := Build(doc, testSchema(), testTheme(), Options{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return built
}

func xml(t *testing.T, d *docx.Document) string {
	t.Helper()
	data, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return partOf(t, data, "word/document.xml")
}

// Validate is the check that removes a whole class of silent failure: Word
// renders a paragraph naming an unknown style as body text without complaint.
func TestValidateCatchesUnknownStyle(t *testing.T) {
	sc := testSchema()
	sc.Styles["h2"] = "Ueberschrift2" // not defined by the theme

	err := Validate(sc, testTheme())
	if err == nil {
		t.Fatal("expected an error for a style the theme does not define")
	}
	if !strings.Contains(err.Error(), "Ueberschrift2") {
		t.Errorf("error should name the missing style, got: %v", err)
	}
	// The message must also say what is available, or the author is left guessing.
	if !strings.Contains(err.Error(), "Ueberschrift1") {
		t.Errorf("error should list the defined styles, got: %v", err)
	}
}

// Two pattern keys on one block is a contradiction, not a combination: emit.div
// takes the first it finds and the other renders nothing. It validated, it
// rendered, and it did nothing — so the author blamed the theme.
func TestValidateRejectsTwoBlockPatterns(t *testing.T) {
	sc := testSchema()
	sc.Styles["div.evidence.field"] = "Feldname" // already selects .label

	err := Validate(sc, testTheme())
	if err == nil {
		t.Fatal("expected an error for a block selecting two rendering patterns")
	}
	for _, want := range []string{"div.evidence.label", "div.evidence.field"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should name %s, got: %v", want, err)
		}
	}
}

// One pattern key plus its dependent keys is the normal case and must stay
// valid: `.total` and `.words` decorate amount rendering, they do not select
// a second pattern.
func TestValidateAcceptsAmountBlockWithTotalAndWords(t *testing.T) {
	sc := testSchema()
	sc.Styles["div.betraege"] = "Standard"
	sc.Styles["div.betraege.amount"] = "Firma"
	sc.Styles["div.betraege.total"] = "Standard"
	sc.Styles["div.betraege.total.amount"] = "Firma"
	sc.Styles["div.betraege.words"] = "Standard"

	if err := Validate(sc, testTheme()); err != nil {
		t.Fatalf("an amount block with its total and words keys should be valid: %v", err)
	}
}

func TestValidateAcceptsMappingToListDefinition(t *testing.T) {
	if err := Validate(testSchema(), testTheme()); err != nil {
		t.Fatalf("ordered_list -> Nummerierung should be valid: %v", err)
	}
}

// A placeholder naming a field the schema does not declare expands to nothing,
// and a furniture line whose fields are all empty is dropped — so a typo in an
// address block silently posts a letter with no city on it. This is the check
// that turns that into a build failure.
func TestValidateCatchesUnknownField(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{
		{Style: "Standard", Text: "{{ recipient.name }}"},
		{Style: "Standard", Text: "{{ recipent.city }}"}, // typo
	}

	err := Validate(testSchema(), th)
	if err == nil {
		t.Fatal("expected an error for a field the schema does not declare")
	}
	if !strings.Contains(err.Error(), "recipent.city") {
		t.Errorf("error should name the bad path, got: %v", err)
	}
	if strings.Contains(err.Error(), "{{ recipient.name }}") {
		t.Errorf("the correct path should not be reported, got: %v", err)
	}
}

// A path may only descend into a field whose type is a declared object. Walking
// into a string is a theme bug, not an empty value.
func TestValidateCatchesDescentIntoScalar(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{Style: "Standard", Text: "{{ vertreter.name }}"}}

	err := Validate(testSchema(), th)
	if err == nil {
		t.Fatal("expected an error for a member of a scalar field")
	}
	if !strings.Contains(err.Error(), `field "vertreter" is a string`) {
		t.Errorf("error should say why the descent failed, got: %v", err)
	}
}

// The name a repeat binds exists only for one iteration and has no declaration;
// what must be declared is the list the repeat names.
func TestValidateChecksRepeatFieldNotItem(t *testing.T) {
	th := testTheme()
	th.Epilogue = []theme.Line{{Style: "Standard", Text: "– {{ item }}", Repeat: "attachments"}}
	if err := Validate(testSchema(), th); err != nil {
		t.Fatalf("`item` inside a repeat should not need declaring: %v", err)
	}

	th.Epilogue = []theme.Line{{Style: "Standard", Text: "– {{ item }}", Repeat: "enclosures"}}
	err := Validate(testSchema(), th)
	if err == nil {
		t.Fatal("expected an error for a repeat over an undeclared list")
	}
	if !strings.Contains(err.Error(), "enclosures") {
		t.Errorf("error should name the repeated field, got: %v", err)
	}
}

// A `date` field arrives from YAML as a string, so without the schema-driven
// conversion a theme's `formats.date` is dead configuration and the letterhead
// prints an ISO date under a theme that asked for a written-out one.
func TestDateFieldsRenderThroughThemeFormat(t *testing.T) {
	sc := testSchema()
	sc.Frontmatter["sent"] = schema.Field{Type: "date"}
	sc.Frontmatter["deadlines"] = schema.Field{Type: "list<date>"}
	sc.Types["recipient"]["founded"] = schema.Field{Type: "date"}

	th := testTheme()
	th.Formats = theme.Formats{Date: "2 January 2006", ListSeparator: "; "}
	th.Prologue = []theme.Line{
		{Style: "Standard", Text: "{{ sent }}"},
		{Style: "Standard", Text: "{{ recipient.founded }}"},
		{Style: "Standard", Text: "{{ deadlines }}"},
	}

	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{
		"sent":      "2026-08-04",
		"recipient": map[string]any{"founded": "1998-03-11"},
		"deadlines": []any{"2026-09-01", "2026-10-15"},
	})

	built, err := Build(doc, sc, th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := xml(t, built)

	for _, want := range []string{
		"4 August 2026",                     // top level
		"11 March 1998",                     // inside a declared object type
		"1 September 2026; 15 October 2026", // inside a list<date>
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "2026-08-04") {
		t.Error("the raw ISO string reached the document")
	}
}

// A date that does not parse is left as written: sema has already reported it,
// and --force still has to produce a file.
func TestUnparsableDatePassesThrough(t *testing.T) {
	sc := testSchema()
	sc.Frontmatter["sent"] = schema.Field{Type: "date"}

	th := testTheme()
	th.Formats = theme.Formats{Date: "2 January 2006"}
	th.Prologue = []theme.Line{{Style: "Standard", Text: "{{ sent }}"}}

	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{"sent": "04.08.2026"})

	built, err := Build(doc, sc, th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out := xml(t, built); !strings.Contains(out, "04.08.2026") {
		t.Errorf("a malformed date should survive verbatim:\n%s", out)
	}
}

// Runs carry their own placeholders and Text is ignored when they are present,
// so a validator that only reads Text misses every party line in a brief.
func TestValidateReadsRunPlaceholders(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{
		Style: "Standard",
		Runs: []theme.LineRun{
			{Text: "vertreten durch "},
			{Text: "{{ vertretr }}"}, // typo
		},
	}}

	err := Validate(testSchema(), th)
	if err == nil {
		t.Fatal("expected an error for a bad path inside a run")
	}
	if !strings.Contains(err.Error(), "vertretr") {
		t.Errorf("error should name the bad path, got: %v", err)
	}
}

// numberedParagraphs pairs each paragraph's numbering reference with its text,
// in document order, so a test can assert on what carries which instance.
func numberedParagraphs(t *testing.T, d *docx.Document) []struct {
	NumID, Level int
	Text         string
} {
	t.Helper()
	var out []struct {
		NumID, Level int
		Text         string
	}
	for _, blk := range d.Body {
		p, isPara := blk.(docx.Paragraph)
		if !isPara {
			continue
		}
		var text strings.Builder
		for _, r := range p.Runs {
			for _, item := range r.Items {
				if s, isText := item.(docx.Text); isText {
					text.WriteString(string(s))
				}
			}
		}
		entry := struct {
			NumID, Level int
			Text         string
		}{Text: text.String()}
		if n := effectiveNumbering(d, p); n != nil {
			entry.NumID = n.ID
			entry.Level = n.Level
		}
		out = append(out, entry)
	}
	return out
}

// effectiveNumbering is the number a paragraph shows, resolved as Word does:
// its own numPr (numId 0 switches numbering off), else the nearest one up its
// style's basedOn chain.
func effectiveNumbering(d *docx.Document, p docx.Paragraph) *docx.NumRef {
	if p.Props.Numbering != nil {
		return p.Props.Numbering
	}
	byID := map[string]docx.Style{}
	for _, st := range d.Styles {
		byID[st.ID] = st
	}
	for id, hops := p.Props.Style, 0; id != "" && hops <= len(byID); hops++ {
		st, ok := byID[id]
		if !ok {
			return nil
		}
		if st.Para.Numbering != nil {
			return st.Para.Numbering
		}
		id = st.BasedOn
	}
	return nil
}

// renderSchema is testSchema with an outline over the headings and a marginal
// number on prose, both starting at a marker heading.
func renderSchema() *schema.Schema {
	sc := testSchema()
	sc.Styles["h2"] = "Ueberschrift2"
	sc.Styles["h3"] = "Ueberschrift3"
	sc.Render = schema.Render{
		HeadingNumbering: &schema.NumberingRule{
			Definition: "Outline", StartAtHeading: "START",
		},
		ParagraphNumbering: &schema.NumberingRule{
			Definition: "Margin", StartAfterHeading: "START",
		},
	}
	return sc
}

func renderTheme() *theme.Theme {
	th := testTheme()
	th.Styles["Ueberschrift2"] = theme.Style{Name: "heading 2", BasedOn: "Standard"}
	th.Styles["Ueberschrift3"] = theme.Style{Name: "heading 3", BasedOn: "Standard"}
	th.Numbering["Outline"] = theme.NumFormat{
		Format: "upperRoman", Text: "%1.", Style: "Ueberschrift1",
		Levels: []theme.NumFormat{
			{Format: "upperLetter", Text: "%2.", Style: "Ueberschrift2"},
			{Format: "decimal", Text: "%3.", Style: "Ueberschrift3"},
		},
	}
	th.Numbering["Margin"] = theme.NumFormat{Format: "decimal", Text: "%1.", Style: "Standard"}
	return th
}

func buildRendered(t *testing.T, source string) *docx.Document {
	t.Helper()
	f, ds := parse.Parse("t.md", []byte(source))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	built, err := Build(ir.Build(f, "test", map[string]any{}), renderSchema(), renderTheme(), Options{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return built
}

// Every heading in the outline shares one numbering instance and takes its
// level from the markdown depth. A fresh instance per heading would restart the
// count, so every top-level section would be I.
func TestHeadingNumberingSharesOneInstance(t *testing.T) {
	got := numberedParagraphs(t, buildRendered(t,
		"---\nx: 1\n---\n\n# START\n\n# Second\n\n## Sub\n\n### Deep\n\n# Third\n"))

	var numID int
	for _, p := range got {
		if p.NumID == 0 {
			t.Fatalf("heading %q got no numbering", p.Text)
		}
		if numID == 0 {
			numID = p.NumID
		}
		if p.NumID != numID {
			t.Errorf("heading %q uses numId %d, want the shared %d", p.Text, p.NumID, numID)
		}
	}
	wantLevels := map[string]int{"START": 0, "Second": 0, "Sub": 1, "Deep": 2, "Third": 0}
	for _, p := range got {
		if want, known := wantLevels[p.Text]; known && p.Level != want {
			t.Errorf("heading %q at level %d, want %d", p.Text, p.Level, want)
		}
	}
}

// The marker bounds the outline. `start_at_heading` numbers the marker itself;
// anything above it is introductory content that must stay unnumbered.
func TestHeadingNumberingStartsAtMarker(t *testing.T) {
	got := numberedParagraphs(t, buildRendered(t,
		"---\nx: 1\n---\n\n# Vorbemerkung\n\n# START\n\n# After\n"))

	byText := map[string]int{}
	for _, p := range got {
		byText[p.Text] = p.NumID
	}
	if byText["Vorbemerkung"] != 0 {
		t.Errorf("a heading before the marker was numbered (numId %d)", byText["Vorbemerkung"])
	}
	if byText["START"] == 0 {
		t.Error("start_at_heading must number the marker heading itself")
	}
	if byText["After"] != byText["START"] {
		t.Error("headings after the marker must share the marker's instance")
	}
}

// `start_after_heading` is the other half: the marker heading is not itself
// numbered, and the count begins with the prose below it.
// An annex may retain a heading style after a deed outline ends, but it must
// not become the next Roman-numbered section.
func TestHeadingNumberingEndsBeforeMarker(t *testing.T) {
	sc := renderSchema()
	sc.Render.HeadingNumbering.EndBeforeHeading = "Anmeldung"
	f, ds := parse.Parse("t.md", []byte("---\nx: 1\n---\n\n# START\n\n# Before annex\n\n# Anmeldung\n\n# Annex tail\n"))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	built, err := Build(ir.Build(f, "test", map[string]any{}), sc, renderTheme(), Options{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	byText := map[string]int{}
	for _, p := range numberedParagraphs(t, built) {
		byText[p.Text] = p.NumID
	}
	if byText["START"] == 0 || byText["Before annex"] == 0 {
		t.Fatal("headings before the end marker must be numbered")
	}
	if byText["Anmeldung"] != 0 || byText["Annex tail"] != 0 {
		t.Errorf("headings after end_before_heading were numbered: %#v", byText)
	}
}

func TestParagraphNumberingStartsAfterMarker(t *testing.T) {
	got := numberedParagraphs(t, buildRendered(t,
		"---\nx: 1\n---\n\nBefore the marker.\n\n# START\n\nFirst.\n\n# Section\n\nSecond.\n"))

	byText := map[string]struct{ id, lvl int }{}
	for _, p := range got {
		byText[p.Text] = struct{ id, lvl int }{p.NumID, p.Level}
	}
	if byText["Before the marker."].id != 0 {
		t.Error("prose before the marker was numbered")
	}
	first, second := byText["First."], byText["Second."]
	if first.id == 0 || second.id == 0 {
		t.Fatalf("prose after the marker was not numbered: %+v", byText)
	}
	// One instance, so the count continues across the heading between them.
	if first.id != second.id {
		t.Errorf("prose paragraphs got instances %d and %d; the count would restart", first.id, second.id)
	}
	if first.lvl != 0 || second.lvl != 0 {
		t.Error("marginal numbers are a single level")
	}
	// The heading has its own instance, which must not be the prose one.
	if byText["Section"].id == first.id {
		t.Error("headings and prose share an instance; each would advance the other")
	}
}

// Structures that already carry their own labels must not acquire a second one.
// A Rechtsbegehren item and a Beweismittel entry are both paragraphs the
// emitter reaches, and neither is body prose.
func TestParagraphNumberingSkipsNestedContent(t *testing.T) {
	got := numberedParagraphs(t, buildRendered(t, "---\nx: 1\n---\n"+`
# START

Prose.

1. list item
2. another item

::: evidence
- evidence entry
:::

> quoted prose

`+"```\ncode line\n```\n"))

	var proseID int
	for _, p := range got {
		if p.Text == "Prose." {
			proseID = p.NumID
		}
	}
	if proseID == 0 {
		t.Fatal("body prose was not numbered")
	}
	for _, p := range got {
		if p.Text == "Prose." {
			continue
		}
		if p.NumID == proseID {
			t.Errorf("%q acquired a marginal number", p.Text)
		}
	}
}

// A schema that configures no render numbering must produce exactly what it did
// before the feature existed.
func TestNoRenderNumberingLeavesDocumentAlone(t *testing.T) {
	d := build(t, "---\nx: 1\n---\n\n# Heading\n\nProse.\n")
	for _, p := range numberedParagraphs(t, d) {
		if p.NumID != 0 {
			t.Errorf("%q was numbered without a render rule", p.Text)
		}
	}
}

func TestValidateCatchesUnknownRenderDefinition(t *testing.T) {
	sc := renderSchema()
	sc.Render.HeadingNumbering.Definition = "Nonexistent"

	err := Validate(sc, renderTheme())
	if err == nil {
		t.Fatal("expected an error for a definition the theme does not define")
	}
	if !strings.Contains(err.Error(), "Nonexistent") {
		t.Errorf("error should name the definition, got: %v", err)
	}
}

// Setting both start keys has no obvious precedence, so it is rejected rather
// than resolved.
func TestValidateRejectsTwoStartMarkers(t *testing.T) {
	sc := renderSchema()
	sc.Render.ParagraphNumbering.StartAtHeading = "START"

	err := Validate(sc, renderTheme())
	if err == nil || !strings.Contains(err.Error(), "start_at_heading") {
		t.Fatalf("expected a both-markers error, got: %v", err)
	}
}

func TestValidateCatchesBadNumberingSuffix(t *testing.T) {
	th := renderTheme()
	def := th.Numbering["Margin"]
	def.Suffix = "comma"
	th.Numbering["Margin"] = def

	err := Validate(renderSchema(), th)
	if err == nil || !strings.Contains(err.Error(), `unknown suffix "comma"`) {
		t.Fatalf("expected a suffix error, got: %v", err)
	}
}

// A misspelt `restart:` would otherwise be a level that quietly keeps Word's
// default — the same silence the value exists to escape.
func TestValidateCatchesBadNumberingRestart(t *testing.T) {
	th := renderTheme()
	def := th.Numbering["Margin"]
	def.Restart = "sometimes"
	th.Numbering["Margin"] = def

	err := Validate(renderSchema(), th)
	if err == nil || !strings.Contains(err.Error(), `unknown restart "sometimes"`) {
		t.Fatalf("expected a restart error, got: %v", err)
	}
}

// A nested `levels:` is an author expecting a tree. Silently flattening it
// would renumber their outline; saying so costs one line to fix.
func TestValidateCatchesNestedLevels(t *testing.T) {
	th := renderTheme()
	def := th.Numbering["Outline"]
	def.Levels[0].Levels = []theme.NumFormat{{Format: "decimal"}}
	th.Numbering["Outline"] = def

	err := Validate(renderSchema(), th)
	if err == nil || !strings.Contains(err.Error(), "flat list") {
		t.Fatalf("expected a nested-levels error, got: %v", err)
	}
}

// Two consecutive lists must not share a numId, or the second continues the
// first's numbering: a Klageschrift's second Rechtsbegehren list would start
// at 3.
func TestConsecutiveListsRestart(t *testing.T) {
	d := build(t, "---\nx: 1\n---\n\n1. one\n2. two\n\nBetween.\n\n1. three\n4. four\n")

	if len(d.Numbering.Instances) < 2 {
		t.Fatalf("got %d numbering instances, want at least 2", len(d.Numbering.Instances))
	}
	seen := map[int]bool{}
	for _, inst := range d.Numbering.Instances {
		if seen[inst.ID] {
			t.Errorf("numId %d issued twice", inst.ID)
		}
		seen[inst.ID] = true
	}

	// Both lists should share one abstract definition; only the instance differs.
	if len(d.Numbering.Abstract) != 1 {
		t.Errorf("got %d abstract definitions, want 1 shared", len(d.Numbering.Abstract))
	}
}

// The theme key Ueberschrift1 is named "heading 1", so it is written under
// Word's ID Heading1; the default style Standard becomes Normal. References
// follow the rename, or Word falls back to a style that is not the theme's.
func TestHeadingUsesMappedStyle(t *testing.T) {
	d := build(t, "---\nx: 1\n---\n\n# Rechtsbegehren\n\n1. eins\n")
	doc := xml(t, d)
	if !strings.Contains(doc, `<w:pStyle w:val="Heading1"/>`) {
		t.Errorf("heading did not get the canonical style ID:\n%s", doc)
	}
	data, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	styles := partOf(t, data, "word/styles.xml")
	for _, want := range []string{
		`w:styleId="Normal" w:default="1"><w:name w:val="Normal"/>`,
		`w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/>`,
	} {
		if !strings.Contains(styles, want) {
			t.Errorf("styles.xml lacks %s", want)
		}
	}
	numbering := partOf(t, data, "word/numbering.xml")
	if !strings.Contains(numbering, `<w:pStyle w:val="ListParagraph"/>`) {
		t.Errorf("numbering level does not name ListParagraph:\n%s", numbering)
	}
	for _, stale := range []string{`"Ueberschrift1"`, `"Standard"`, `"Listenabsatz"`} {
		if strings.Contains(styles+doc+numbering, stale) {
			t.Errorf("theme key %s leaked into the output", stale)
		}
	}
}

func TestLabelledDivMovesEvidenceLabelToRightTab(t *testing.T) {
	doc := build(t, "---\nx: 1\n---\n\n::: evidence\n- [Exhibit 1] Contract\n:::\n")
	if len(doc.Body) != 1 {
		t.Fatalf("got %d body blocks, want 1", len(doc.Body))
	}
	p, ok := doc.Body[0].(docx.Paragraph)
	if !ok {
		t.Fatalf("body block is %T, want paragraph", doc.Body[0])
	}
	if p.Props.Style != "Evidence" {
		t.Errorf("paragraph style = %q, want Evidence", p.Props.Style)
	}
	if p.Props.Numbering == nil {
		t.Fatal("labelled evidence lost its bullet")
	}
	if got := runText(p.Runs[0]); got != "Contract" {
		t.Errorf("description = %q, want Contract", got)
	}
	if len(p.Runs) != 3 {
		t.Fatalf("got %d runs, want description + tab + label", len(p.Runs))
	}
	if _, ok := p.Runs[1].Items[0].(docx.Tab); !ok {
		t.Errorf("middle run = %T, want tab", p.Runs[1].Items[0])
	}
	if p.Runs[2].Props.Style != "EvidenceLabel" {
		t.Errorf("label style = %q, want EvidenceLabel", p.Runs[2].Props.Style)
	}
	if got := runText(p.Runs[2]); got != "Exhibit 1" {
		t.Errorf("label = %q, want Exhibit 1", got)
	}
}

func TestLabelledDivWrapsEvidenceInTwoColumns(t *testing.T) {
	const source = "---\nx: 1\n---\n\n::: evidence\n" +
		"- [Exhibit 1] **Contract** and the full record of its attachments\n" +
		"- [Long, free-form reference] Report\n:::\n"
	f, ds := parse.Parse("t.md", []byte(source))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	th := testTheme()
	st := th.Styles["Evidence"]
	left, err := theme.ParseLength("90mm")
	if err != nil {
		t.Fatal(err)
	}
	right, err := theme.ParseLength("141mm")
	if err != nil {
		t.Fatal(err)
	}
	st.Tabs = []theme.Tab{{Pos: left, Align: "left"}, {Pos: right, Align: "right"}}
	st.LabelledHeader = &theme.LabelledHeader{Text: "Evidence:", Style: "Standard"}
	th.Styles["Evidence"] = st
	doc, err := Build(ir.Build(f, "test", nil), testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Body) != 1 {
		t.Fatalf("got %d body blocks, want one evidence table", len(doc.Body))
	}
	table, ok := doc.Body[0].(docx.Table)
	if !ok {
		t.Fatalf("body block is %T, want table", doc.Body[0])
	}
	if len(table.Widths) != 2 || table.Widths[0] != docx.Mm(90) || table.Widths[0]+table.Widths[1] != docx.Mm(141) {
		t.Fatalf("column widths = %v", table.Widths)
	}
	if len(table.Rows) != 3 {
		t.Fatalf("got %d rows, want header and two items", len(table.Rows))
	}
	hdr := table.Rows[0]
	if len(hdr.Cells) != 1 || hdr.Cells[0].Span != 2 {
		t.Fatal("the heading must span both columns")
	}
	p := hdr.Cells[0].Blocks[0].(docx.Paragraph)
	if p.Props.Numbering != nil || p.Props.KeepNext != docx.ToggleOn || runText(p.Runs[0]) != "Evidence:" {
		t.Errorf("want an unnumbered title kept with the first row, got %+v", p)
	}
	for i, want := range []string{"Exhibit 1", "Long, free-form reference"} {
		row := table.Rows[i+1]
		if len(row.Cells) != 2 {
			t.Fatalf("row %d has %d cells, want two", i, len(row.Cells))
		}
		description := row.Cells[0].Blocks[0].(docx.Paragraph)
		label := row.Cells[1].Blocks[0].(docx.Paragraph)
		if description.Props.Numbering == nil || label.Props.Numbering != nil {
			t.Errorf("row %d: only the description should carry a bullet", i)
		}
		if label.Props.Align != docx.AlignRight || row.Cells[1].VAlign != docx.VAlignBottom ||
			runText(label.Runs[0]) != want || label.Runs[0].Props.Style != "EvidenceLabel" {
			t.Errorf("row %d: reference cell = %+v", i, row.Cells[1])
		}
	}
	bodyXML := xml(t, doc)
	if strings.Contains(bodyXML, "<w:tab/>") {
		t.Fatal("evidence columns must not rely on a tab run")
	}
	if !strings.Contains(bodyXML, "<w:b/>") {
		t.Error("formatted text in the description lost its emphasis")
	}
}

// The form pattern: label left, value right, and no list marker. It is the
// labelled pattern with the emission order reversed, which is what a registry
// form needs and what furniture could only fake.
func TestFieldDivPutsLabelBeforeValue(t *testing.T) {
	doc := build(t, "---\nx: 1\n---\n\n::: feld\n- [Firma:] [Fake AI]{.firma} GmbH\n:::\n")
	if len(doc.Body) != 1 {
		t.Fatalf("got %d body blocks, want 1", len(doc.Body))
	}
	p, ok := doc.Body[0].(docx.Paragraph)
	if !ok {
		t.Fatalf("body block is %T, want paragraph", doc.Body[0])
	}
	if p.Props.Style != "Formularzeile" {
		t.Errorf("paragraph style = %q, want Formularzeile", p.Props.Style)
	}
	// A form row is not a bulleted list; its columns are tab stops.
	if p.Props.Numbering != nil {
		t.Errorf("form row got list numbering: %+v", p.Props.Numbering)
	}
	if len(p.Runs) < 4 {
		t.Fatalf("got %d runs, want tab + label + tab + value", len(p.Runs))
	}
	if _, ok := p.Runs[0].Items[0].(docx.Tab); !ok {
		t.Errorf("first run = %T, want the tab into the label column", p.Runs[0].Items[0])
	}
	if p.Runs[1].Props.Style != "Feldname" {
		t.Errorf("label style = %q, want Feldname", p.Runs[1].Props.Style)
	}
	if got := runText(p.Runs[1]); got != "Firma:" {
		t.Errorf("label = %q, want Firma:", got)
	}
	if _, ok := p.Runs[2].Items[0].(docx.Tab); !ok {
		t.Errorf("third run = %T, want the tab into the value column", p.Runs[2].Items[0])
	}

	// The point of reaching this from the body rather than from furniture: the
	// spans the checks anchor on survive into the output.
	var value, styled string
	for _, r := range p.Runs[3:] {
		value += runText(r)
		if r.Props.Style == "Firma" {
			styled += runText(r)
		}
	}
	if strings.TrimSpace(value) != "Fake AI GmbH" {
		t.Errorf("value = %q, want Fake AI GmbH", value)
	}
	if styled != "Fake AI" {
		t.Errorf("span run = %q, want the .firma span styled as Firma", styled)
	}
}

func runText(r docx.Run) string {
	var out strings.Builder
	for _, item := range r.Items {
		if text, ok := item.(docx.Text); ok {
			out.WriteString(string(text))
		}
	}
	return out.String()
}

// Inline emphasis must survive as run properties rather than as literal
// asterisks.
func TestInlineEmphasisBecomesRunProps(t *testing.T) {
	doc := xml(t, build(t, "---\nx: 1\n---\n\nNormal **fett** und *kursiv*.\n"))
	if !strings.Contains(doc, "<w:b/>") {
		t.Error("bold text produced no w:b")
	}
	if !strings.Contains(doc, "<w:i/>") {
		t.Error("italic text produced no w:i")
	}
	if strings.Contains(doc, "**") {
		t.Error("markdown syntax leaked into the output")
	}
}

// Furniture interpolates metadata; a line whose fields are all empty is
// dropped rather than left blank.
func TestFurnitureDropsEmptyLines(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{
		{Style: "Standard", Text: "{{ recipient.name }}"},
		{Style: "Standard", Text: "{{ recipient.organization }}"},
	}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{
		"recipient": map[string]any{"name": "Hans Beispiel", "organization": ""},
	})

	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := xml(t, built)

	if !strings.Contains(out, "Hans Beispiel") {
		t.Error("a filled furniture line was dropped")
	}
	// Prologue plus one body paragraph: the empty organisation line is gone.
	if got := countParagraphs(out); got != 2 {
		t.Errorf("got %d paragraphs, want 2 (the empty line should be dropped)", got)
	}
}

// A run-based line loses the whole paragraph when its only field is empty: a
// dangling "vertreten durch" with no name is worse than nothing.
func TestRunLineDropsWhenOnlyLiteralsRemain(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{
		Style: "Standard",
		Runs: []theme.LineRun{
			{Text: "vertreten durch "},
			{Text: "{{ vertreter }}"},
		},
	}}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{"vertreter": ""})

	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out := xml(t, built); strings.Contains(out, "vertreten durch") {
		t.Errorf("a label survived without the value it introduces:\n%s", out)
	}
}

func TestRepeatEmitsOnePerItem(t *testing.T) {
	th := testTheme()
	th.Epilogue = []theme.Line{{Style: "Standard", Text: "– {{ item }}", Repeat: "attachments"}}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{
		"attachments": []any{"Vertrag", "Protokoll", "Rechnung"},
	})

	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := xml(t, built)
	for _, want := range []string{"Vertrag", "Protokoll", "Rechnung"} {
		if !strings.Contains(out, want) {
			t.Errorf("repeat dropped %q", want)
		}
	}
}

func TestFurnitureIfNonemptySkipsEmptyEnclosureSection(t *testing.T) {
	th := testTheme()
	th.Epilogue = []theme.Line{
		{Style: "Standard", Text: "Beilagen", IfNonempty: "attachments", PageBreak: true},
		{Style: "Standard", Text: "{{ item }}", Repeat: "attachments"},
	}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))

	empty := ir.Build(f, "test", map[string]any{"attachments": []any{}})
	built, err := Build(empty, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out := xml(t, built); strings.Contains(out, "Beilagen") {
		t.Errorf("empty enclosure list emitted its heading:\n%s", out)
	}

	filled := ir.Build(f, "test", map[string]any{"attachments": []any{"Vertrag"}})
	built, err = Build(filled, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := xml(t, built)
	for _, want := range []string{"Beilagen", "Vertrag"} {
		if !strings.Contains(out, want) {
			t.Errorf("populated enclosure list omitted %q:\n%s", want, out)
		}
	}
}

// An enclosures index is a repeat that has to come out numbered 1., 2., 3. —
// one shared instance across the repeated lines, so adding an entry renumbers
// the rest instead of restarting at 1.
func TestFurnitureNumberingSharesOneInstance(t *testing.T) {
	th := testTheme()
	th.Numbering["Index"] = theme.NumFormat{Format: "decimal", Text: "%1.", Style: "Standard"}
	th.Epilogue = []theme.Line{
		{Style: "Standard", Text: "{{ item }}", Repeat: "attachments", Numbering: "Index"},
	}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{
		"attachments": []any{"Vertrag", "Protokoll", "Rechnung"},
	})

	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}

	var ids []int
	for _, p := range numberedParagraphs(t, built) {
		if p.NumID != 0 {
			ids = append(ids, p.NumID)
		}
	}
	if len(ids) != 3 {
		t.Fatalf("got %d numbered entries, want 3", len(ids))
	}
	for _, id := range ids[1:] {
		if id != ids[0] {
			t.Errorf("index entries got instances %v; the count would restart", ids)
		}
	}
}

// A furniture line naming a definition the theme does not have would render
// without its number and say nothing about it.
func TestValidateCatchesUnknownFurnitureNumbering(t *testing.T) {
	th := testTheme()
	th.Epilogue = []theme.Line{
		{Style: "Standard", Text: "{{ item }}", Repeat: "attachments", Numbering: "Nonexistent"},
	}
	err := Validate(testSchema(), th)
	if err == nil || !strings.Contains(err.Error(), "Nonexistent") {
		t.Fatalf("expected an unknown-numbering error, got: %v", err)
	}
}

func TestRepeatOverMissingListEmitsNothing(t *testing.T) {
	th := testTheme()
	th.Epilogue = []theme.Line{{Style: "Standard", Text: "– {{ item }}", Repeat: "attachments"}}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{})

	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := countParagraphs(xml(t, built)); got != 1 {
		t.Errorf("got %d paragraphs, want 1 (the body only)", got)
	}
}

func countParagraphs(doc string) int {
	return strings.Count(doc, "<w:p>") + strings.Count(doc, "<w:p/>")
}

// A block's style reaches every paragraph inside it, including a heading. That
// is the documented behaviour of the plain rendering pattern, and it has a
// consequence worth pinning: a heading written inside a block stops being a
// heading. It loses its heading style, and the render pass that numbers headings
// does not see it.
//
// Neither is an error, and nothing in the source looks wrong, so the reference
// documentation tells authors to keep headings between blocks rather than in
// them. This test is what keeps that advice true.
func TestHeadingInsideDivIsNotAHeading(t *testing.T) {
	sc := testSchema()
	sc.Render.HeadingNumbering = &schema.NumberingRule{Definition: "Nummerierung"}

	f, ds := parse.Parse("t.md", []byte("---\nx: 1\n---\n\n# Outside\n\n::: evidence\n## Inside\n:::\n\n# After\n"))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	built, err := Build(ir.Build(f, "test", map[string]any{}), sc, testTheme(), Options{})
	if err != nil {
		t.Fatal(err)
	}

	var inside docx.Paragraph
	var found bool
	for _, blk := range built.Body {
		p, isPara := blk.(docx.Paragraph)
		if !isPara {
			continue
		}
		if text(p) == "Inside" {
			inside, found = p, true
		}
	}
	if !found {
		t.Fatal("the heading inside the block produced no paragraph")
	}
	if inside.Props.Style != "Evidence" {
		t.Errorf("style = %q, want Evidence — the block styles every paragraph in it", inside.Props.Style)
	}
	if inside.Props.Numbering != nil {
		t.Error("a heading inside a block should not pick up heading numbering")
	}
}

// text joins a paragraph's runs, for assertions.
func text(p docx.Paragraph) string {
	var b strings.Builder
	for _, r := range p.Runs {
		for _, item := range r.Items {
			if t, ok := item.(docx.Text); ok {
				b.WriteString(string(t))
			}
		}
	}
	return b.String()
}

// ptrTo is for the theme's tri-state toggles, where absent, on and explicitly
// off are three different things.
func ptrTo[T any](v T) *T { return &v }

// Prose under an amount takes `div.<name>.text` when the schema maps it, so a
// theme can keep it out of the amount columns; unmapped, it keeps the block's
// style, as before.
func TestAmountBlockProseStyle(t *testing.T) {
	source := "---\nx: 1\n---\n\n::: betraege\n- [Fr. 800'000.00] zahlbar Valuta 1. Januar 2027\n\n  Konto IBAN CH00, lautend auf die Verkäuferschaft.\n:::\n"
	for _, tc := range []struct {
		textStyle, want string
	}{{"Listenabsatz", "Listenabsatz"}, {"", "Formularzeile"}} {
		sc := testSchema()
		sc.Styles["div.betraege"] = "Formularzeile"
		sc.Styles["div.betraege.amount"] = "Firma"
		if tc.textStyle != "" {
			sc.Styles["div.betraege.text"] = tc.textStyle
		}
		f, ds := parse.Parse("t.md", []byte(source))
		if ds.HasErrors() {
			t.Fatalf("parse: %+v", ds)
		}
		built, err := Build(ir.Build(f, "test", map[string]any{}), sc, testTheme(), Options{})
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		if len(built.Body) != 2 {
			t.Fatalf("got %d body blocks, want amount line + prose", len(built.Body))
		}
		if got := built.Body[0].(docx.Paragraph).Props.Style; got != "Formularzeile" {
			t.Errorf("amount line style = %q, want Formularzeile", got)
		}
		if got := built.Body[1].(docx.Paragraph).Props.Style; got != tc.want {
			t.Errorf("text style %q: prose style = %q, want %q", tc.textStyle, got, tc.want)
		}
	}
}

// In a sum only the total is spelled out; a block without a total spells out
// its amount.
func TestAmountWordsOnlyForTheTotal(t *testing.T) {
	source := "---\nx: 1\n---\n\n::: betraege\n- [Fr. 800'000.00] Wohnung\n- [Fr. 50'000.00] Parkplatz\n- [= Fr. 850'000.00] total\n:::\n\n::: betraege\n- [Fr. 100'000.00] Der Betrag von\n:::\n"
	sc := testSchema()
	sc.Styles["div.betraege"] = "Formularzeile"
	sc.Styles["div.betraege.amount"] = "Firma"
	sc.Styles["div.betraege.words"] = "Listenabsatz"
	th := testTheme()
	th.Formats.AmountWords = "(Franken %s)"
	f, ds := parse.Parse("t.md", []byte(source))
	if ds.HasErrors() {
		t.Fatalf("parse: %+v", ds)
	}
	built, err := Build(ir.Build(f, "test", map[string]any{}), sc, th, Options{})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var words []string
	for _, blk := range built.Body {
		if p, ok := blk.(docx.Paragraph); ok && p.Props.Style == "Listenabsatz" {
			words = append(words, text(p))
		}
	}
	want := []string{"(Franken achthundertfünfzigtausend)", "(Franken einhunderttausend)"}
	if strings.Join(words, "|") != strings.Join(want, "|") {
		t.Errorf("words = %q, want %q", words, want)
	}
}

// Render numbering lives in the styles its definition names, so a heading or
// a Randziffer paragraph added later in Word or WordCraft is numbered by
// applying the style. Before this, every number was written onto its
// paragraph: a "heading 1" added by hand had no I., and one typed after a
// numbered paragraph kept that paragraph's Randziffer.
func TestRenderNumberingLivesInStyles(t *testing.T) {
	build := func(th *theme.Theme) *docx.Document {
		t.Helper()
		f, ds := parse.Parse("t.md", []byte("---\nx: 1\n---\n\n# Intro\n\n# START\n\nFirst.\n\n## Sub\n\nSecond.\n"))
		if ds.HasErrors() {
			t.Fatalf("parse: %+v", ds)
		}
		built, err := Build(ir.Build(f, "test", map[string]any{}), renderSchema(), th, Options{})
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		return built
	}
	paras := func(d *docx.Document) map[string]docx.Paragraph {
		out := map[string]docx.Paragraph{}
		for _, blk := range d.Body {
			if p, ok := blk.(docx.Paragraph); ok {
				var text strings.Builder
				for _, r := range p.Runs {
					for _, item := range r.Items {
						if s, ok := item.(docx.Text); ok {
							text.WriteString(string(s))
						}
					}
				}
				out[text.String()] = p
			}
		}
		return out
	}
	styleNum := func(d *docx.Document, id string) *docx.NumRef {
		for _, st := range d.Styles {
			if st.ID == id {
				return st.Para.Numbering
			}
		}
		t.Fatalf("no style %q", id)
		return nil
	}

	th := renderTheme()
	th.Styles["Randziffertext"] = theme.Style{Name: "Randziffertext", BasedOn: "Standard"}
	th.Styles["Eingerueckt"] = theme.Style{Name: "Eingerueckt", BasedOn: "Randziffertext"}
	th.Numbering["Margin"] = theme.NumFormat{Format: "decimal", Text: "%1", Style: "Randziffertext"}
	d := build(th)
	ps := paras(d)

	h1, h2 := styleNum(d, "Ueberschrift1"), styleNum(d, "Ueberschrift2")
	if h1 == nil || h1.ID == 0 || h1.Level != 0 || h2 == nil || h2.ID != h1.ID || h2.Level != 1 {
		t.Fatalf("heading styles carry %+v / %+v, want one outline instance at levels 0 and 1", h1, h2)
	}
	if n := ps["START"].Props.Numbering; n != nil {
		t.Errorf("a numbered heading repeats its style's numbering on the paragraph: %+v", n)
	}
	if n := ps["Intro"].Props.Numbering; n == nil || n.ID != 0 {
		t.Errorf("a heading before the marker must switch its style's numbering off, got %+v", n)
	}

	rz := styleNum(d, "Randziffertext")
	if rz == nil || rz.ID == 0 || rz.ID == h1.ID {
		t.Fatalf("Randziffertext carries %+v, want its own instance", rz)
	}
	for _, text := range []string{"First.", "Second."} {
		if p := ps[text]; p.Props.Style != "Randziffertext" || p.Props.Numbering != nil {
			t.Errorf("%q: style %q, direct numbering %+v; want Randziffertext and none", text, p.Props.Style, p.Props.Numbering)
		}
	}
	if n := styleNum(d, "Eingerueckt"); n == nil || n.ID != 0 {
		t.Errorf("a style based on a numbered one must switch numbering off, got %+v", n)
	}

	// The default style is never numbered: everything inherits from it.
	d = build(renderTheme())
	if n := styleNum(d, "Standard"); n != nil {
		t.Errorf("the default style was numbered: %+v", n)
	}
	if n := paras(d)["First."].Props.Numbering; n == nil || n.ID == 0 {
		t.Errorf("with the default style named, the Randziffer stays on the paragraph, got %+v", n)
	}
}

// A misspelt wrap or anchor would fall back to the writer's default and put
// the box somewhere nobody asked for.
func TestValidateCatchesBadFrame(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{Style: "Standard", Text: "x", Frame: &theme.Frame{Wrap: "behnd", VAnchor: "column"}}}
	err := Validate(testSchema(), th)
	if err == nil || !strings.Contains(err.Error(), `unknown wrap "behnd"`) || !strings.Contains(err.Error(), `unknown v_anchor "column"`) {
		t.Fatalf("expected wrap and anchor errors, got: %v", err)
	}
}

// A line built from runs is placed by its frame like any other; it used to
// lose the frame and land in the flow.
func TestRunLineKeepsFrame(t *testing.T) {
	th := testTheme()
	th.Prologue = []theme.Line{{
		Style: "Standard",
		Runs:  []theme.LineRun{{Text: "Kanzlei ", Bold: true}, {Text: "{{ vertreter }}"}},
		Frame: &theme.Frame{},
	}}
	f, _ := parse.Parse("t.md", []byte("---\nx: 1\n---\n\nBody.\n"))
	doc := ir.Build(f, "test", map[string]any{"vertreter": "Muster"})
	built, err := Build(doc, testSchema(), th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out := xml(t, built); !strings.Contains(out, "<wps:txbx>") {
		t.Errorf("the run line was not placed in a text box:\n%s", out)
	}
}

// `{.pair}` sets signatories two to a row — the rules, then the names beneath
// — and leaves an odd last one alone on the left; prose stays full width. The
// same block without the class keeps the one-per-line ruled rendering.
func TestPairedSignatureBlock(t *testing.T) {
	th := testTheme()
	th.Styles["Rolle"] = theme.Style{Name: "Rolle", BasedOn: "Standard"}
	th.Styles["Linie"] = theme.Style{Name: "Linie", BasedOn: "Standard", Tabs: []theme.Tab{{To: theme.TabEnd, Leader: "dot", Align: "right"}}}
	th.Styles["Linien"] = theme.Style{Name: "Linien", BasedOn: "Standard", Tabs: []theme.Tab{
		{To: theme.TabHalf, Leader: "underscore"}, {To: theme.TabHalf}, {To: theme.TabEnd, Align: "right", Leader: "underscore"},
	}}
	th.Styles["Namen"] = theme.Style{Name: "Namen", BasedOn: "Standard", Tabs: []theme.Tab{{To: theme.TabHalf}}}
	sc := testSchema()
	sc.Styles["div.sig"] = "Rolle"
	sc.Styles["div.sig.line"] = "Linie"
	sc.Styles["div.sig.pair"] = "Linien"
	sc.Styles["div.sig.pair.name"] = "Namen"

	render := func(src string) []docx.Paragraph {
		f, _ := parse.Parse("t.md", []byte(src))
		built, err := Build(ir.Build(f, "test", map[string]any{}), sc, th, Options{})
		if err != nil {
			t.Fatal(err)
		}
		var ps []docx.Paragraph
		for _, b := range built.Body {
			if p, ok := b.(docx.Paragraph); ok {
				ps = append(ps, p)
			}
		}
		return ps
	}
	tabs := func(p docx.Paragraph) int {
		n := 0
		for _, r := range p.Runs {
			for _, it := range r.Items {
				if _, ok := it.(docx.Tab); ok {
					n++
				}
			}
		}
		return n
	}

	got := render("::: sig {.pair}\nBaden, den\n\n- Anna\n- Beat\n- Clara\n:::\n")
	want := []struct {
		style string
		text  string
		tabs  int
	}{
		{"Rolle", "Baden, den", 0},
		{"Linien", "", 3},
		{"Namen", "AnnaBeat", 1},
		{"Linien", "", 1},
		{"Namen", "Clara", 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d paragraphs, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Props.Style != w.style || text(got[i]) != w.text || tabs(got[i]) != w.tabs {
			t.Errorf("paragraph %d = %s %q with %d tabs, want %s %q with %d", i,
				got[i].Props.Style, text(got[i]), tabs(got[i]), w.style, w.text, w.tabs)
		}
	}

	for _, p := range render("::: sig\n- Anna\n- Beat\n:::\n") {
		if p.Props.Style != "Linie" {
			t.Errorf("without {.pair} a name rendered as %s, want the ruled Linie", p.Props.Style)
		}
	}
	// The page may turn between two sides, and only there: the last line of
	// the sellers lets go, every other line keeps with the next.
	sides := render("::: sig\nVerkäufer:\n\n- Anna\n- Beat\n\nKäufer:\n\n- Clara\n:::\n")
	for i, p := range sides {
		released := p.Props.KeepNext == docx.ToggleOff
		if want := text(p) == "Beat"; released != want {
			t.Errorf("paragraph %d %q: page may turn after it = %v, want %v", i, text(p), released, want)
		}
	}
	// A block mapping only `.pair` has nothing else to be: paired without
	// the class.
	delete(sc.Styles, "div.sig.line")
	if got := render("::: sig\n- Baden, den\n- Die Urkundsperson\n:::\n"); len(got) != 2 || got[1].Props.Style != "Namen" {
		t.Errorf("a pair-only block did not render paired: %d paragraphs", len(got))
	}
}

// blank_lines_before writes real empty lines a user can delete or add to,
// kept with what follows; the page may still turn only between two sides.
func TestBlankLinesBefore(t *testing.T) {
	th := testTheme()
	th.Styles["Rolle"] = theme.Style{Name: "Rolle", BasedOn: "Standard", KeepNext: true, BlankLinesBefore: 2}
	th.Styles["Linie"] = theme.Style{
		Name: "Linie", BasedOn: "Standard", KeepNext: true, BlankLinesBefore: 3,
		Tabs: []theme.Tab{{To: theme.TabEnd, Leader: "dot", Align: "right"}},
	}
	sc := testSchema()
	sc.Styles["div.sig"] = "Rolle"
	sc.Styles["div.sig.line"] = "Linie"
	f, _ := parse.Parse("t.md", []byte("::: sig\nVerkäufer:\n\n- Anna\n\nKäufer:\n\n- Beat\n:::\n"))
	built, err := Build(ir.Build(f, "test", map[string]any{}), sc, th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range built.Body {
		p := b.(docx.Paragraph)
		s := p.Props.Style
		if s == "" {
			s = "_"
			if p.Props.KeepNext != docx.ToggleOn {
				t.Errorf("an empty line does not keep with what follows")
			}
		}
		if p.Props.KeepNext == docx.ToggleOff {
			s += "|"
		}
		got = append(got, s)
	}
	want := "_ _ Rolle _ _ _ Linie| _ _ Rolle _ _ _ Linie"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, " "), want)
	}
}

// A style with a frame places every body paragraph written in it.
func TestStyleFramePlacesItsParagraphs(t *testing.T) {
	th := testTheme()
	th.Styles["Hinweis"] = theme.Style{Name: "Hinweis", BasedOn: "Standard", Frame: &theme.Frame{VAnchor: "margin", VAlign: "bottom"}}
	sc := testSchema()
	sc.Styles["div.hinweis"] = "Hinweis"
	f, _ := parse.Parse("t.md", []byte("Text.\n\n::: hinweis\nEs folgt die Beurkundung.\n:::\n"))
	built, err := Build(ir.Build(f, "test", map[string]any{}), sc, th, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if out := xml(t, built); !strings.Contains(out, "<wp:align>bottom</wp:align>") {
		t.Errorf("the styled paragraph was not framed:\n%s", out)
	}
	th.Styles["Hinweis"] = theme.Style{Name: "Hinweis", Frame: &theme.Frame{VAlign: "unten"}}
	if err := Validate(sc, th); err == nil || !strings.Contains(err.Error(), `unknown v_align "unten"`) {
		t.Errorf("expected a v_align error, got %v", err)
	}
}

// With unnumbered_single_item_lists a numbered list of one item loses its
// "1."; two items keep their numbers.
func TestSingleItemListUnnumbered(t *testing.T) {
	sc := testSchema()
	sc.Render.UnnumberedSingleItemLists = true
	numbered := func(src string) int {
		f, _ := parse.Parse("t.md", []byte(src))
		built, err := Build(ir.Build(f, "test", map[string]any{}), sc, testTheme(), Options{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, b := range built.Body {
			if p, ok := b.(docx.Paragraph); ok && p.Props.Numbering != nil {
				n++
			}
		}
		return n
	}
	if n := numbered("1. Die Eigentumsübertragung.\n\n   Herr Beat Beispiel\n"); n != 0 {
		t.Errorf("a one-item list kept %d numbers", n)
	}
	if n := numbered("1. Die Eigentumsübertragung.\n2. Die Löschung.\n"); n != 2 {
		t.Errorf("a two-item list has %d numbers, want 2", n)
	}
}
