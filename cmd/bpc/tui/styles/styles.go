package styles

import "github.com/charmbracelet/lipgloss"

// Colour palette — single source of truth for the entire TUI.
var (
	ColorPrimary  = lipgloss.Color("#7C3AED") // purple accent
	ColorAccent   = lipgloss.Color("#06B6D4") // cyan highlight
	ColorMuted    = lipgloss.Color("#6B7280") // dim / secondary text
	ColorError    = lipgloss.Color("#EF4444") // error red
	ColorSuccess  = lipgloss.Color("#10B981") // success green
	ColorBg       = lipgloss.Color("#0F172A") // dark background
	ColorBorder   = lipgloss.Color("#334155") // panel border
	ColorSelected = lipgloss.Color("#1E40AF") // selection highlight
	ColorFocused  = lipgloss.Color("#7C3AED") // focused panel border
)

// Base styles.
var (
	Bold   = lipgloss.NewStyle().Bold(true)
	Muted  = lipgloss.NewStyle().Foreground(ColorMuted)
	Accent = lipgloss.NewStyle().Foreground(ColorAccent)
	Error  = lipgloss.NewStyle().Foreground(ColorError).Bold(true)
)

// PanelBorder returns a panel border style. focused toggles the highlight colour.
func PanelBorder(focused bool) lipgloss.Style {
	color := ColorBorder
	if focused {
		color = ColorFocused
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(color).
		Padding(0, 1)
}

// TitleBar returns a styled title for a panel header.
func TitleBar(title string, focused bool) string {
	color := ColorMuted
	if focused {
		color = ColorPrimary
	}
	return lipgloss.NewStyle().
		Foreground(color).
		Bold(focused).
		Render("─── " + title + " ")
}
