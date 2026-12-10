package maven

import "html"

// SnippetKind selects a build tool's dependency syntax.
type SnippetKind int

const (
	MavenXML SnippetKind = iota
	Gradle
	SBT
	Ivy
)

// SnippetNames is the tab order in the detail view.
var SnippetNames = []string{"Maven", "Gradle", "SBT", "Ivy"}

// Snippet renders a dependency or plugin declaration for artifact at version.
func Snippet(kind SnippetKind, artifact Artifact, version string) string {
	g, a := artifact.GroupID, artifact.ArtifactID
	if artifact.Plugin {
		switch kind {
		case MavenXML:
			return "<plugin>\n" +
				"  <groupId>" + html.EscapeString(g) + "</groupId>\n" +
				"  <artifactId>" + html.EscapeString(a) + "</artifactId>\n" +
				"  <version>" + html.EscapeString(version) + "</version>\n" +
				"</plugin>"
		case Gradle:
			if artifact.PluginID != "" {
				return `id("` + artifact.PluginID + `") version "` + version + `"`
			}
		}
	}
	switch kind {
	case Gradle:
		return `implementation "` + g + ":" + a + ":" + version + `"`
	case SBT:
		return `libraryDependencies += "` + g + `" % "` + a + `" % "` + version + `"`
	case Ivy:
		return `<dependency org="` + html.EscapeString(g) + `" name="` + html.EscapeString(a) + `" rev="` + html.EscapeString(version) + `" />`
	default:
		return "<dependency>\n" +
			"  <groupId>" + html.EscapeString(g) + "</groupId>\n" +
			"  <artifactId>" + html.EscapeString(a) + "</artifactId>\n" +
			"  <version>" + html.EscapeString(version) + "</version>\n" +
			"</dependency>"
	}
}
