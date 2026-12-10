package ui

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/VictorGaya/mvn-central-search/internal/clipboard"
	"github.com/VictorGaya/mvn-central-search/internal/maven"
)

const pageSize = 20

type view int

const (
	viewSearch view = iota
	viewLoading
	viewResults
	viewDetailLoading
	viewDetail
	viewBuildFileSuggest
	viewBuildFilePicker
)

type searchResultMsg struct {
	result maven.SearchResult
	err    error
	query  string
	start  int
}

type versionsMsg struct {
	versions []maven.Version
	latest   string
	err      error
}

type latestMsg struct {
	index  int
	latest string
	query  string
	start  int
}

type buildFileMsg struct {
	path string
	deps []maven.Artifact
	err  error
}

type buildFileUpdatedMsg struct {
	path     string
	artifact maven.Artifact
	version  string
	changed  bool
	property string
	err      error
}

type copiedMsg struct{ err error }
type openedMsg struct{ err error }

// Model holds all TUI state.
type Model struct {
	client *maven.Client

	input  textinput.Model
	spin   spinner.Model
	picker filepicker.Model
	view   view

	width  int
	height int

	query        string
	start        int
	total        int
	artifacts    []maven.Artifact
	cursor       int
	fromFile     bool
	buildPath    string
	startupFile  string
	applying     bool
	applied      string
	suggestions  []string
	suggestPath  string
	suggestIndex int

	selected      maven.Artifact
	versions      []maven.Version
	versionCursor int
	snippetTab    int

	err    error
	notice string
}

// New builds the initial model.
func New(client *maven.Client, initialQuery string) Model {
	input := textinput.New()
	input.Placeholder = "guava, spring-boot-starter-web, ..."
	input.CharLimit = 120
	input.SetValue(initialQuery)
	input.Focus()

	spin := spinner.New()
	spin.Spinner = spinner.Dot

	picker := filepicker.New()
	picker.AllowedTypes = []string{".xml", ".pom", ".gradle", ".kts"}
	picker.AutoHeight = false
	if cwd, err := os.Getwd(); err == nil {
		picker.CurrentDirectory = cwd
	}

	return Model{client: client, input: input, spin: spin, picker: picker, view: viewSearch}
}

