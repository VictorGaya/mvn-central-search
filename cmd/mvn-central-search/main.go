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
	var pomPath string
	flag.StringVar(&pomPath, "p", "", "open a Maven POM file and list its dependencies")
	flag.StringVar(&pomPath, "pom", "", "open a Maven POM file and list its dependencies")
	flag.Parse()

	client := maven.NewClient()
	model := ui.New(client, *query)
	if pomPath != "" {
		model = ui.NewWithPOM(client, *query, pomPath)
	}

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mvn-central-search:", err)
		os.Exit(1)
	}
}
