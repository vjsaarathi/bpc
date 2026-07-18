// Package inspector implements the field inspector panel and inline editor.
package inspector

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vjsaarathi/bpc"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/styles"
	luabpc "github.com/vjsaarathi/bpc/lua"
)

// FieldEditedMsg is emitted when the user confirms a new field value.
type FieldEditedMsg struct {
	Field    *bpc.Field
	NewValue uint64
}

// Mode tracks whether the inspector is showing or editing.
type Mode int

const (
	ModeView Mode = iota
	ModeEdit
)

// Model is the Bubble Tea model for the inspector panel.
type Model struct {
	field    *bpc.Field
	meta     *luabpc.FieldMeta
	data     []byte
	mode     Mode
	input    textinput.Model
	focused  bool
	width    int
	height   int
	errMsg   string
	// enum edit state
	enumIdx  int
}

// New creates an inspector model.
func New(width, height int) Model {
	ti := textinput.New()
	ti.Placeholder = "42 / 0x2A / b101010 / o52"
	ti.CharLimit = 20
	return Model{
		input:  ti,
		width:  width,
		height: height,
	}
}

// SetField updates the currently displayed field.
func (m *Model) SetField(f *bpc.Field, meta *luabpc.FieldMeta, data []byte) {
	m.field = f
	m.meta = meta
	m.data = data
	m.mode = ModeView
	m.errMsg = ""
}

// SetFocused marks the panel focused.
func (m *Model) SetFocused(f bool) { m.focused = f }

// SetSize updates panel dimensions.
func (m *Model) SetSize(w, h int) { m.width = w; m.height = h }

// IsEditing reports whether the panel is in edit mode.
func (m Model) IsEditing() bool { return m.mode == ModeEdit }

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.mode == ModeEdit {
			return m.updateEdit(msg)
		}
		if !m.focused {
			return m, nil
		}
		switch msg.String() {
		case "e":
			if m.field != nil {
				m.enterEdit()
			}
		case "up", "k":
			if m.meta != nil && m.meta.EnumDef != nil {
				if m.enumIdx > 0 {
					m.enumIdx--
				}
			}
		case "down", "j":
			if m.meta != nil && m.meta.EnumDef != nil {
				if m.enumIdx < len(m.meta.EnumDef.Variants)-1 {
					m.enumIdx++
				}
			}
		}
	}
	return m, nil
}

// EnterEdit programmatically activates edit mode for the current field.
// Called by the root model when the user presses 'e' from the diagram panel.
func (m *Model) EnterEdit() {
	if m.field == nil {
		return
	}
	m.enterEdit()
}

func (m *Model) enterEdit() {
	if m.meta != nil && m.meta.EnumDef != nil {
		// Enum edit: find current variant index.
		m.mode = ModeEdit
		return
	}
	var val uint64
	if m.data != nil {
		val = readFieldValue(m.field, m.data)
	}
	m.input.SetValue(fmt.Sprintf("%d", val))
	m.input.Focus()
	m.mode = ModeEdit
	m.errMsg = ""
}

