// Package statusbar implements the two-row status footer shown at the bottom
// of every TUI screen.
package statusbar

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/styles"
)

// Model holds the current status bar state.
type Model struct {
	width       int
	schemaPath  string
	dataPath    string
	totalBits   int
	modified    bool
	contextHint string // context-sensitive key hint row
}

// New creates a new status bar.
func New(width int) Model {
	return Model{width: width}
}

// SetWidth updates the terminal width.
func (m *Model) SetWidth(w int) { m.width = w }

// SetSchema records the active schema file path.
func (m *Model) SetSchema(path string) { m.schemaPath = path }

// SetData records the active data file path.
func (m *Model) SetData(path string) { m.dataPath = path }

// SetTotalBits records the resolved layout total bit length.
func (m *Model) SetTotalBits(n int) { m.totalBits = n }

// SetModified marks the buffer as modified (unsaved).
func (m *Model) SetModified(v bool) { m.modified = v }

// SetContextHint sets the context-sensitive key hint shown on row 2.
func (m *Model) SetContextHint(hint string) { m.contextHint = hint }

// View renders the two-row status bar.
func (m Model) View() string {
	// ── Row 1: info breadcrumb ────────────────────────────────────────────
	schema := "‹no schema›"
	if m.schemaPath != "" {
		schema = trimPath(m.schemaPath)
	}
	data := ""
	if m.dataPath != "" {
		data = " │ " + trimPath(m.dataPath)
	}
	bits := ""
	if m.totalBits > 0 {
		bits = fmt.Sprintf(" │ %d bits", m.totalBits)
	}
	modified := ""
	if m.modified {
		modified = " " + styles.Error.Render("[MODIFIED]")
	}

	infoRow := lipgloss.NewStyle().
		Foreground(styles.ColorMuted).
		Width(m.width).
		Render(fmt.Sprintf(" bpc │ %s%s%s%s", schema, data, bits, modified))

	// ── Row 2: key hints ──────────────────────────────────────────────────
	hint := m.contextHint
	if hint == "" {
		hint = "[tab] Panel  [↑↓] Navigate  [e] Edit  [x] Hex  [s] Save  [r] Reload  [?] Help  [q] Quit"
	}
	hintRow := lipgloss.NewStyle().
		Foreground(styles.ColorMuted).
		Width(m.width).
		Background(lipgloss.Color("#1E293B")).
		Render(" " + hint)

	return strings.Join([]string{infoRow, hintRow}, "\n")
}

// Height returns the number of rows the status bar occupies.
func (m Model) Height() int { return 2 }

func trimPath(p string) string {
	parts := strings.Split(p, "/")
	if len(parts) == 0 {
		return p
	}
	return parts[len(parts)-1]
}
