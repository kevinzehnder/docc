package emit

import (
	"errors"
	"fmt"

	"github.com/kevinzehnder/docc/internal/docx"
	"github.com/kevinzehnder/docc/internal/theme"
)

// Columns are ordinary furniture paragraphs arranged in one fixed, borderless
// row. They follow the text flow; unlike tabs, each cell has its own wrap edge.
func (e *emitter) furnitureColumns(columns []theme.LineColumn, out *[]docx.Block) error {
	table := docx.Table{}
	row := docx.TableRow{CantSplit: true}
	anyContent := false
	for _, column := range columns {
		table.Widths = append(table.Widths, column.Width.Twips(0))
		cell := docx.TableCell{Margins: &docx.CellMargins{Left: column.PaddingLeft.Twips(0)}}
		for _, line := range column.Lines {
			if line.IfNonempty != "" && !metaNonempty(e.meta, line.IfNonempty) {
				continue
			}
			if err := e.furnitureLine(line, e.meta, 0, &cell.Blocks); err != nil {
				return err
			}
		}
		anyContent = anyContent || len(cell.Blocks) != 0
		row.Cells = append(row.Cells, cell)
	}
	if anyContent {
		table.Rows = []docx.TableRow{row}
		*out = append(*out, table)
	}
	return nil
}

func validateFurnitureColumns(th *theme.Theme) error {
	cover := th.Page
	cover.ContinuationMargins = nil
	width := cover.TextWidth() - cover.Margins.DocxMargins().Gutter
	continuationMargins := th.Page.Margins
	if th.Page.ContinuationMargins != nil {
		continuationMargins = th.Page.ContinuationMargins.Merge(continuationMargins)
	}
	continuedWidth := th.Page.TextWidth() - continuationMargins.DocxMargins().Gutter

	var errs []error
	check := func(region string, lines []theme.Line, allowed bool) {
		for i, line := range lines {
			where := fmt.Sprintf("theme %q: %s line %d", th.Name, region, i+1)
			if line.Columns != nil {
				if !allowed {
					errs = append(errs, fmt.Errorf("%s: columns are only allowed in prologue or epilogue", where))
				} else if err := validateFurnitureRow(th, line, width); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", where, err))
				}
			}
			if allowed && line.SectionBreak {
				// A conditional break can leave either section active.
				if line.IfNonempty != "" || line.Omit() {
					width = min(width, continuedWidth)
				} else {
					width = continuedWidth
				}
			}
		}
	}
	check("prologue", th.Prologue, true)
	check("epilogue", th.Epilogue, true)
	for _, k := range sortedKeys(th.Header) {
		check("header:"+k, th.Header[k], false)
	}
	for _, k := range sortedKeys(th.Footer) {
		check("footer:"+k, th.Footer[k], false)
	}
	return errors.Join(errs...)
}

func validateFurnitureRow(th *theme.Theme, line theme.Line, available docx.Twips) error {
	if len(line.Columns) < 2 {
		return fmt.Errorf("columns require at least two cells")
	}
	if line.Style != "" || line.Text != "" || len(line.Runs) != 0 || line.Frame != nil || line.Image != nil ||
		line.Repeat != "" || line.Numbering != "" || line.OmitIfEmpty != nil || line.PageBreak || line.SectionBreak || len(line.Tabs) != 0 {
		return fmt.Errorf("only if_nonempty can accompany columns; put paragraph settings in column lines")
	}
	var total int64
	for i, column := range line.Columns {
		width, padding := column.Width.Twips(0), column.PaddingLeft.Twips(0)
		if width <= 0 || padding < 0 || padding >= width || len(column.Lines) == 0 {
			return fmt.Errorf("column %d needs a positive width, smaller nonnegative padding_left, and at least one line", i+1)
		}
		total += int64(width)
		for j, l := range column.Lines {
			where := fmt.Sprintf("column %d line %d", i+1, j+1)
			if l.Columns != nil || l.Repeat != "" || l.Numbering != "" || l.SectionBreak || l.PageBreak || l.Frame != nil || l.Image != nil || len(l.Tabs) != 0 {
				return fmt.Errorf("%s: only text or runs, styles, and empty-field conditions are supported in a cell", where)
			}
			if l.Style != "" {
				st, ok := th.Styles[l.Style]
				if !ok || st.Type == "character" || st.Frame != nil || st.BlankLinesBefore > 0 {
					return fmt.Errorf("%s: style %q must name an ordinary paragraph style", where, l.Style)
				}
			}
			for _, r := range l.Runs {
				if r.Style != "" && th.Styles[r.Style].Type != "character" {
					return fmt.Errorf("%s: run style %q must name a character style", where, r.Style)
				}
			}
		}
	}
	// Allow the rounding of the independently converted column widths.
	if total > int64(available)+int64(len(line.Columns)-1) {
		return fmt.Errorf("columns are wider than the available section text width")
	}
	return nil
}
