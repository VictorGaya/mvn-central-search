package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vgaya/mvn-central-search/internal/maven"
)

func TestSearchAndDetailFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/maven-metadata.xml") {
			_, _ = w.Write([]byte(`<metadata><versioning><latest>3.0</latest><release>3.0</release>` +
				`<versions><version>2.0</version><version>3.0</version></versions>` +
				`</versioning></metadata>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responseHeader":{"status":0},"response":{"numFound":2,"docs":[` +
			`{"g":"com.example","a":"older","latestVersion":"1.0","p":"jar","versionCount":1,"timestamp":500},` +
			`{"g":"com.example","a":"widget","latestVersion":"2.0","p":"jar","versionCount":2,"timestamp":1000}]}}`))
	}))
	defer server.Close()

	client := &maven.Client{BaseURL: server.URL, RepositoryURL: server.URL, HTTP: server.Client()}
	m := New(client, "widget")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.view != viewLoading {
		t.Fatalf("view after Enter = %v, want loading", m.view)
	}
	deliver(t, cmd, &m)
	if m.view != viewResults || len(m.artifacts) != 2 {
		t.Fatalf("view = %v, artifacts = %d", m.view, len(m.artifacts))
	}
	if got := m.artifacts[0].Coordinates(); got != "com.example:widget" {
		t.Fatalf("first result = %q, want newest widget", got)
	}
	if got := m.artifacts[0].LatestVersion; got != "3.0" {
		t.Errorf("result latest = %q, want 3.0 from metadata", got)
	}

	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.view != viewDetailLoading {
		t.Fatalf("view after selecting = %v, want detail loading", m.view)
	}
	deliver(t, cmd, &m)
	if m.view != viewDetail || len(m.versions) != 2 {
		t.Fatalf("view = %v, versions = %d", m.view, len(m.versions))
	}
	if got := m.selectedVersion(); got != "3.0" {
		t.Errorf("selected version = %q, want 3.0 from metadata", got)
	}
	if got := m.selected.LatestVersion; got != "3.0" {
		t.Errorf("detail latest = %q, want 3.0 from metadata", got)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.snippetTab != 1 {
		t.Errorf("tab = %d, want 1", m.snippetTab)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.view != viewResults {
		t.Errorf("view after Esc = %v, want results", m.view)
	}
}

func TestOpenPomPicker(t *testing.T) {
	m := New(&maven.Client{}, "")
	m.width, m.height = 100, 40

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	m = updated.(Model)
	if m.view != viewPomPicker {
		t.Fatalf("view = %v, want POM picker", m.view)
	}
	if cmd == nil {
		t.Fatal("POM picker should start loading its directory")
	}
	if !strings.Contains(m.View(), "Open a Maven POM") {
		t.Fatalf("picker view missing title: %s", m.View())
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.view != viewSearch {
		t.Fatalf("view after Esc = %v, want search", m.view)
	}
}

func TestPomDependenciesFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/maven-metadata.xml") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`<metadata><versioning><latest>33.0.0-jre</latest>` +
			`<versions><version>32.0.0-jre</version><version>33.0.0-jre</version></versions>` +
			`</versioning></metadata>`))
	}))
	defer server.Close()

	pomPath := filepath.Join(t.TempDir(), "pom.xml")
	pom := `<project><groupId>com.example</groupId><artifactId>app</artifactId><version>1.0</version>` +
		`<dependencies><dependency><groupId>com.google.guava</groupId>` +
		`<artifactId>guava</artifactId><version>33.0.0-jre</version></dependency></dependencies></project>`
	if err := os.WriteFile(pomPath, []byte(pom), 0o600); err != nil {
		t.Fatal(err)
	}

	client := &maven.Client{RepositoryURL: server.URL, HTTP: server.Client()}
	m := New(client, "")
	m.width, m.height = 100, 40
	deliver(t, m.loadPom(pomPath), &m)

	if m.view != viewResults || !m.fromPom || len(m.artifacts) != 1 {
		t.Fatalf("view = %v, fromPom = %v, dependencies = %d", m.view, m.fromPom, len(m.artifacts))
	}
	if got := m.artifacts[0].Coordinates(); got != "com.google.guava:guava" {
		t.Fatalf("dependency = %q", got)
	}
	if view := m.View(); !strings.Contains(view, "Dependencies from") || !strings.Contains(view, "v33.0.0-jre") {
		t.Fatalf("POM list missing dependency details: %s", view)
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	deliver(t, cmd, &m)
	if m.view != viewDetail || m.selected.Coordinates() != "com.google.guava:guava" {
		t.Fatalf("view = %v, selected = %q", m.view, m.selected.Coordinates())
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.view != viewResults || !m.fromPom {
		t.Fatalf("view after detail Esc = %v, fromPom = %v", m.view, m.fromPom)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.view != viewSearch || m.fromPom {
		t.Fatalf("view after list Esc = %v, fromPom = %v", m.view, m.fromPom)
	}
}

func TestNewWithPOMOpensDependenciesOnStartup(t *testing.T) {
	pomPath := filepath.Join(t.TempDir(), "pom.xml")
	pom := `<project><groupId>com.example</groupId><artifactId>app</artifactId><version>1.0</version>` +
		`<dependencies><dependency><groupId>com.google.guava</groupId>` +
		`<artifactId>guava</artifactId><version>33.0.0-jre</version></dependency></dependencies></project>`
	if err := os.WriteFile(pomPath, []byte(pom), 0o600); err != nil {
		t.Fatal(err)
	}

	m := NewWithPOM(&maven.Client{}, "", pomPath)
	m.width, m.height = 100, 40
	deliver(t, m.Init(), &m)

	if m.view != viewResults || !m.fromPom || len(m.artifacts) != 1 {
		t.Fatalf("view = %v, fromPom = %v, dependencies = %d", m.view, m.fromPom, len(m.artifacts))
	}
	if got := m.artifacts[0].Coordinates(); got != "com.google.guava:guava" {
		t.Fatalf("dependency = %q", got)
	}
}

func TestCtrlAAppliesSelectedVersionToPom(t *testing.T) {
	m := New(&maven.Client{}, "")
	m.width, m.height = 100, 40
	m.view = viewDetail
	m.fromPom = true
	m.pomPath = "/tmp/pom.xml"
	m.selected = maven.Artifact{GroupID: "com.google.guava", ArtifactID: "guava", LatestVersion: "32.0.0-jre"}
	m.artifacts = []maven.Artifact{m.selected}
	m.versions = []maven.Version{{Value: "32.0.0-jre"}, {Value: "33.0.0-jre"}}
	m.versionCursor = 1

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	m = updated.(Model)
	if !m.applying || cmd == nil {
		t.Fatalf("applying = %v, cmd = %v, want a pending Maven command", m.applying, cmd)
	}
	if !strings.Contains(m.View(), "Ctrl+A set in pom") {
		t.Fatalf("detail view missing shortcut hint: %s", m.View())
	}

	updated, _ = m.Update(pomUpdatedMsg{path: m.pomPath, artifact: m.selected, version: "33.0.0-jre", changed: true})
	m = updated.(Model)
	if m.applying {
		t.Error("applying should reset after Maven finishes")
	}
	if !strings.Contains(m.notice, "Set com.google.guava:guava to v33.0.0-jre") {
		t.Errorf("notice = %q", m.notice)
	}
	if got := m.artifacts[0].LatestVersion; got != "33.0.0-jre" {
		t.Errorf("list version = %q, want 33.0.0-jre", got)
	}
	if got := m.selected.LatestVersion; got != "33.0.0-jre" {
		t.Errorf("selected version = %q, want 33.0.0-jre", got)
	}
	if !strings.Contains(m.View(), "written to pom.xml") {
		t.Errorf("detail view missing applied marker: %s", m.View())
	}
}

func TestPomUpdatedNotices(t *testing.T) {
	m := New(&maven.Client{}, "")
	m.width, m.height = 100, 40
	m.fromPom = true
	m.pomPath = "/tmp/pom.xml"
	m.selected = maven.Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}

	updated, _ := m.Update(pomUpdatedMsg{
		path: m.pomPath, artifact: m.selected, version: "2.0.16", changed: true, property: "slf4j.version",
	})
	m = updated.(Model)
	if !strings.Contains(m.notice, "Set slf4j.version=v2.0.16") {
		t.Errorf("property notice = %q", m.notice)
	}

	updated, _ = m.Update(pomUpdatedMsg{
		path: m.pomPath, artifact: m.selected, version: "2.0.16",
	})
	m = updated.(Model)
	if !strings.Contains(m.notice, "already at v2.0.16") {
		t.Errorf("no-op notice = %q", m.notice)
	}
}

func TestCtrlAIgnoresDetailNotFromPom(t *testing.T) {
	m := New(&maven.Client{}, "")
	m.width, m.height = 100, 40
	m.view = viewDetail
	m.selected = maven.Artifact{GroupID: "com.google.guava", ArtifactID: "guava", LatestVersion: "32.0.0-jre"}
	m.versions = []maven.Version{{Value: "32.0.0-jre"}}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlA})
	m = updated.(Model)
	if cmd != nil || m.applying {
		t.Fatalf("cmd = %v, applying = %v, want no Maven run", cmd, m.applying)
	}
	if m.notice == "" {
		t.Error("expected a notice explaining that a POM must be open")
	}
}

