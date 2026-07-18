// Package filepicker implements the ranger-style two-pane file picker shown
// when bpc is launched without --schema / --data flags.
package filepicker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/styles"
)

// FileSelectedMsg is emitted when the user picks a file.
type FileSelectedMsg struct {
	Path  string
	IsSchema bool // true = schema pick, false = data pick
}

// entry represents one item in the directory listing.
type entry struct {
	name  string
	isDir bool
	path  string
}

// Stage tracks what the user is currently picking.
type Stage int

const (
	StageSchema Stage = iota // picking the schema file
	StageData                // picking the optional data file
)

// Model is the Bubble Tea model for the file picker.
type Model struct {
	dir         string
	entries     []entry
	cursor      int
	stage       Stage
	schemaPath  string
	focused     bool // left pane focused
	width       int
	height      int
	err         string
}

// New creates a file picker starting in the given directory.
func New(dir string, width, height int) Model {
	m := Model{width: width, height: height, focused: true}
	m.cd(dir)
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.entries)-1 {
				m.cursor++
			}
		case "backspace", "h":
			parent := filepath.Dir(m.dir)
			if parent != m.dir {
				m.cd(parent)
			}
		case "enter", "l":
			if len(m.entries) == 0 {
				return m, nil
			}
			e := m.entries[m.cursor]
			if e.isDir {
				m.cd(e.path)
				return m, nil
			}
			// File selected.
			if m.stage == StageSchema {
				m.schemaPath = e.path
				m.stage = StageData
				return m, func() tea.Msg {
					return FileSelectedMsg{Path: e.path, IsSchema: true}
				}
			}
			return m, func() tea.Msg {
				return FileSelectedMsg{Path: e.path, IsSchema: false}
			}
		case " ":
			// Space in data stage skips data file selection.
			if m.stage == StageData {
				return m, func() tea.Msg {
					return FileSelectedMsg{Path: "", IsSchema: false}
				}
			}
		}
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() string {
	half := m.width / 2

	left := m.renderLeft(half)
	right := m.renderRight(half)

	cols := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	prompt := ""
	switch m.stage {
	case StageSchema:
		prompt = "Select a schema file (.lua)"
	case StageData:
		selected := filepath.Base(m.schemaPath)
		prompt = fmt.Sprintf("Schema: %s  │  Select a data file (or [Space] to skip)", selected)
	}
	footer := lipgloss.NewStyle().
		Foreground(styles.ColorAccent).
		Width(m.width).
		Render(" " + prompt)

	return lipgloss.JoinVertical(lipgloss.Left, cols, footer)
}

func (m Model) renderLeft(width int) string {
	title := styles.TitleBar("Directory: "+filepath.Base(m.dir), true)
	var sb strings.Builder
	sb.WriteString(title + "\n")

	visibleHeight := m.height - 6
	start := 0
	if m.cursor > visibleHeight-1 {
		start = m.cursor - visibleHeight + 1
	}

	for i := start; i < len(m.entries) && i < start+visibleHeight; i++ {
		e := m.entries[i]
		icon := "📄"
		if e.isDir {
			icon = "📁"
		}
		name := e.name
		if len(name) > width-6 {
			name = name[:width-6] + "…"
		}
		line := fmt.Sprintf("%s %s", icon, name)
		if i == m.cursor {
			sb.WriteString(lipgloss.NewStyle().
				Background(styles.ColorSelected).
				Foreground(lipgloss.Color("#FFFFFF")).
				Width(width - 4).
				Render("▶ " + line))
		} else {
			sb.WriteString(lipgloss.NewStyle().Width(width - 4).Render("  " + line))
		}
		sb.WriteByte('\n')
	}

	return styles.PanelBorder(true).Width(width - 2).Render(sb.String())
}

func (m Model) renderRight(width int) string {
	title := styles.TitleBar("Preview", false)
	var preview string
	if len(m.entries) > 0 && m.cursor < len(m.entries) {
		e := m.entries[m.cursor]
		if !e.isDir {
			preview = readPreview(e.path, width-4, m.height-6)
		}
	}
	if preview == "" {
		preview = styles.Muted.Render("(no preview)")
	}
	return styles.PanelBorder(false).Width(width - 2).Render(title + "\n" + preview)
}

// cd navigates to a directory.
func (m *Model) cd(dir string) {
	m.dir = dir
	m.cursor = 0
	m.entries = nil
	m.err = ""

	infos, err := os.ReadDir(dir)
	if err != nil {
		m.err = err.Error()
		return
	}
	// Directories first, then files.
	for _, info := range infos {
		if strings.HasPrefix(info.Name(), ".") {
			continue // skip hidden
		}
		if info.IsDir() {
			m.entries = append(m.entries, entry{
				name:  info.Name(),
				isDir: true,
				path:  filepath.Join(dir, info.Name()),
			})
		}
	}
	for _, info := range infos {
		if strings.HasPrefix(info.Name(), ".") || info.IsDir() {
			continue
		}
		m.entries = append(m.entries, entry{
			name:  info.Name(),
			isDir: false,
			path:  filepath.Join(dir, info.Name()),
		})
	}
	// Add parent entry at top.
	if parent := filepath.Dir(dir); parent != dir {
		m.entries = append([]entry{{name: "..", isDir: true, path: parent}}, m.entries...)
	}
}

// readPreview returns the first N lines / bytes of a file for preview.
func readPreview(path string, width, maxLines int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return styles.Error.Render("cannot read: " + err.Error())
	}

	// Binary file: show hex.
	isBinary := false
	for _, b := range data {
		if b == 0 {
			isBinary = true
			break
		}
	}
	if isBinary {
		var sb strings.Builder
		for i := 0; i < len(data) && i < maxLines*16; i += 16 {
			end := i + 16
			if end > len(data) {
				end = len(data)
			}
			sb.WriteString(fmt.Sprintf("%04X  ", i))
			for _, b := range data[i:end] {
				sb.WriteString(fmt.Sprintf("%02X ", b))
			}
			sb.WriteByte('\n')
		}
		return styles.Muted.Render(sb.String())
	}

	// Text file: show lines.
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	var sb strings.Builder
	for _, l := range lines {
		if len(l) > width {
			l = l[:width] + "…"
		}
		sb.WriteString(l + "\n")
	}
	return styles.Muted.Render(sb.String())
}
