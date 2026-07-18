// Package watcher wraps fsnotify to produce Bubble Tea messages whenever a
// watched file changes on disk.
package watcher

import (
	"github.com/charmbracelet/bubbletea"
	"github.com/fsnotify/fsnotify"
)

// SchemaReloadMsg is sent to the root model when the schema file changes.
type SchemaReloadMsg struct{}

// DataReloadMsg is sent to the root model when the data file changes.
type DataReloadMsg struct{}

// Watch starts watching path and returns a tea.Cmd that emits msg whenever a
// write/create event is received. The watcher runs until the program exits.
func Watch(path string, msgFn func() tea.Msg) tea.Cmd {
	return func() tea.Msg {
		w, err := fsnotify.NewWatcher()
		if err != nil {
			return nil
		}
		if err := w.Add(path); err != nil {
			w.Close()
			return nil
		}
		for {
			select {
			case event, ok := <-w.Events:
				if !ok {
					return nil
				}
				if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) {
					w.Close()
					return msgFn()
				}
			case _, ok := <-w.Errors:
				if !ok {
					return nil
				}
			}
		}
	}
}

// WatchSchema returns a tea.Cmd that emits SchemaReloadMsg on schema changes.
func WatchSchema(path string) tea.Cmd {
	return Watch(path, func() tea.Msg { return SchemaReloadMsg{} })
}