func TestNewWithPOMMissingFileShowsError(t *testing.T) {
	m := NewWithPOM(&maven.Client{}, "", filepath.Join(t.TempDir(), "missing.xml"))
	m.width, m.height = 100, 40
	deliver(t, m.Init(), &m)

	if m.view != viewSearch || m.err == nil {
		t.Fatalf("view = %v, err = %v", m.view, m.err)
	}
	if !strings.Contains(m.View(), "Error:") {
		t.Fatalf("missing error in view: %s", m.View())
	}
}

func TestLandingViewShowsLogoAndSearchBar(t *testing.T) {
	m := New(&maven.Client{}, "")
	m.width, m.height = 100, 40
	view := m.View()
	if !strings.Contains(view, "██") || !strings.Contains(view, "mvn-central-search") {
		t.Fatalf("landing view missing logo: %s", view)
	}
	if !strings.Contains(view, "Search") || !strings.Contains(view, "guava") {
		t.Fatalf("landing view missing search bar: %s", view)
	}
}

func TestTypingWaitsForEnter(t *testing.T) {
	searchRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/maven-metadata.xml") {
			_, _ = w.Write([]byte(`<metadata><versioning><latest>1.0</latest>` +
				`<versions><version>1.0</version></versions></versioning></metadata>`))
			return
		}
		searchRequests++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"responseHeader":{"status":0},"response":{"numFound":1,"docs":[` +
			`{"g":"com.example","a":"guava","latestVersion":"1.0","p":"jar","versionCount":1,"timestamp":1000}]}}`))
	}))
	defer server.Close()

	client := &maven.Client{BaseURL: server.URL, RepositoryURL: server.URL, HTTP: server.Client()}
	m := New(client, "")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("guava")})
	m = updated.(Model)
	if m.view != viewSearch || searchRequests != 0 {
		t.Fatalf("typing started a search: view = %v, requests = %d", m.view, searchRequests)
	}
	if !strings.Contains(m.View(), "██") || !strings.Contains(m.View(), "guava") {
		t.Fatalf("search bar should stay centered while typing: %s", m.View())
	}

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	deliver(t, cmd, &m)
	if m.view != viewResults || m.query != "guava" || searchRequests != 1 {
		t.Fatalf("view = %v, query = %q, requests = %d", m.view, m.query, searchRequests)
	}
}

func TestTypingUpdatesInput(t *testing.T) {
	m := New(&maven.Client{}, "")
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("guava")})
	m = updated.(Model)
	if got := m.input.Value(); got != "guava" {
		t.Fatalf("input = %q, want guava", got)
	}
	if !strings.Contains(m.View(), "guava") {
		t.Fatalf("view does not show typed text: %s", m.View())
	}
}

func TestSearchErrorReturnsToInput(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusBadRequest)
	}))
	defer server.Close()

	client := &maven.Client{BaseURL: server.URL, RepositoryURL: server.URL, HTTP: server.Client()}
	m := New(client, "widget")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	deliver(t, cmd, &m)
	if m.view != viewSearch || m.err == nil {
		t.Fatalf("view = %v, err = %v", m.view, m.err)
	}
	if !m.input.Focused() {
		t.Error("input should be focused after an error")
	}
}

func deliver(t *testing.T, cmd tea.Cmd, m *Model) {
	t.Helper()
	if cmd != nil {
		deliverMsg(t, cmd(), m)
	}
}

func deliverMsg(t *testing.T, msg tea.Msg, m *Model) {
	t.Helper()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, part := range batch {
			deliverMsg(t, part(), m)
		}
		return
	}
	updated, cmd := m.Update(msg)
	*m = updated.(Model)
	if _, isTick := msg.(spinner.TickMsg); !isTick {
		deliver(t, cmd, m)
	}
}
