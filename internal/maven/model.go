package maven

import "time"

// Artifact is a search hit from Maven Central.
type Artifact struct {
	GroupID       string
	ArtifactID    string
	LatestVersion string
	Packaging     string
	VersionCount  int
	Updated       time.Time
	Repository    string
	// Plugin marks an artifact declared as a build plugin rather than a
	// dependency. PluginID is set for Gradle plugins, whose natural name is the
	// plugin id rather than the marker coordinates.
	Plugin   bool
	PluginID string
}

// Coordinates returns the group:artifact identifier.
func (a Artifact) Coordinates() string {
	return a.GroupID + ":" + a.ArtifactID
}

// Label returns the name to display for the artifact.
func (a Artifact) Label() string {
	if a.PluginID != "" {
		return a.PluginID
	}
	return a.Coordinates()
}

// Version is one published release of an artifact.
type Version struct {
	Value string
}

// Metadata is the authoritative version list from maven-metadata.xml.
type Metadata struct {
	Latest   string
	Release  string
	Versions []string // newest first
}

// SearchResult is one page of search hits.
type SearchResult struct {
	Artifacts []Artifact
	Total     int
	Start     int
}
