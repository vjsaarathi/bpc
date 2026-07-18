// Package hexpanel implements the hex dump panel shown when the user presses x.
package hexpanel

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vjsaarathi/bpc"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/styles"
)

const bytesPerRow = 16

// Model is the Bubble Tea model for the hex dump panel.
type Model struct {
	vp          viewport.Model
	data        []byte
	field       *bpc.Field // currently selected field (for highlighting)
	focused     bool
	width       int
	height      int
}

// New creates a new hex panel model.
func New(width, height int) Model {
	vp := viewport.New(width-4, height-4)
	return Model{vp: vp, width: width, height: height}
}

// SetData updates the binary data displayed.
func (m *Model) SetData(data []byte) {
	m.data = data
	m.refresh()
}

// SetField updates which field to highlight and scrolls to it.
func (m *Model) SetField(f *bpc.Field) {
	m.field = f
	m.refresh()
	if f != nil {
		// Scroll to the field's first byte.
		targetRow := (f.BitOffset / 8) / bytesPerRow
		m.vp.SetYOffset(targetRow)
	}
}

// SetFocused marks the panel focused.
func (m *Model) SetFocused(f bool) { m.focused = f }

// SetSize updates panel dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
	m.vp.Width = w - 4
	m.vp.Height = h - 4
	m.refresh()
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.focused {
		return m, nil
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// View implements tea.Model.
func (m Model) View() string {
	title := styles.TitleBar("Hex Dump", m.focused)
	return styles.PanelBorder(m.focused).
		Width(m.width - 2).
		Height(m.height - 2).
		Render(title + "\n" + m.vp.View())
}

func (m *Model) refresh() {
	if len(m.data) == 0 {
		m.vp.SetContent(styles.Muted.Render("No data loaded."))
		return
	}
	m.vp.SetContent(renderHex(m.data, m.field))
}

// ── Rendering ────────────────────────────────────────────────────────────────

func renderHex(data []byte, selected *bpc.Field) string {
	var sb strings.Builder

	// Header row.
	header := styles.Muted.Render(
		"Offset    " +
			"00 01 02 03 04 05 06 07  08 09 0A 0B 0C 0D 0E 0F  " +
			"ASCII",
	)
	sb.WriteString(header)
	sb.WriteByte('\n')

	// Determine highlighted byte range from selected field.
	hlStart, hlEnd := -1, -1
	if selected != nil {
		hlStart = selected.BitOffset / 8
		hlEnd = (selected.BitOffset + selected.BitWidth() + 7) / 8
	}

	for row := 0; row*bytesPerRow < len(data); row++ {
		start := row * bytesPerRow
		end := start + bytesPerRow
		if end > len(data) {
			end = len(data)
		}
		chunk := data[start:end]

		// Offset column.
		sb.WriteString(styles.Muted.Render(fmt.Sprintf("%08X  ", start)))

		// Hex bytes.
		for i, b := range chunk {
			bytePos := start + i
			hexStr := fmt.Sprintf("%02X", b)
			if bytePos >= hlStart && bytePos < hlEnd {
				sb.WriteString(lipgloss.NewStyle().
					Background(styles.ColorSelected).
					Foreground(lipgloss.Color("#FFFFFF")).
					Render(hexStr))
			} else {
				sb.WriteString(hexStr)
			}
			sb.WriteByte(' ')
			if i == 7 {
				sb.WriteByte(' ')
			}
		}
		// Pad if last row is short.
		for i := len(chunk); i < bytesPerRow; i++ {
			sb.WriteString("   ")
			if i == 7 {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(" ")

		// ASCII column.
		for i, b := range chunk {
			bytePos := start + i
			ch := rune(b)
			if !unicode.IsPrint(ch) || b > 126 {
				ch = '.'
			}
			s := string(ch)
			if bytePos >= hlStart && bytePos < hlEnd {
				sb.WriteString(lipgloss.NewStyle().
					Background(styles.ColorSelected).
					Foreground(lipgloss.Color("#FFFFFF")).
					Render(s))
			} else {
				sb.WriteString(styles.Muted.Render(s))
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}
