package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vgaya/mvn-central-search/internal/maven"
	"github.com/vgaya/mvn-central-search/internal/ui"
)

func main() {
	query := flag.String("q", "", "initial search query")
	var buildPath string
	const fileHelp = "open a POM or Gradle build file and list its dependencies and plugins"
	flag.StringVar(&buildPath, "f", "", fileHelp)
	flag.StringVar(&buildPath, "file", "", fileHelp)
	flag.Parse()

	client := maven.NewClient()
	model := ui.New(client, *query)
	if buildPath != "" {
		model = ui.NewWithBuildFile(client, *query, buildPath)
	}

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mvn-central-search:", err)
		os.Exit(1)
	}
}
