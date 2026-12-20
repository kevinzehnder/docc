# Theme reference

Every key a theme YAML file may set, what it accepts, and what happens when it
is absent. It opens with the narrative — how a theme works — and continues with
the exhaustive key list.

A theme is the visual definition a schema selects by name. It knows nothing about
document types: it defines named styles, list definitions, page geometry and the
fixed furniture around the body. The schema decides which style a markdown
construct wears — see the [style map](authoring.md#the-style-map).

The property vocabulary below is closed. There is no raw OOXML escape hatch, and
that is deliberate: a closed vocabulary is what lets `emit.Validate`, and so
`docc doctor`, check a profile before anything renders.

```bash
docc themes          # what this project defines
docc doctor          # whether each schema and its theme agree
```

## How a theme works

A theme is the visual side of a document type: page geometry, named styles, list
definitions, and the fixed furniture around the body. It also says how non-string
metadata is written out, because that is presentation and differs per document:

```yaml
formats:
  date: "2. January 2006"    # Go reference layout
  bool: ["ja", "nein"]       # [true, false]
  list_separator: ", "
  months: [Januar, Februar, März, April, Mai, Juni,
           Juli, August, September, Oktober, November, Dezember]
  weekdays: [Sonntag, Montag, Dienstag, Mittwoch, Donnerstag, Freitag, Samstag]
```

`months` and `weekdays` translate the names Go's `time` package emits; short
forms are the first three characters unless `months_short` / `weekdays_short`
say otherwise. The engine ships no locale database — a theme that needs one
writes six lines of YAML.

Omit `formats:` and dates render as ISO 8601 and booleans as `true`/`false`:
unambiguous, and in no particular language.

### Sharing a house style

A firm has one letterhead and one gallery across a dozen document types.
`extends:` lets each type declare only what makes it different:

```yaml
# themes/_house.yaml — a fragment, extended but never selected
name: _house
defaults: { font: Arial, size: "11pt" }
styles:
  body:  { size: "11pt" }
  titel: { size: "14pt", bold: true }
header:
  first:
    - { image: { path: logo.png, width: "45mm", height: "12mm" } }
```

```yaml
# themes/protokoll.yaml
extends: _house
styles:
  titel: { size: "16pt" }      # the only difference
```

A new address or a new logo is then one edit rather than a dozen. Mappings merge
key by key at every depth, so changing one style keeps the rest of the gallery;
ordered furniture is replaced wholesale when the child declares it. A theme whose
name begins with `_` is a fragment: `docc themes` does not list it and a schema
that selects it is an error. `extends:` is transitive, and it works the same way
[schema `extends:`](schema-reference.md#how-extends-merges) does.

Inheritance stays inside one theme directory. Profile packs are never merged.

### List definitions

`numbering:` defines the lists a schema selects, by name, for both markdown
lists and render numbering:

```yaml
numbering:
  Randziffer:
    format: decimal          # or upperRoman, upperLetter, lowerRoman, bullet, none
    text: "%1."              # %N is the count at level N, one-based
    size: 8pt                # the label's size, not the paragraph's
    align: right             # within the space the hanging indent reserves
    suffix: space            # what separates label from text: tab, space, nothing
    indent: 0mm
    hanging: 7mm
    style: Standard
```

`levels:` adds the deeper levels as a **flat list** — the definition itself is
level 0 and each entry is the next one down, up to nine. It is not a tree; Word
has one sequence of levels, and a level nested inside another is an error rather
than a third level.

### Fixed furniture

`prologue:` and `epilogue:` are the paragraphs around the body — letterhead,
address block, subject, closing, enclosures. A line interpolates metadata with
`{{ field.path }}`, `repeat:` emits one paragraph per element of a list field,
`frame:` positions a line absolutely (see [Frames](#frames)), and `page_break: true` starts a new page,
which is how a cover page ends and the body begins on sheet two.

`numbering:` gives a line a Word list number from a definition in the theme.
Lines naming the same definition within one block of furniture share an
instance, so a `repeat` comes out 1., 2., 3. — an enclosures index that
renumbers itself when an entry is added:

```yaml
epilogue:
  - { style: BeilagenTitel, text: "Beilagen", if_nonempty: beilagen, page_break: true }
  - { style: BeilagenItem, text: "{{ item }}", repeat: beilagen, numbering: Beilagenverzeichnis }
```

The heading needs `if_nonempty`, not `omit_if_empty`: it interpolates nothing,
so it has no placeholder to come up empty and would otherwise print over an
empty list. The items below it need nothing — a `repeat` over an empty list
emits no paragraphs — but the heading cannot know that, so it is told the field
to watch.

Pair it with a `cross_reference` rule over the same list and the index is
checked as well as generated: a Beilage cited in the body but missing from the
list, or listed and never cited, is a diagnostic rather than a discrepancy
someone notices at the counter.

Render numbering does not apply to furniture, so the marginal numbers stop at
the last paragraph of prose and the closing block is unnumbered.

## Measurements

Four value types recur, and each is parsed rather than taken as a bare number,
because a hand-edited theme full of twips is unreadable.

| Type | Written as | Notes |
|---|---|---|
| length | `"20mm"`, `"1.5cm"`, `"12pt"`, `"0.5in"`, `"1440tw"` | **Quoted**, and the unit is required. A bare number is an error. |
| font size | `"11pt"` | Half-points internally. |
| line height | `1.15` or `"14pt"` | A **number** is a multiple of the line; a **length** is an exact height. |
| colour | `"1F3864"` | Six hex digits, no `#`. |

## Top level

| Key | Type | Default | Meaning |
|---|---|---|---|
| `name` | string | file name | The identifier a schema's `theme:` names. Two themes with the same name is a load error. Never inherited. |
| `extends` | string | — | Another theme in the same directory whose keys this one inherits. See [Inheritance](#inheritance). |
| `description` | string | — | One line, shown by `docc themes`. |
| `page` | map | A4 portrait | Page geometry. |
| `defaults` | map | — | Document-wide font, size and language. |
| `formats` | map | ISO | How non-string values are written. |
| `styles` | map | — | Named style definitions. |
| `numbering` | map | — | List definitions, referenced by `styles:` mappings, `render:` rules and furniture lines. |
| `header` | map | — | Header furniture, keyed by `default`, `first` or `even`. |
| `footer` | map | — | Footer furniture, same keys. |
| `prologue` | list | — | Fixed furniture before the body — letterhead, address block, subject line. |
| `epilogue` | list | — | Fixed furniture after the body — closing, signature, enclosures. |

## `page`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `size` | string | `a4` | `a4` or `letter`. `width`/`height` override it. |
| `width`, `height` | length | from `size` | Explicit page dimensions. |
| `landscape` | bool | `false` | Swaps width and height. |
| `margins` | map | — | `top`, `bottom`, `left`, `right`, `header`, `footer`, `gutter`, each a length. |
| `continuation_margins` | map | — | Margins for pages after a section break. Unset keys fall back to `margins`. A first page with a deep letterhead margin and ordinary pages after it is the reason this exists. |
| `title_page` | bool | `false` | Gives the first page its own header and footer — the `first` key of `header:`/`footer:`. |

## `defaults`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `font` | string | — | The document's base font. |
| `size` | font size | `11pt` | The base size. |
| `lang` | string | — | The proofing language, e.g. `de-CH`. Worth setting: Word otherwise spell-checks a German brief against the machine's locale. |
| `auto_hyphenation` | bool | `false` | Enables document-wide automatic hyphenation (`w:autoHyphenation` in `word/settings.xml`) and explicitly allows it in paragraph defaults. Set `lang` for the renderer's language-specific dictionary; Word and LibreOffice may choose different breaks. No hyphens are inserted into source text. Inherited by child themes; explicit `false` turns it off. |
| `nonbreaking_after` | list of strings | `[]` | Tokens such as `"Fr."` or `"CHF"` whose following space is written as a non-breaking space when a digit comes next, so an amount never wraps away from its currency. Only the rendered document changes; the source text is left as authored. Applies within one text run. |

## `formats`

How non-string metadata is written when the furniture interpolates it. Supplied
here rather than looked up from a locale, because a locale database is a
dependency and a table is four lines of YAML.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `date` | string | ISO 8601 | A **Go reference layout**, e.g. `"2. January 2006"`. A theme that says nothing renders something unambiguous. |
| `bool` | list | `["true", "false"]` | The two words, true first. |
| `list_separator` | string | `", "` | Joins a list field into one line. |
| `amount_words` | string | — | How a money block spells an amount, with `%s` for the figure: `"(Franken %s)"`. Empty means amounts are not spelled out. The speller is German; a theme in another language leaves this unset. |
| `months` | list | English | The twelve names, in calendar order. |
| `months_short` | list | first 3 chars | Short month names. |
| `weekdays` | list | English | The seven names, **Sunday first**, matching Go's week. |
| `weekdays_short` | list | first 3 chars | Short day names. |

## `styles`

The map key is the style id a schema's `styles:` map names. Everything below is
optional; a style that sets nothing inherits the document defaults.

In the `.docx` a style whose `name` is a Word built-in (`heading 1`,
`List Paragraph`, `Quote`, `Title`, …) is written under Word's own id
(`Heading1`, `ListParagraph`, …), and the `default: true` style becomes
`Normal`, so tools that address built-ins by id find them. The key is
unaffected everywhere else. A style whose own key collides with such an id is
written as `<key>_2`.

```yaml
styles:
  Ueberschrift1:
    name: "Überschrift 1"
    based_on: Standard
    next: Standard
    size: "13pt"
    small_caps: true
    outline_level: 1
    keep_next: true
    spacing: { before: "12pt", after: "6pt" }
```

### Identity

| Key | Type | Default | Meaning |
|---|---|---|---|
| `name` | string | the map key | The display name in Word's style gallery. |
| `based_on` | string | — | Another style id to inherit from. |
| `next` | string | — | The style applied to the paragraph after this one — a heading's `next` is normally body text. |
| `default` | bool | `false` | Marks this as the document default style of its type. |
| `type` | string | `paragraph` | `paragraph` or `character`. A span style must be `character`. |
| `ui_priority` | int | — | Sort order in Word's gallery. |

### Character formatting

| Key | Type | Meaning |
|---|---|---|
| `font` | string | Typeface. |
| `size` | font size | e.g. `"10pt"`. |
| `bold`, `italic` | bool | |
| `underline` | string | An OOXML underline value; `single`, `double` and `none` are the ones in use. |
| `caps` | bool | All capitals. |
| `small_caps` | bool | Small capitals. |
| `color` | colour | e.g. `"1F3864"`. |

### Paragraph formatting

| Key | Type | Meaning |
|---|---|---|
| `align` | string | `left`, `center` (or `centre`), `right`, `justify` (or `both`). Omitting it inherits from `based_on`; writing `left` overrides an inherited justification. |
| `spacing` | map | `before`, `after` (lengths) and `line` (line height). |
| `indent` | map | `left`, `right`, `first_line`, `hanging`, all lengths. |
| `labelled_header` | map | Optional merged first row of a two-column labelled block: literal `text` and a paragraph `style`. Set it on the style mapped by `div.<name>`. It prints once per block, only when a labelled row is emitted. |
| `tabs` | list | Tab stops: `pos` (a length from the left margin, or `end` for the right margin and `half` for the middle of the text column, optionally shifted: `half-5mm`, `end-10mm`), `align` (`left`, `center`, `right`, `decimal`), `leader` (`dot`, `hyphen`, `underscore`). `end` and `half` are measured on the body's text column (`continuation_margins` when set), so a signature line drawn with `{ pos: end, align: right, leader: dot }` reaches the right margin in every theme that inherits it. |
| `borders` | map | `top`, `bottom`, `left`, `right`, each with `style` (`none`, `single`, `double`, `dotted`, `dashed`), `width` (points), `space` (length), `color`. A bottom border alone is how a rule is drawn under a letterhead. |
| `shading` | colour | Background fill. |
| `outline_level` | int | Heading depth for the navigation pane and PDF bookmarks. `1` is the top level; omit for body text. |
| `blank_lines_before` | int | Writes that many empty paragraphs before each paragraph of the style instead of space before it — lines a user can see and delete or add to with Enter, as one moves a signature part. They keep with what follows. |
| `keep_next` | bool | Stops a heading being stranded at the foot of a page. |
| `keep_lines` | bool | Keeps the paragraph's lines together. |
| `page_break_before` | bool | Starts a new page. |
| `contextual_spacing` | bool | Suppresses spacing between paragraphs of the same style — list items. |
| `suppress_auto_hyphens` | bool | Paragraph-level override for automatic hyphenation: `true` exempts this style, `false` explicitly permits it, and omission inherits. Set `false` on a body style to keep hyphenation enabled even when an application rewrites document paragraph defaults with suppression. This does not enable the document-wide flag by itself. |

Left-align styles for content with manual line breaks or short lines (party
entries, address blocks) even when the body justifies: Word stretches a justified
line that ends in a manual break. `align: left` is emitted explicitly, so it
overrides a justified `based_on` rather than deferring to it.

## `numbering`

A list definition, named by a schema's `render:` rule, by a `styles:` mapping for
`ordered_list`/`bullet_list`, or by a furniture line's `numbering:`.

| Key | Type | Meaning |
|---|---|---|
| `format` | string | The enumeration: `decimal`, `upperRoman`, `lowerRoman`, `upperLetter`, `lowerLetter`, `bullet`, `none`. |
| `text` | string | The label, with `%N` for the counter at level N: `"%1."`, `"%1.%2."`. A `%N` referring to a level the definition does not have renders as literal text. |
| `start` | int | The first number. |
| `indent`, `hanging` | length | Paragraph geometry for numbered items. |
| `font`, `size` | | The label's own typeface and size. A bullet glyph needs its font: `Symbol` for a filled bullet, `Courier New` for `o`. |
| `align` | string | Alignment of the label itself. |
| `suffix` | string | What follows the label: `tab` (default), `space` or `nothing`. Anything else makes Word offer to repair the file. |
| `restart` | string | When this level's counter goes back to `start`: `after-parent` (default, and Word's) restarts it whenever the level above increments; `never` keeps one counter running across every parent. |
| `style` | string | A paragraph style numbered items take, when the schema maps a list key to this definition rather than to a style. |
| `levels` | list | The deeper levels, each the same shape. |

**`levels:` is flat, not a tree.** The definition itself is level 0 and
`levels[i]` is level `i+1`, capped at nine. An entry that declares `levels:` of
its own is a theme author expecting a tree, and is rejected — the entries under
`levels:` are already the deeper ones.

`restart: never` is what a Stampa- und Lex-Friedrich-Erklärung needs: points 1
to 4 under `A.)` and point 5 under `B.)`, one sequence across both parents.

```yaml
numbering:
  Erklaerung:
    format: upperLetter
    text: "%1.)"
    levels:
      - { format: decimal, text: "%2.", restart: never }
```

Word honours this. LibreOffice 26.2 accepts the file but ignores the element and
restarts the sub-level anyway, so check the numbering in Word before filing.

Two lists sharing a definition share Word's abstract numbering, so they look
alike; each top-level list takes its own instance, so they restart. Render
numbering inverts that: a heading outline and a marginal number each want *one*
shared instance for the whole document, because continuing is the point.

## Furniture: `prologue`, `epilogue`, `header`, `footer`

Fixed content the document does not author. `header` and `footer` are keyed by
`default`, `first` (needs `page.title_page: true`) and `even`. Each is a list of
lines.

Text interpolates document metadata with `{{ field.path }}`, resolved against the
schema's frontmatter. **Every path is checked against the schema before anything
renders** — a typo in an address block would otherwise expand to nothing, and a
line whose fields are all empty is dropped, so the letter would post with no city
on it.

Two placeholders are reserved and expand to a Word field rather than to
metadata: `{{ page }}` is the page number and `{{ pages }}` the page count. They
are fields because the file is edited after docc built it, and a number written
as text would be wrong by then. Neither needs a schema field to back it.

```yaml
page:
  title_page: true          # page one has no footer, because none is declared

footer:
  default:
    - { style: Seitenzahl, text: "Seite {{ page }} von {{ pages }}" }
```

Both are placeholders in ordinary text, so the surrounding characters are
literal and the look is the line's `style:` — `text: "- {{ page }} -"` gives the
centred dash form.

`{{ pages }}` is the whole document's page count, not the section's — a document
whose numbering restarts at a section break still counts to the end.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `style` | string | — | A style id from `styles:`. |
| `text` | string | — | The paragraph's text, with `{{ }}` interpolation. Ignored when `runs` is set. |
| `runs` | list | — | A paragraph whose formatting changes partway through. See below. |
| `columns` | list | — | One fixed-width, borderless row in the prologue or epilogue. Each cell sets `width`, optional `padding_left`, and `lines` of styled text or runs. |
| `frame` | map | — | Places **this line** at a fixed position, out of the text flow. See [Frames](#frames). |
| `image` | map | — | A picture: `path` (relative to the theme file), `width`, `height`, `alt`. |
| `repeat` | string | — | A list field, emitting one paragraph per element. Inside the text, `{{ item }}` is the element. |
| `if_nonempty` | string | — | Emits the line only when the named field has a value — for a heading that must disappear along with the empty list it introduces. |
| `numbering` | string | — | A definition from `numbering:`, giving the line a Word list number. Lines naming the same definition within one block of furniture share an instance, so a `repeat` comes out 1., 2., 3. The label is Word numbering, not text: it renumbers itself, and a cross-reference check can still read the underlying list. |
| `omit_if_empty` | bool | `true` | Drops the line when every field it interpolates is empty. It asks about **placeholders**, so it cannot reach a line of fixed text: with nothing to be empty, neither `true` nor `false` changes anything, and `docc doctor` warns that the flag is inert. Use `if_nonempty` for a literal line that must disappear with an empty list. |
| `page_break` | bool | `false` | Starts a new page before this line. |
| `section_break` | bool | `false` | Ends the section after this line and starts the next on a new page. This is what activates `page.continuation_margins`. |
| `tabs` | list | — | Tab stops for this line, e.g. a right-aligned date. |

### `columns`

Use columns when two pieces of furniture must wrap independently, such as a
party name and its role. A row stays together on a page and may have an outer
`if_nonempty`. Cell lines support `style`, `text`, `runs`, `if_nonempty`, and
`omit_if_empty`; they are ordinary paragraphs, not nested rows or page breaks.

```yaml
prologue:
  - columns:
      - width: 101mm
        lines:
          - { style: PartyName, text: "{{ party.name }}" }
          - { style: PartyDetail, text: "{{ party.street }}" }
      - width: 49mm
        padding_left: 5mm
        lines:
          - { style: PartyRole, text: "{{ party.role }}" }
```

Set `align: right` on `PartyRole` to align the role to the right edge of its
cell. The sum of the column widths must fit in the section's text area.

### `runs`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `style` | string | — | A **character** style from `styles:`. |
| `text` | string | — | The run's text, interpolated. |
| `bold`, `italic` | bool | `false` | |
| `size` | font size | — | |
| `color` | colour | — | |
| `tab` | bool | `false` | A tab stop before the text. |
| `break` | bool | `false` | A line break before the text. |
| `omit_if_empty` | bool | `true` | Drops just this run when its interpolation is empty, leaving the rest of the line intact. Inert on a literal run, for the same reason, and warned about the same way — a literal run goes only with the line around it. |

### Frames

`frame:` takes a furniture line out of the text flow and puts it at a fixed
place on the page — the address in the envelope window, a partner column beside
the body, a note at a given spot. It is written as a floating text box, which
Word, WordCraft and LibreOffice all position exactly. (Word's older `w:framePr`
is not used: WordCraft lays a framed body paragraph into the flow, and
LibreOffice does the same to a frame that ends a header.)

| Key | Default | Meaning |
|---|---|---|
| `x`, `y` | `0` | Offset of the box's top-left corner from the anchors. |
| `width` | to the right margin | Box width. |
| `height` | grows with the text | Fixed box height; text beyond it is clipped. |
| `h_anchor` | `page` | What `x` counts from: `page`, `margin`, or `text` (the column). |
| `v_anchor` | `page` | What `y` counts from: `page`, `margin`, or `text` (the paragraph the box hangs on). |
| `v_align` | — | `top`, `center` or `bottom` of the `v_anchor` area instead of `y`: `v_anchor: margin, v_align: bottom` puts the box on the last line of the text area, whatever fills the page. |
| `wrap` | `around` | How the flow treats the box: `around` flows beside it, `top_and_bottom` clears the band it occupies, `front` and `behind` overlay it and move no text. |

Consecutive lines with identical frames share one box, so a multi-line block
repeats the same `frame:` on every line — most readably through a YAML anchor,
`frame: &addr { … }` on the first and `frame: *addr` on the rest. A different
frame starts a new box.

A box hangs on the next paragraph in the flow — unless that one starts a new
page, when it hangs on the one before, so it stays on the page it was written
on — failing that, the previous one,
which decides the page it appears on and is what `v_anchor: text` measures from.
A page-anchored box does not move when the flow does, so the text below it has
to be placed on its own: `wrap: front` with an exact-height spacer paragraph is
the predictable pairing — the box sits where it is told, the spacer decides
where the flow resumes, and neither depends on the other (see
`starter-letter`).

A **style** can carry a `frame:` too, as a Word paragraph style can. Every body
paragraph in that style is then placed by it — for a line the markdown writes
but the page positions, such as "Es folgt die Beurkundung." on the last line of
the signature page (a block mapped to a style with `v_anchor: margin, v_align:
bottom, wrap: top_and_bottom`).

Frames work in `header:` and `footer:` too. A box in a first-page header can
reach far below the header without pushing the body down, which is how a
letterhead column sits beside the address.

## Inheritance

A house style is one letterhead and one gallery across a dozen document types.
`extends:` lets each type carry only what makes it different:

```yaml
# themes/_house.yaml — a fragment: it exists to be extended
name: _house
page: { size: A4, title_page: true, margins: { top: 20mm } }
defaults: { font: Arial, size: "11pt" }
formats: { date: "2. January 2006", months: [Januar, Februar, …] }
styles:
  body:  { size: "11pt" }
  titel: { size: "14pt", bold: true }
header:
  first:
    - { image: { path: logo.png, width: "45mm", height: "12mm" } }
```

```yaml
# themes/protokoll.yaml
extends: _house
styles:
  titel: { size: "16pt" }
```

A new address, a new logo or a new body font is then one edit, not a dozen.

**A theme whose name begins with `_` is a fragment.** It is not listed by
`docc themes` and a schema that selects it is an error: it exists to be
extended. The name defaults to the file name, so `_house.yaml` needs no `name:`.

Resolution is within one theme directory. There is no cross-pack parent —
profile packs are still never merged, and a base pack silently changing header
spacing in every firm that installed it is the failure a compiler exists to
prevent. Naming an unknown parent is an error, and so is a cycle.

### Merge rules

Inheritance merges the YAML documents, then decodes once. That is what lets a
child set a value back to zero — `title_page: false` under a parent that sets
it true — which a merge over decoded structs cannot express, because it cannot
tell a key left out from a key set to its zero value.

| Kind | Rule |
|---|---|
| mappings (`styles`, `numbering`, `header`, `footer`, `page`, `formats`, …) | Merged key by key, at every depth. A child changing one style keeps the rest of the gallery. |
| sequences (`prologue`, `epilogue`, each `[]` under a `header`/`footer` key) | Replaced wholesale when the child declares them. Half a letterhead is more confusing than a restated one. |
| scalars | Replaced when the child declares them, including with a zero value. |
| `name` | Never inherited. Two themes with one identity would make the second unreachable. |

`extends:` is transitive — house style, then practice area, then document type —
and matches how schema `extends:` already works. Two different inheritance
semantics in one product would be a defect, not a feature.

## What a theme cannot do

Two ceilings, both deliberate, both stated so they are not discovered:

1. **The property vocabulary above is the whole vocabulary.** Word features it
   does not name — character spacing, highlighting, banded table styles — are
   unreachable without extending `internal/theme` and the writer.
2. **Some constructs never reach a style at all.** `**bold**`, `*italic*`,
   inline `` `code` `` (always Courier New), links (always `0000EE`, underlined,
   and rendered as text rather than a live hyperlink), and table borders and
   column widths (a 0.5pt grid, columns split evenly). A schema that maps one of
   these is not overridden but ignored, which is why `docc doctor` reports it.

See the [What a theme cannot change](authoring.md#what-a-theme-cannot-change).

## Validation

`emit.Validate` holds a schema and a theme together and checks, before a single
paragraph is built:

- every style the schema maps exists here, as a style or a numbering definition;
- every `{{ path }}` the furniture interpolates resolves through the schema's
  frontmatter and object types;
- every definition a `render:` rule names exists, and the rule says where
  numbering starts exactly once;
- every numbering definition is one Word will render — nine levels or fewer, a
  known `suffix`, no nested `levels:`;
- every furniture line's `numbering:` names a definition that exists.

`docc doctor` runs all of it for every schema in the project. It used to run only
as a side effect of building a valid document.
