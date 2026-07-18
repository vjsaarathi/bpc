// Package diagram renders a bpc.Layout as a packet diagram using bounding-box
// style cells that each show their absolute bit range [start..end].
package diagram

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vjsaarathi/bpc"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/styles"
	luabpc "github.com/vjsaarathi/bpc/lua"
)

// charsPerBit is the terminal character width allocated per bit in the diagram.
const charsPerBit = 3

// Model is the Bubble Tea model for the packet diagram panel.
type Model struct {
	vp          viewport.Model
	layout      *luabpc.CompiledLayout
	flatFields  []*bpc.Field
	flatMetas   []*luabpc.FieldMeta
	rowWidth    int // bits per row
	selectedIdx int // currently selected field index
	focused     bool
	width       int
	height      int
	errMsg      string
}

// New creates a new diagram model.
func New(width, height, rowWidth int) Model {
	vp := viewport.New(width, height)
	return Model{
		vp:       vp,
		rowWidth: rowWidth,
		width:    width,
		height:   height,
	}
}

// SetLayout updates the layout to render and flattens nested layouts with
// absolute bit offsets so the diagram can display correct [start..end] labels.
func (m *Model) SetLayout(cl *luabpc.CompiledLayout) {
	m.layout = cl
	m.selectedIdx = 0
	m.errMsg = ""

	m.flatFields = nil
	m.flatMetas = nil

	var flatten func(l *bpc.Layout, metas []luabpc.FieldMeta, prefix string, offsetBase int)
	flatten = func(l *bpc.Layout, metas []luabpc.FieldMeta, prefix string, offsetBase int) {
		fields := l.Fields()
		for i := range fields {
			f := &fields[i]
			var meta *luabpc.FieldMeta
			if i < len(metas) {
				meta = &metas[i]
			}
			if f.Type == bpc.FieldTypeNested && f.Nested != nil {
				var nestedMetas []luabpc.FieldMeta
				if meta != nil && meta.NestedMeta != nil {
					nestedMetas = meta.NestedMeta.FieldMeta
				}
				// Recurse with accumulated absolute offset.
				flatten(f.Nested, nestedMetas, prefix+f.Name+".", offsetBase+f.BitOffset)
			} else {
				fCopy := *f
				fCopy.Name = prefix + fCopy.Name
				fCopy.BitOffset = offsetBase + f.BitOffset // make absolute
				m.flatFields = append(m.flatFields, &fCopy)
				m.flatMetas = append(m.flatMetas, meta)
			}
		}
	}
	if cl != nil {
		flatten(cl.Layout, cl.FieldMeta, "", 0)
	}

	m.refresh()
}

// SetError displays an error message instead of the diagram.
func (m *Model) SetError(err string) {
	m.errMsg = err
	m.refresh()
}

// SetFocused marks the panel as focused or not.
func (m *Model) SetFocused(f bool) {
	m.focused = f
}

// SetSize updates the panel dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.vp.Width = w - 4
	m.vp.Height = h - 4
	m.refresh()
}

// SelectedIndex returns the currently highlighted field index.
func (m Model) SelectedIndex() int { return m.selectedIdx }

// SelectedField returns the currently highlighted bpc.Field, or nil.
func (m Model) SelectedField() *bpc.Field {
	if m.selectedIdx < 0 || m.selectedIdx >= len(m.flatFields) {
		return nil
	}
	return m.flatFields[m.selectedIdx]
}

