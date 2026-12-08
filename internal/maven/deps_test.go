package maven

import "testing"

func TestSnippet(t *testing.T) {
	artifact := Artifact{GroupID: "org.example", ArtifactID: "wid&get"}
	tests := []struct {
		kind SnippetKind
		want string
	}{
		{MavenXML, "<dependency>\n  <groupId>org.example</groupId>\n  <artifactId>wid&amp;get</artifactId>\n  <version>1.0</version>\n</dependency>"},
		{Gradle, `implementation "org.example:wid&get:1.0"`},
		{SBT, `libraryDependencies += "org.example" % "wid&get" % "1.0"`},
		{Ivy, `<dependency org="org.example" name="wid&amp;get" rev="1.0" />`},
	}
	for _, tt := range tests {
		if got := Snippet(tt.kind, artifact, "1.0"); got != tt.want {
			t.Errorf("kind %d:\n got %q\nwant %q", tt.kind, got, tt.want)
		}
	}
}
