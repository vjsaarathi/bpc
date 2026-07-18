package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/vjsaarathi/bpc/cmd/bpc/tui"
)

var (
	schemaFlag   string
	dataFlag     string
	rowWidthFlag int
)

var rootCmd = &cobra.Command{
	Use:   "bpc",
	Short: "Binary Protocol Composer — schema visualiser and data editor",
	Long: `bpc lets you define binary protocol schemas in Lua and visually
inspect, navigate, and edit binary data files that conform to the schema.

Run without flags to launch the interactive file picker.`,
	RunE: run,
	SilenceUsage: true,
}

func init() {
	rootCmd.Flags().StringVarP(&schemaFlag,   "schema",    "s", "",  "Path to Lua schema file (.lua)")
	rootCmd.Flags().StringVarP(&dataFlag,     "data",      "d", "",  "Path to binary data file")
	rootCmd.Flags().IntVarP(&rowWidthFlag,    "row-width", "w", 32,  "Bits per row in the packet diagram")
}

func run(cmd *cobra.Command, _ []string) error {
	cfg := tui.Config{
		SchemaPath: schemaFlag,
		DataPath:   dataFlag,
		RowWidth:   rowWidthFlag,
	}

	m, err := tui.New(cfg)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
