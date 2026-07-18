// Package tui implements the root Bubble Tea model that wires all panels
// together and manages application state transitions.
package tui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vjsaarathi/bpc"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/diagram"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/filepicker"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/hexpanel"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/inspector"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui/statusbar"
	"github.com/vjsaarathi/bpc/cmd/bpc/watcher"
	luabpc "github.com/vjsaarathi/bpc/lua"
)

// panel IDs for focus cycling.
type panel int

const (
	panelDiagram panel = iota
	panelInspector
	panelHex
	panelFilePicker
)

// AppMode drives which screen is rendered.
type AppMode int

const (
	ModePicker   AppMode = iota // no schema yet
	ModeSchema                  // schema only
	ModeData                    // schema + data
)

// Config carries start-up parameters from the CLI.
type Config struct {
	SchemaPath string
	DataPath   string
	RowWidth   int // bits per row in the packet diagram
}

// Model is the root Bubble Tea model.
type Model struct {
	config     Config
	mode       AppMode
	focused    panel
	showHex    bool
	width      int
	height     int

	// Loaded state.
	compiled   *luabpc.CompiledLayout
	resolved   *bpc.Layout
	dataBuf    []byte // mutable in-memory copy of the data file
	dataPath   string
	schemaPath string
	modified   bool

	// Sub-models.
	fp      filepicker.Model
	diag    diagram.Model
	insp    inspector.Model
	hex     hexpanel.Model
	status  statusbar.Model
}

// New creates the root model. If config has a schema path the file picker is
// skipped and the schema is loaded immediately.
func New(cfg Config) (Model, error) {
	m := Model{config: cfg}

	// Sensible defaults for before we know the terminal size.
	m.width = 120
	m.height = 40

	m.initPanels()
	
	if cfg.SchemaPath != "" {
		m.setFocus(panelDiagram)
		if err := m.loadSchema(cfg.SchemaPath); err != nil {
			return m, err
		}
		if cfg.DataPath != "" {
			if err := m.loadData(cfg.DataPath); err != nil {
				return m, err
			}
		}
	} else {
		m.mode = ModePicker
		m.setFocus(panelFilePicker)
	}
	return m, nil
}

func (m *Model) initPanels() {
	rw := m.config.RowWidth
	if rw == 0 {
		rw = 32
	}
	m.fp     = filepicker.New(mustCwd(), m.width, m.height)
	m.diag   = diagram.New(m.width, m.height/2, rw)
	m.insp   = inspector.New(m.width, 10)
	m.hex    = hexpanel.New(m.width/2, m.height/2)
	m.status = statusbar.New(m.width)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.EnterAltScreen}
	if m.schemaPath != "" {
		cmds = append(cmds, watcher.WatchSchema(m.schemaPath))
	}
	return tea.Batch(cmds...)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.relayout()

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab":
			if m.mode != ModePicker {
				m.cycleFocus(1)
			}
		case "shift+tab":
			if m.mode != ModePicker {
				m.cycleFocus(-1)
			}
		case "x":
			if m.mode == ModeData {
				m.showHex = !m.showHex
				m.relayout()
			}
		case "r":
			if m.dataPath != "" {
				if err := m.loadData(m.dataPath); err != nil {
					m.setError(err.Error())
				}
			}
		case "s":
			if m.modified {
				m.saveData()
			}
		}

	case inspector.FieldEditedMsg:
		if m.compiled != nil {
			totalBytes := (m.compiled.Layout.TotalBitLength() + 7) / 8
			if totalBytes < 1 {
				totalBytes = 1
			}
			if len(m.dataBuf) == 0 {
				m.dataBuf = make([]byte, totalBytes)
				m.hex.SetData(m.dataBuf)
				if m.mode == ModeSchema {
					m.mode = ModeData
				}
			}
			inspector.WriteField(msg.Field, m.dataBuf, msg.NewValue)
			m.modified = true
			m.status.SetModified(true)
			m.hex.SetData(m.dataBuf)
			m.rerenderInspector()
		}

	case watcher.SchemaReloadMsg:
		if m.schemaPath != "" {
			m.loadSchema(m.schemaPath) //nolint:errcheck
		}
		return m, watcher.WatchSchema(m.schemaPath) // re-arm watcher

	case filepicker.FileSelectedMsg:
		if msg.IsSchema {
			m.loadSchema(msg.Path) //nolint:errcheck
			return m, watcher.WatchSchema(msg.Path)
		}
		if msg.Path != "" {
			m.loadData(msg.Path) //nolint:errcheck
			m.setFocus(panelDiagram)
		} else if m.compiled != nil {
			m.mode = ModeSchema
			m.setFocus(panelDiagram)
			m.relayout()
		}
	}

	// Delegate to focused sub-model.
	return m.delegateUpdate(msg)
}