// NewWithBuildFile builds a model that opens buildPath and lists its dependencies on startup.
func NewWithBuildFile(client *maven.Client, initialQuery, buildPath string) Model {
	m := New(client, initialQuery)
	m.startupFile = buildPath
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	if m.startupFile != "" {
		return m.loadBuildFile(m.startupFile)
	}
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.Width = clamp(m.width-16, 20, 64)
		if m.view == viewBuildFilePicker {
			var cmd tea.Cmd
			m.picker, cmd = m.picker.Update(msg)
			return m, cmd
		}
		return m, nil

	case buildFileMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.fromFile = true
		m.buildPath = msg.path
		m.applied = ""
		m.query = ""
		m.start = 0
		m.total = len(msg.deps)
		m.artifacts = msg.deps
		m.cursor = 0
		m.view = viewResults
		if len(msg.deps) == 0 {
			m.notice = "No dependencies found in this build file"
		}
		return m, nil

	case buildFileUpdatedMsg:
		m.applying = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.applied = msg.version
		switch {
		case msg.property != "":
			m.notice = fmt.Sprintf("Set %s=v%s in %s", msg.property, msg.version, filepath.Base(msg.path))
		case msg.changed:
			m.notice = fmt.Sprintf("Set %s to v%s in %s", msg.artifact.Label(), msg.version, filepath.Base(msg.path))
		default:
			m.notice = fmt.Sprintf("%s is already at v%s", msg.artifact.Label(), msg.version)
		}
		for i := range m.artifacts {
			if m.artifacts[i].Coordinates() == msg.artifact.Coordinates() {
				m.artifacts[i].LatestVersion = msg.version
			}
		}
		if m.selected.Coordinates() == msg.artifact.Coordinates() {
			m.selected.LatestVersion = msg.version
		}
		return m, nil

	case searchResultMsg:
		if msg.query != strings.TrimSpace(m.input.Value()) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.view = viewSearch
			m.input.Focus()
			return m, nil
		}
		m.err = nil
		m.fromFile = false
		m.buildPath = ""
		m.applied = ""
		m.query = msg.query
		m.start = msg.start
		m.total = msg.result.Total
		m.artifacts = msg.result.Artifacts
		m.cursor = 0
		m.view = viewResults
		if len(m.artifacts) == 0 {
			m.notice = "No artifacts found"
			return m, nil
		}
		return m, m.refreshLatest()

	case latestMsg:
		// The Solr index lags behind the repository; prefer metadata.xml.
		if !m.fromFile && msg.query == m.query && msg.start == m.start && msg.latest != "" &&
			msg.index >= 0 && msg.index < len(m.artifacts) {
			m.artifacts[msg.index].LatestVersion = msg.latest
		}
		return m, nil

	case versionsMsg:
		if msg.err != nil {
			m.err = msg.err
			m.view = viewResults
			return m, nil
		}
		m.err = nil
		m.versions = msg.versions
		if msg.latest != "" {
			m.selected.LatestVersion = msg.latest
		}
		m.versionCursor = 0
		m.view = viewDetail
		return m, nil

	case copiedMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.notice = "Copied to clipboard"
		}
		return m, nil

	case openedMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.notice = "Opened in browser"
		}
		return m, nil

	case spinner.TickMsg:
		if m.view == viewLoading || m.view == viewDetailLoading {
			var cmd tea.Cmd
			m.spin, cmd = m.spin.Update(msg)
			return m, cmd
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.view == viewSearch {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if m.view == viewBuildFilePicker {
		var cmd tea.Cmd
		m.picker, cmd = m.picker.Update(msg)
		return m, cmd
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width == 0 {
		return "Starting mvn-central-search…"
	}

	var b strings.Builder
	switch m.view {
	case viewSearch:
		b.WriteString(m.landingView())
	case viewLoading, viewDetailLoading:
		b.WriteString(m.centeredSearchBar())
		b.WriteString("\n\n")
		b.WriteString(m.spin.View() + " " + mutedStyle.Render("Querying Maven Central…"))
	case viewResults:
		b.WriteString(m.centeredSearchBar())
		b.WriteString("\n\n")
		b.WriteString(m.resultsView())
	case viewDetail:
		b.WriteString(m.centeredSearchBar())
		b.WriteString("\n\n")
		b.WriteString(m.detailView())
	case viewBuildFileSuggest:
		b.WriteString(m.buildFileSuggestView())
	case viewBuildFilePicker:
		b.WriteString(m.buildFilePickerView())
	}

	if m.err != nil {
		b.WriteString("\n" + errorStyle.Render(ansi.Truncate("Error: "+m.err.Error(), max(1, m.width-2), "…")))
	}
	if m.notice != "" {
		b.WriteString("\n" + accentStyle.Render(m.notice))
	}
	return b.String()
}

func (m Model) landingView() string {
	art := logo()
	if lipgloss.Width(art) > m.width-2 {
		art = titleStyle.Render("mvn-central-search")
	}
	content := lipgloss.JoinVertical(lipgloss.Center,
		logoStyle.Render(art),
		"",
		titleStyle.Render("mvn-central-search")+" "+mutedStyle.Render("· Maven Central browser"),
		"",
		m.searchBarView(),
		"",
		mutedStyle.Render("Type to search · Enter to search · Ctrl+O open build file · Ctrl+C quit"),
	)
	return lipgloss.Place(m.width, max(1, m.height-4), lipgloss.Center, lipgloss.Center, content)
}

func (m Model) searchBarView() string {
	input := m.input
	input.Width = clamp(m.width-16, 20, 70)
	field := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("238")).
		Padding(0, 1).
		Render(input.View())
	return mutedStyle.Render("Search ") + accentStyle.Render("›") + " " + field
}

func (m Model) centeredSearchBar() string {
	return lipgloss.PlaceHorizontal(m.width, lipgloss.Center, m.searchBarView())
}

func (m Model) buildFileSuggestView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Build files found") + "\n")
	b.WriteString(mutedStyle.Render(ansi.Truncate(m.suggestPath, max(1, m.width-6), "…")) + "\n\n")
	capacity := clamp(m.height-12, 3, 10)
	start, end := visibleWindow(m.suggestIndex, len(m.suggestions), capacity)
	for i := start; i < end; i++ {
		marker, style := "  ", lipgloss.NewStyle()
		if i == m.suggestIndex {
			marker, style = "> ", selectedStyle
		}
		b.WriteString(marker + style.Render(filepath.Base(m.suggestions[i])) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(accentStyle.Render("<Enter>") + mutedStyle.Render(" confirm") + " · " +
		accentStyle.Render("<Esc>") + mutedStyle.Render(" cancel"))
	box := boxStyle.Padding(1, 2).Render(b.String())
	return lipgloss.Place(m.width, max(1, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m Model) buildFilePickerView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Open a POM or Gradle build file") + "\n")
	b.WriteString(mutedStyle.Render(ansi.Truncate(m.picker.CurrentDirectory, max(1, m.width-2), "…")) + "\n\n")
	b.WriteString(m.picker.View() + "\n")
	b.WriteString(mutedStyle.Render("Enter select · h/backspace up · Esc back · q quit"))
	return b.String()
}

func (m Model) resultsView() string {
	var b strings.Builder
	if m.fromFile {
		path := ansi.Truncate(m.buildPath, max(1, m.width-20), "…")
		b.WriteString(accentStyle.Render(fmt.Sprintf("Dependencies from %s (%d found)", path, m.total)))
	} else {
		b.WriteString(accentStyle.Render(fmt.Sprintf("Results for %q (%d found, newest first)", m.query, m.total)))
	}
	b.WriteString("\n\n")

	if len(m.artifacts) == 0 {
		b.WriteString(mutedStyle.Render("No dependencies found. Press Esc to go back."))
	} else {
		capacity := max(1, (m.height-10)/2)
		start, end := visibleWindow(m.cursor, len(m.artifacts), capacity)
		for i := start; i < end; i++ {
			a := m.artifacts[i]
			marker, nameStyle := "  ", lipgloss.NewStyle()
			if i == m.cursor {
				marker, nameStyle = "> ", selectedStyle
			}
			meta := fmt.Sprintf("%d versions  %s", a.VersionCount, a.Packaging)
			if m.fromFile {
				meta = a.Packaging
				if a.LatestVersion != "" {
					meta = "v" + a.LatestVersion + "  " + meta
				}
			} else {
				if a.LatestVersion != "" {
					meta = "v" + a.LatestVersion + "  " + meta
				}
				if !a.Updated.IsZero() {
					meta += "  updated " + a.Updated.Format("2006-01-02")
				}
			}
			b.WriteString(marker + nameStyle.Render(ansi.Truncate(a.Label(), max(1, m.width-4), "…")) + "\n")
			b.WriteString("  " + mutedStyle.Render(ansi.Truncate(meta, max(1, m.width-4), "…")) + "\n")
		}
	}

	if m.fromFile {
		b.WriteString("\n" + mutedStyle.Render("↑/↓ select · Enter details · Esc back · q quit"))
	} else {
		page := m.start/pageSize + 1
		pages := max(1, (m.total+pageSize-1)/pageSize)
		b.WriteString("\n" + mutedStyle.Render(fmt.Sprintf(
			"Page %d/%d · ↑/↓ select · Enter details · n/p page · Esc edit · q quit", page, pages)))
	}
	return b.String()
}

func (m Model) detailView() string {
	a := m.selected
	version := m.selectedVersion()

	var b strings.Builder
	b.WriteString(titleStyle.Render(a.Label()))
	b.WriteString(" " + accentStyle.Render("v"+version))
	if m.applied != "" && m.applied == version && m.buildPath != "" {
		b.WriteString(" " + mutedStyle.Render("✓ written to "+filepath.Base(m.buildPath)))
	}
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%d versions  %s", a.VersionCount, a.Packaging)) + "\n\n")

	tabs := make([]string, len(maven.SnippetNames))
	for i, name := range maven.SnippetNames {
		if i == m.snippetTab {
			tabs[i] = activeTabStyle.Render(name)
		} else {
			tabs[i] = inactiveTabStyle.Render(name)
		}
	}
	b.WriteString(strings.Join(tabs, " ") + "\n")
	b.WriteString(boxStyle.Width(clamp(m.width-2, 20, 100)).
		Render(maven.Snippet(maven.SnippetKind(m.snippetTab), a, version)) + "\n\n")

	b.WriteString(accentStyle.Render("Versions from maven-metadata.xml (newest first)") + "\n")
	if len(m.versions) == 0 {
		b.WriteString(mutedStyle.Render("  No version data available"))
	} else {
		capacity := max(1, m.height-14)
		start, end := visibleWindow(m.versionCursor, len(m.versions), capacity)
		for i := start; i < end; i++ {
			v := m.versions[i]
			marker, style := "  ", lipgloss.NewStyle()
			if i == m.versionCursor {
				marker, style = "> ", selectedStyle
			}
			label := "v" + v.Value
			b.WriteString(marker + style.Render(ansi.Truncate(label, max(1, m.width-4), "…")) + "\n")
		}
	}

	hint := "Tab snippet · ↑/↓ version · c copy · o open"
	if m.fromFile && m.buildPath != "" {
		hint += " · Ctrl+A set in build file"
	}
	b.WriteString("\n" + mutedStyle.Render(hint+" · Esc back · q quit"))
	return b.String()
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return *m, tea.Quit
	}
	m.notice = ""

	switch m.view {
	case viewSearch:
		if msg.String() == "ctrl+o" {
			return m.openBuildFilePicker()
		}
		if msg.String() == "enter" {
			return m.startSearch()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return *m, cmd

	case viewBuildFileSuggest:
		switch msg.String() {
		case "q":
			return *m, tea.Quit
		case "esc":
			return m.openDirectoryPicker()
		case "j", "down":
			if m.suggestIndex < len(m.suggestions)-1 {
				m.suggestIndex++
			}
		case "k", "up":
			if m.suggestIndex > 0 {
				m.suggestIndex--
			}
		case "enter":
			if len(m.suggestions) > 0 {
				return *m, m.loadBuildFile(m.suggestions[m.suggestIndex])
			}
		}
		return *m, nil

	case viewBuildFilePicker:
		switch msg.String() {
		case "q":
			return *m, tea.Quit
		case "esc":
			m.view = viewSearch
			m.err = nil
			return *m, m.input.Focus()
		}
		var cmd tea.Cmd
		m.picker, cmd = m.picker.Update(msg)
		if ok, path := m.picker.DidSelectFile(msg); ok {
			return *m, m.loadBuildFile(path)
		}
		return *m, cmd

	case viewResults:
		switch msg.String() {
		case "q":
			return *m, tea.Quit
		case "esc":
			m.fromFile = false
			m.buildPath = ""
			m.view = viewSearch
			return *m, m.input.Focus()
		case "j", "down":
			if m.cursor < len(m.artifacts)-1 {
				m.cursor++
			}
		case "k", "up":
			if m.cursor > 0 {
				m.cursor--
			}
		case "enter":
			if len(m.artifacts) > 0 {
				m.selected = m.artifacts[m.cursor]
				m.applied = ""
				m.err = nil
				m.view = viewDetailLoading
				return *m, tea.Batch(m.loadVersions(), m.spin.Tick)
			}
		case "n", "right", "pagedown":
			if !m.fromFile && m.start+pageSize < m.total {
				m.start += pageSize
				return m.loadPage()
			}
		case "p", "left", "pageup":
			if !m.fromFile && m.start >= pageSize {
				m.start -= pageSize
				return m.loadPage()
			}
		}

	case viewDetail:
		switch msg.String() {
		case "q":
			return *m, tea.Quit
		case "esc", "backspace":
			m.view = viewResults
		case "tab":
			m.snippetTab = (m.snippetTab + 1) % len(maven.SnippetNames)
		case "shift+tab":
			m.snippetTab = (m.snippetTab + len(maven.SnippetNames) - 1) % len(maven.SnippetNames)
		case "j", "down":
			if m.versionCursor < len(m.versions)-1 {
				m.versionCursor++
			}
		case "k", "up":
			if m.versionCursor > 0 {
				m.versionCursor--
			}
		case "c":
			return *m, copyCmd(maven.Snippet(maven.SnippetKind(m.snippetTab), m.selected, m.selectedVersion()))
		case "o":
			return *m, openCmd(artifactURL(m.selected, m.selectedVersion()))
		case "ctrl+a":
			if !m.fromFile || m.buildPath == "" {
				m.notice = "Open a POM or Gradle build file to apply versions"
				break
			}
			if m.applying {
				m.notice = "A version update is already running"
				break
			}
			version := m.selectedVersion()
			m.applying = true
			m.err = nil
			m.notice = fmt.Sprintf("Applying v%s to %s…", version, filepath.Base(m.buildPath))
			return *m, m.applyVersion(version)
		}
	}
	return *m, nil
}

func (m *Model) openBuildFilePicker() (tea.Model, tea.Cmd) {
	m.err = nil
	m.notice = ""

	dir := m.picker.CurrentDirectory
	if dir == "" {
		if cwd, err := os.Getwd(); err == nil {
			dir = cwd
		}
	}
	if dir != "" {
		if files := detectBuildFiles(dir); len(files) > 0 {
			m.view = viewBuildFileSuggest
			m.suggestions = files
			m.suggestPath = dir
			m.suggestIndex = 0
			return *m, nil
		}
	}
	return m.openDirectoryPicker()
}

func (m *Model) openDirectoryPicker() (tea.Model, tea.Cmd) {
	m.view = viewBuildFilePicker
	m.err = nil
	m.notice = ""
	m.picker.SetHeight(clamp(m.height-12, 5, 20))
	return *m, m.picker.Init()
}

// detectBuildFiles lists build files directly inside dir. It is deliberately
// shallow: multi-module builds are reached through the directory picker.
func detectBuildFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := strings.ToLower(entry.Name())
		if name == "pom.xml" || name == "build.gradle" || name == "build.gradle.kts" || strings.HasSuffix(name, ".pom") {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files
}

func (m *Model) loadBuildFile(path string) tea.Cmd {
	return func() tea.Msg {
		deps, err := maven.ParseBuildFile(path)
		return buildFileMsg{path: path, deps: deps, err: err}
	}
}

func (m *Model) applyVersion(version string) tea.Cmd {
	buildPath, artifact := m.buildPath, m.selected
	return func() tea.Msg {
		update, err := maven.SetBuildFileDependencyVersion(buildPath, artifact, version)
		return buildFileUpdatedMsg{
			path:     buildPath,
			artifact: artifact,
			version:  version,
			changed:  update.Changed,
			property: update.Property,
			err:      err,
		}
	}
}

func (m *Model) startSearch() (tea.Model, tea.Cmd) {
	query := strings.TrimSpace(m.input.Value())
	if query == "" {
		m.notice = "Enter a search term"
		return *m, nil
	}
	m.err = nil
	m.query = query
	m.start = 0
	m.view = viewLoading
	return *m, tea.Batch(m.doSearch(query, 0), m.spin.Tick)
}

func (m *Model) loadPage() (tea.Model, tea.Cmd) {
	m.err = nil
	m.view = viewLoading
	return *m, tea.Batch(m.doSearch(m.query, m.start), m.spin.Tick)
}

func (m *Model) doSearch(query string, start int) tea.Cmd {
	client := m.client
	return func() tea.Msg {
		result, err := client.Search(context.Background(), query, start, pageSize)
		return searchResultMsg{result: result, err: err, query: query, start: start}
	}
}

func (m *Model) loadVersions() tea.Cmd {
	client, artifact := m.client, m.selected
	return func() tea.Msg {
		meta, err := client.Metadata(context.Background(), artifact.GroupID, artifact.ArtifactID)
		versions := make([]maven.Version, 0, len(meta.Versions))
		for _, value := range meta.Versions {
			versions = append(versions, maven.Version{Value: value})
		}
		return versionsMsg{versions: versions, latest: meta.Latest, err: err}
	}
}

// refreshLatest corrects stale versions from the Solr search index.
func (m *Model) refreshLatest() tea.Cmd {
	client, query, start := m.client, m.query, m.start
	commands := make([]tea.Cmd, 0, len(m.artifacts))
	for i, artifact := range m.artifacts {
		commands = append(commands, func() tea.Msg {
			meta, err := client.Metadata(context.Background(), artifact.GroupID, artifact.ArtifactID)
			if err != nil {
				return nil
			}
			return latestMsg{index: i, latest: meta.Latest, query: query, start: start}
		})
	}
	return tea.Batch(commands...)
}

func (m Model) selectedVersion() string {
	if m.versionCursor >= 0 && m.versionCursor < len(m.versions) {
		return m.versions[m.versionCursor].Value
	}
	return m.selected.LatestVersion
}

func copyCmd(text string) tea.Cmd {
	return func() tea.Msg { return copiedMsg{err: clipboard.Copy(text)} }
}

func openCmd(target string) tea.Cmd {
	return func() tea.Msg { return openedMsg{err: clipboard.Open(target)} }
}

func artifactURL(a maven.Artifact, version string) string {
	if a.PluginID != "" {
		return "https://plugins.gradle.org/plugin/" + a.PluginID + "/" + url.PathEscape(version)
	}
	return "https://mvnrepository.com/artifact/" +
		url.PathEscape(a.GroupID) + "/" +
		url.PathEscape(a.ArtifactID) + "/" +
		url.PathEscape(version)
}

func visibleWindow(cursor, count, size int) (int, int) {
	if count == 0 || size < 1 {
		return 0, 0
	}
	start := cursor - size/2
	if start < 0 {
		start = 0
	}
	if start+size > count {
		start = count - size
		if start < 0 {
			start = 0
		}
	}
	return start, min(start+size, count)
}

func clamp(value, low, high int) int {
	return max(low, min(value, high))
}