// SelectedMeta returns the FieldMeta for the selected field.
func (m Model) SelectedMeta() *luabpc.FieldMeta {
	if m.selectedIdx < 0 || m.selectedIdx >= len(m.flatMetas) {
		return nil
	}
	return m.flatMetas[m.selectedIdx]
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.focused {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.selectedIdx > 0 {
				m.selectedIdx--
				m.refresh()
			}
			return m, nil
		case "down", "j":
			if m.selectedIdx < len(m.flatFields)-1 {
				m.selectedIdx++
				m.refresh()
			}
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// View implements tea.Model.
func (m Model) View() string {
	title := styles.TitleBar("Schema", m.focused)
	inner := m.vp.View()
	return styles.PanelBorder(m.focused).
		Width(m.width - 2).
		Height(m.height - 2).
		Render(title + "\n" + inner)
}

// refresh rebuilds the viewport content.
func (m *Model) refresh() {
	if m.errMsg != "" {
		m.vp.SetContent(styles.Error.Render("⚠  " + m.errMsg))
		return
	}
	if len(m.flatFields) == 0 {
		m.vp.SetContent(styles.Muted.Render("No schema loaded."))
		return
	}
	content, selLine := renderDiagram(m.flatFields, m.rowWidth, m.selectedIdx)
	m.vp.SetContent(content)
	// Scroll so the selected field is visible, centered vertically if possible.
	if selLine >= 0 {
		target := selLine - m.vp.Height/2
		if target < 0 {
			target = 0
		}
		m.vp.SetYOffset(target)
	}
}

// ── Rendering ────────────────────────────────────────────────────────────────

// cellSpec describes one positioned cell on a diagram row.
type cellSpec struct {
	fieldIdx int
	name     string // short display name (group prefix stripped, or "···")
	bitWidth int    // bits this chunk occupies
	colStart int    // bit position within the row
	isCont   bool   // true if this is a continuation chunk
	absStart int    // absolute bit offset of the start of this chunk
	absEnd   int    // absolute bit offset of the end of this chunk (inclusive)
	group    string // top-level layout group name (e.g. "ethernet", "ipv4")
}

// groupOf extracts the top-level layout prefix from a dotted field name.
// "ethernet.dst_mac" → "ethernet". Returns "" for top-level fields.
func groupOf(name string) string {
	if dot := strings.Index(name, "."); dot >= 0 {
		return name[:dot]
	}
	return ""
}

// shortName strips the group prefix from a dotted name.
// "ethernet.dst_mac" → "dst_mac". No-op for top-level fields.
func shortName(name string) string {
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		return name[dot+1:]
	}
	return name
}

// renderDiagram produces the full packet diagram string and the 0-indexed line
// number of the row containing selectedIdx (for auto-scrolling). Returns -1 as
// the line if no selection exists.
func renderDiagram(fields []*bpc.Field, rowWidth, selectedIdx int) (string, int) {
	if len(fields) == 0 {
		return styles.Muted.Render("Empty layout."), -1
	}

	// ── 1. Build rows of cellSpecs ───────────────────────────────────────────
	type rowEntry struct {
		cells []cellSpec
	}

	var rows []rowEntry
	cursor := 0
	var curCells []cellSpec

	for i, f := range fields {
		w := f.BitWidth()
		group := groupOf(f.Name)
		sn := shortName(f.Name)
		label := fmt.Sprintf("%s (%d)", sn, f.BitWidth())

		if f.Width.Kind == bpc.WidthVariable || f.Width.Kind == bpc.WidthNested {
			w = rowWidth
			label = sn + " (var)"
		}
		if w == 0 {
			continue
		}

		remaining := w
		isCont := false
		for remaining > 0 {
			avail := rowWidth - cursor
			if avail == 0 {
				rows = append(rows, rowEntry{cells: curCells})
				curCells = nil
				cursor = 0
				avail = rowWidth
			}
			take := remaining
			if take > avail {
				take = avail
			}
			consumed := w - remaining
			chunkAbsStart := f.BitOffset + consumed
			chunkAbsEnd := chunkAbsStart + take - 1

			dispName := label
			if isCont {
				dispName = "···"
			}

			curCells = append(curCells, cellSpec{
				fieldIdx: i,
				name:     dispName,
				bitWidth: take,
				colStart: cursor,
				isCont:   isCont,
				absStart: chunkAbsStart,
				absEnd:   chunkAbsEnd,
				group:    group,
			})
			cursor += take
			remaining -= take
			isCont = true
		}
	}
	if len(curCells) > 0 {
		rows = append(rows, rowEntry{cells: curCells})
	}

	// ── 2. Render rows, tracking line numbers ────────────────────────────────
	var sb strings.Builder
	seenGroups := map[string]bool{}
	linesSoFar := 0
	selectedLine := -1

	for ri, row := range rows {
		// Group section header — appears before the first row of each group.
		if len(row.cells) > 0 {
			g := row.cells[0].group
			if g != "" && !seenGroups[g] {
				seenGroups[g] = true
				if ri > 0 {
					sb.WriteByte('\n')
					linesSoFar++
				}
				sb.WriteString(renderGroupHeader(g))
				sb.WriteByte('\n')
				linesSoFar++
			}
		}

		// Record the content line (top+1) of the row that has the selected field.
		if selectedLine < 0 {
			for _, c := range row.cells {
				if c.fieldIdx == selectedIdx {
					// linesSoFar points at the top border line; +1 is the label line.
					selectedLine = linesSoFar + 1
					break
				}
			}
		}

		renderBoxRow(&sb, row.cells, selectedIdx)
		linesSoFar += 3 // top, mid, bot

		if ri < len(rows)-1 {
			sb.WriteByte('\n')
			linesSoFar++
		}
	}

	return sb.String(), selectedLine
}

// renderGroupHeader renders a coloured section divider for a layout group.
func renderGroupHeader(group string) string {
	title := strings.ToUpper(group[:1]) + group[1:]
	dashes := strings.Repeat("─", 42)
	return styles.Accent.Render(" ── " + title + " " + dashes)
}

// renderBoxRow renders a row as a horizontal sequence of standalone bounding
// boxes, each showing [absStart..absEnd] on its top border.
func renderBoxRow(sb *strings.Builder, cells []cellSpec, selectedIdx int) {
	tops := make([]string, len(cells))
	mids := make([]string, len(cells))
	bots := make([]string, len(cells))

	for i, c := range cells {
		tops[i], mids[i], bots[i] = buildCellBox(c, selectedIdx)
	}

	const gap = "  " // 2-char gap between adjacent boxes
	sb.WriteString(" " + strings.Join(tops, gap) + "\n")
	sb.WriteString(" " + strings.Join(mids, gap) + "\n")
	sb.WriteString(" " + strings.Join(bots, gap) + "\n")
}

// buildCellBox constructs the three lines (top, content, bottom) for a single
// field cell.  The top border encodes the absolute bit range [absStart..absEnd].
func buildCellBox(c cellSpec, selectedIdx int) (top, mid, bot string) {
	startStr := fmt.Sprintf("%d", c.absStart)
	endStr := fmt.Sprintf("%d", c.absEnd)

	// ── Compute inner width ─────────────────────────────────────────────────
	// Inner width is between the │ borders (excludes │ chars themselves).
	// Constraints:
	//   a) Must fit the label with at least one space each side.
	//   b) Must fit "─{start}──{end}─" with at least one fill char between nums.
	//   c) Proportional to bit width for visual accuracy.
	labelRunes := []rune(c.name)
	minFromLabel := len(labelRunes) + 2
	minFromHeader := len(startStr) + len(endStr) + 3 // "─S─…─E─" needs S+E+3
	minFromBits := c.bitWidth * charsPerBit
	if minFromBits < 6 {
		minFromBits = 6
	}

	innerW := minFromBits
	if innerW < minFromLabel {
		innerW = minFromLabel
	}
	if innerW < minFromHeader {
		innerW = minFromHeader
	}

	// ── Top border: ┌─{start}────{end}─┐ ────────────────────────────────────
	fill := innerW - len(startStr) - len(endStr) - 2 // 2 = one ─ each side
	if fill < 1 {
		fill = 1
		innerW = len(startStr) + len(endStr) + 3
	}
	top = "┌─" + startStr + strings.Repeat("─", fill) + endStr + "─┐"

	// ── Content: │  label  │ ─────────────────────────────────────────────────
	selected := c.fieldIdx == selectedIdx
	var contentStyle lipgloss.Style
	switch {
	case selected:
		contentStyle = lipgloss.NewStyle().
			Background(styles.ColorSelected).
			Foreground(lipgloss.Color("#FFFFFF")).
			Bold(true)
	case c.isCont:
		contentStyle = lipgloss.NewStyle().Foreground(styles.ColorMuted)
	default:
		contentStyle = lipgloss.NewStyle()
	}
	label := centre(c.name, innerW)
	mid = "│" + contentStyle.Render(label) + "│"

	// ── Bottom: └──────────┘ ─────────────────────────────────────────────────
	bot = "└" + strings.Repeat("─", innerW) + "┘"

	return
}

// centre centres s within width chars, truncating with … when too long.
func centre(s string, width int) string {
	runes := []rune(s)
	if len(runes) > width {
		if width <= 1 {
			return string(runes[:width])
		}
		return string(runes[:width-1]) + "…"
	}
	pad := width - len(runes)
	left := pad / 2
	right := pad - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}