// delegateUpdate forwards the message to the focused panel's Update method.
func (m Model) delegateUpdate(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	if m.mode == ModePicker {
		m.fp, cmd = m.fp.Update(msg)
		return m, cmd
	}

	switch m.focused {
	case panelFilePicker:
		m.fp, cmd = m.fp.Update(msg)
	case panelDiagram:
		// Intercept 'e' — jump straight to the inspector's edit mode.
		if key, ok := msg.(tea.KeyMsg); ok && key.String() == "e" {
			if f := m.diag.SelectedField(); f != nil {
				meta := m.diag.SelectedMeta()
				m.insp.SetField(f, meta, m.dataBuf)
				m.setFocus(panelInspector)
				m.insp.EnterEdit()
				return m, cmd
			}
		}
		m.diag, cmd = m.diag.Update(msg)
		// Sync selection to inspector.
		if f := m.diag.SelectedField(); f != nil {
			meta := m.diag.SelectedMeta()
			m.insp.SetField(f, meta, m.dataBuf)
			m.hex.SetField(f)
		}
	case panelInspector:
		m.insp, cmd = m.insp.Update(msg)
	case panelHex:
		m.hex, cmd = m.hex.Update(msg)
	}

	return m, cmd
}

// View implements tea.Model.
func (m Model) View() string {
	switch m.mode {
	case ModePicker:
		return lipgloss.JoinVertical(lipgloss.Left,
			m.fp.View(),
			m.status.View(),
		)

	case ModeSchema:
		const inspH = 10
		diagH := m.height - inspH - m.status.Height() - 2
		m.diag.SetSize(m.width, diagH)
		return lipgloss.JoinVertical(lipgloss.Left,
			m.diag.View(),
			m.insp.View(),
			m.status.View(),
		)

	case ModeData:
		diagH := m.height - 12 - m.status.Height()
		if m.showHex {
			half := m.width / 2
			m.diag.SetSize(half, diagH)
			m.hex.SetSize(m.width-half, diagH)
			row := lipgloss.JoinHorizontal(lipgloss.Top, m.diag.View(), m.hex.View())
			return lipgloss.JoinVertical(lipgloss.Left,
				row,
				m.insp.View(),
				m.status.View(),
			)
		}
		m.diag.SetSize(m.width, diagH)
		return lipgloss.JoinVertical(lipgloss.Left,
			m.diag.View(),
			m.insp.View(),
			m.status.View(),
		)
	}
	return ""
}

// ── Internal helpers ──────────────────────────────────────────────────────────

func (m *Model) loadSchema(path string) error {
	cl, err := luabpc.EvalFile(path)
	if err != nil {
		m.diag.SetError(err.Error())
		return err
	}
	m.compiled = cl
	m.schemaPath = path
	m.diag.SetLayout(cl)
	m.status.SetSchema(path)
	m.status.SetTotalBits(cl.Layout.TotalBitLength())
	if m.mode == ModePicker {
		m.mode = ModeSchema
	}
	// Re-resolve if data is loaded.
	if len(m.dataBuf) > 0 {
		m.resolve()
	}
	m.relayout()
	return nil
}

func (m *Model) loadData(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read data: %w", err)
	}
	m.dataBuf = bytes.Clone(data)
	m.dataPath = path
	m.modified = false
	m.status.SetData(path)
	m.status.SetModified(false)
	m.hex.SetData(m.dataBuf)
	m.mode = ModeData
	m.resolve()
	m.relayout()
	return nil
}

func (m *Model) resolve() {
	if m.compiled == nil || len(m.dataBuf) == 0 {
		return
	}
	resolved, err := m.compiled.Layout.Resolve(m.dataBuf)
	if err != nil {
		m.diag.SetError("resolve: " + err.Error())
		return
	}
	m.resolved = resolved
	m.status.SetTotalBits(resolved.TotalBitLength())
}

func (m *Model) saveData() {
	if len(m.dataBuf) == 0 || m.dataPath == "" {
		return
	}
	dir := filepath.Dir(m.dataPath)
	base := filepath.Base(m.dataPath)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	outPath := filepath.Join(dir, stem+"_edited"+ext)
	if err := os.WriteFile(outPath, m.dataBuf, 0644); err != nil {
		m.setError("save: " + err.Error())
		return
	}
	m.modified = false
	m.status.SetModified(false)
}

func (m *Model) setError(msg string) {
	m.diag.SetError(msg)
}

func (m *Model) rerenderInspector() {
	if f := m.diag.SelectedField(); f != nil {
		meta := m.diag.SelectedMeta()
		m.insp.SetField(f, meta, m.dataBuf)
	}
}

func (m *Model) cycleFocus(dir int) {
	panels := []panel{panelDiagram, panelInspector}
	if m.showHex {
		panels = []panel{panelDiagram, panelHex, panelInspector}
	}
	for i, p := range panels {
		if p == m.focused {
			next := (i + dir + len(panels)) % len(panels)
			m.setFocus(panels[next])
			return
		}
	}
	m.setFocus(panelDiagram)
}

func (m *Model) setFocus(p panel) {
	m.focused = p
	diagFocused := p == panelDiagram
	inspFocused := p == panelInspector
	hexFocused  := p == panelHex
	m.diag.SetFocused(diagFocused)
	m.insp.SetFocused(inspFocused)
	m.hex.SetFocused(hexFocused)
}

func (m *Model) relayout() {
	m.status.SetWidth(m.width)
	// Sizes are computed dynamically in View().
}

func mustCwd() string {
	cwd, _ := os.Getwd()
	if cwd == "" {
		cwd = "."
	}
	return cwd
}
