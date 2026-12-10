package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/VictorGaya/mvn-central-search/internal/maven"
	"github.com/VictorGaya/mvn-central-search/internal/ui"
)

var version = "dev"

func main() {
	var query string
	var buildPath string
	var showVersion bool
	var showHelp bool

	flag.StringVar(&query, "q", "", "initial search query")
	flag.StringVar(&query, "query", "", "initial search query")
	flag.StringVar(&buildPath, "f", "", "open a POM or Gradle build file and list its dependencies and plugins")
	flag.StringVar(&buildPath, "file", "", "open a POM or Gradle build file and list its dependencies and plugins")
	flag.BoolVar(&showVersion, "v", false, "print version and exit")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.BoolVar(&showHelp, "h", false, "show this help and exit")
	flag.BoolVar(&showHelp, "help", false, "show this help and exit")

	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: mvn-central-search [options]")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "A terminal UI for browsing Maven artifacts.")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Options:")
		fmt.Fprintln(out, "  -q, --query <query>   initial search query")
		fmt.Fprintln(out, "  -f, --file <path>     open a POM or Gradle build file and list its dependencies and plugins")
		fmt.Fprintln(out, "  -h, --help            show this help and exit")
		fmt.Fprintln(out, "  -v, --version         print version and exit")
	}

	flag.Parse()

	if showHelp {
		flag.Usage()
		return
	}

	if showVersion {
		fmt.Println("mvn-central-search " + version)
		return
	}

	client := maven.NewClient()
	model := ui.New(client, query)
	if buildPath != "" {
		model = ui.NewWithBuildFile(client, query, buildPath)
	}

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mvn-central-search:", err)
		os.Exit(1)
	}
}
