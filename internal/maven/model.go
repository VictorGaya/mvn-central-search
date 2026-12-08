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
}

// Coordinates returns the group:artifact identifier.
func (a Artifact) Coordinates() string {
	return a.GroupID + ":" + a.ArtifactID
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