func (m Model) updateEdit(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = ModeView
		m.input.Blur()
		return m, nil
	case "enter":
		// Enum field.
		if m.meta != nil && m.meta.EnumDef != nil && m.enumIdx < len(m.meta.EnumDef.Variants) {
			v := m.meta.EnumDef.Variants[m.enumIdx]
			m.mode = ModeView
			return m, func() tea.Msg {
				return FieldEditedMsg{Field: m.field, NewValue: v.Key}
			}
		}
		// Free-text field.
		raw := strings.TrimSpace(m.input.Value())
		val, err := parseValue(raw)
		if err != nil {
			m.errMsg = "invalid value: " + err.Error()
			return m, nil
		}
		maxVal := uint64((1 << m.field.BitWidth()) - 1)
		if m.field.BitWidth() < 64 && val > maxVal {
			m.errMsg = fmt.Sprintf("value %d exceeds %d-bit max (%d)", val, m.field.BitWidth(), maxVal)
			return m, nil
		}
		m.mode = ModeView
		m.input.Blur()
		m.errMsg = ""
		return m, func() tea.Msg { return FieldEditedMsg{Field: m.field, NewValue: val} }
	case "up", "k":
		if m.meta != nil && m.meta.EnumDef != nil {
			if m.enumIdx > 0 {
				m.enumIdx--
			}
			return m, nil
		}
	case "down", "j":
		if m.meta != nil && m.meta.EnumDef != nil {
			if m.enumIdx < len(m.meta.EnumDef.Variants)-1 {
				m.enumIdx++
			}
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View implements tea.Model.
func (m Model) View() string {
	title := styles.TitleBar("Field Inspector", m.focused)
	content := m.renderContent()
	return styles.PanelBorder(m.focused).
		Width(m.width - 2).
		Height(m.height - 2).
		Render(title + "\n" + content)
}

func (m Model) renderContent() string {
	if m.field == nil {
		return styles.Muted.Render("  Select a field in the diagram to inspect it.")
	}
	f := m.field

	// ── Header row ──────────────────────────────────────────────────────
	rows := []string{
		row("Name    ", f.Name),
		row("Type    ", fieldTypeName(f, m.meta)),
		row("Offset  ", fmt.Sprintf("%d bits (byte %d)", f.BitOffset, f.BitOffset/8)),
		row("Width   ", fmt.Sprintf("%d bits (%d bytes)", f.BitWidth(), f.BitWidth()/8)),
	}

	if m.data != nil && len(m.data) > 0 {
		val := readFieldValue(f, m.data)
		rawHex := hexBytes(m.data, f.BitOffset, f.BitWidth())
		rows = append(rows,
			row("Raw Hex ", rawHex),
			row("Value   ", formatValue(val, f, m.meta)),
		)
	} else {
		rows = append(rows,
			row("Value   ", styles.Muted.Render("0 (0x0) — not yet set")),
		)
	}

	var sb strings.Builder
	for _, r := range rows {
		sb.WriteString(r)
		sb.WriteByte('\n')
	}

	// ── Edit UI ──────────────────────────────────────────────────────────
	if m.mode == ModeEdit {
		sb.WriteString("\n")
		if m.meta != nil && m.meta.EnumDef != nil {
			sb.WriteString(m.renderEnumPicker())
		} else {
			sb.WriteString("  " + m.input.View() + "\n")
			sb.WriteString(styles.Muted.Render("  [Enter] confirm  [Esc] cancel") + "\n")
		}
		if m.errMsg != "" {
			sb.WriteString(styles.Error.Render("  ⚠ "+m.errMsg) + "\n")
		}
	} else {
		sb.WriteString("\n")
		hint := "[e] Edit  [s] Save new buffer"
		sb.WriteString(styles.Muted.Render("  "+hint) + "\n")
	}

	return sb.String()
}

func (m Model) renderEnumPicker() string {
	if m.meta == nil || m.meta.EnumDef == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(styles.Muted.Render("  Select variant:") + "\n")
	for i, v := range m.meta.EnumDef.Variants {
		prefix := "  "
		line := fmt.Sprintf("%d — %s  (%s)", v.Key, v.ShortName, v.Description)
		if i == m.enumIdx {
			sb.WriteString(lipgloss.NewStyle().
				Background(styles.ColorSelected).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true).
				Render(prefix+line) + "\n")
		} else {
			sb.WriteString(prefix + line + "\n")
		}
	}
	sb.WriteString(styles.Muted.Render("  [↑↓] Navigate  [Enter] Confirm  [Esc] Cancel") + "\n")
	return sb.String()
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func row(label, value string) string {
	return "  " + styles.Muted.Render(label+": ") + value
}

func fieldTypeName(f *bpc.Field, meta *luabpc.FieldMeta) string {
	switch f.Type {
	case bpc.FieldTypeEnum:
		name := "Enum"
		if meta != nil && meta.EnumDef != nil {
			name = "Enum(" + meta.EnumDef.Name + ")"
		}
		return name
	case bpc.FieldTypeNested:
		name := "Nested Layout"
		if meta != nil && meta.NestedMeta != nil {
			name = "Layout(" + meta.NestedMeta.Name + ")"
		}
		return name
	default:
		if f.Width.Kind == 1 { // WidthVariable
			return fmt.Sprintf("Variable → %s (source: %s)", unitName(f.Width.Unit), f.Width.SourceField)
		}
		return "Primitive"
	}
}

func unitName(u bpc.Unit) string {
	if u == bpc.UnitBytes {
		return "Bytes"
	}
	return "Bits"
}

func readFieldValue(f *bpc.Field, data []byte) uint64 {
	if f == nil || len(data) == 0 {
		return 0
	}
	val, _ := bpc.ReadBitsAt(data, f.BitOffset, f.BitWidth())
	return val
}

func formatValue(val uint64, f *bpc.Field, meta *luabpc.FieldMeta) string {
	base := fmt.Sprintf("%d (0x%X)", val, val)
	if meta != nil && meta.EnumDef != nil {
		for _, v := range meta.EnumDef.Variants {
			if v.Key == val {
				return fmt.Sprintf("%s — %q (%s)", base, v.ShortName, v.Description)
			}
		}
		return base + " (unknown variant)"
	}
	return base
}

func hexBytes(data []byte, bitOffset, bitWidth int) string {
	if len(data) == 0 {
		return "—"
	}
	startByte := bitOffset / 8
	endByte := (bitOffset + bitWidth + 7) / 8
	if endByte > len(data) {
		endByte = len(data)
	}
	var parts []string
	for _, b := range data[startByte:endByte] {
		parts = append(parts, fmt.Sprintf("%02X", b))
	}
	return strings.Join(parts, " ")
}

func parseValue(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty input")
	}
	// Hex: 0x... or 0X...
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		return strconv.ParseUint(s[2:], 16, 64)
	}
	// Binary: 0b... / 0B... or b...
	if strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B") {
		return strconv.ParseUint(s[2:], 2, 64)
	}
	if strings.HasPrefix(s, "b") || strings.HasPrefix(s, "B") {
		return strconv.ParseUint(s[1:], 2, 64)
	}
	// Octal: 0o... / 0O... or o...
	if strings.HasPrefix(s, "0o") || strings.HasPrefix(s, "0O") {
		return strconv.ParseUint(s[2:], 8, 64)
	}
	if strings.HasPrefix(s, "o") || strings.HasPrefix(s, "O") {
		return strconv.ParseUint(s[1:], 8, 64)
	}
	// Decimal.
	return strconv.ParseUint(s, 10, 64)
}

// WriteField encodes val into data at f's bit position using big-endian
// MSB-first encoding.
func WriteField(f *bpc.Field, data []byte, val uint64) {
	bits := f.BitWidth()
	offset := f.BitOffset
	// Write bit by bit from MSB.
	for i := bits - 1; i >= 0; i-- {
		byteIdx := offset / 8
		bitIdx := 7 - (offset % 8)
		if byteIdx >= len(data) {
			break
		}
		if (val>>uint(i))&1 == 1 {
			data[byteIdx] |= 1 << uint(bitIdx)
		} else {
			data[byteIdx] &^= 1 << uint(bitIdx)
		}
		offset++
	}
	_ = binary.BigEndian // imported for clarity
}
