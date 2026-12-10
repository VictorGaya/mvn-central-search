package maven

import (
	"fmt"
	"path/filepath"
	"strings"
)

// IsGradleFile reports whether path names a Gradle build script.
func IsGradleFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(base, ".gradle") || strings.HasSuffix(base, ".kts")
}

// ParseBuildFile returns the direct dependencies and plugins declared in a
// Maven POM or a Gradle build file, choosing the parser from the file name.
func ParseBuildFile(path string) ([]Artifact, error) {
	if IsGradleFile(path) {
		return ParseGradleFile(path)
	}
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(base, ".xml") || strings.HasSuffix(base, ".pom") {
		return ParsePOMFile(path)
	}
	return nil, fmt.Errorf("unsupported build file %q: use pom.xml, build.gradle, or build.gradle.kts", filepath.Base(path))
}

// SetBuildFileDependencyVersion updates a dependency's or plugin's version in a
// Maven POM or a Gradle build file, choosing the implementation from the file
// name.
func SetBuildFileDependencyVersion(path string, artifact Artifact, version string) (VersionUpdate, error) {
	if IsGradleFile(path) {
		if artifact.Plugin {
			return SetGradlePluginVersion(path, artifact, version)
		}
		return SetGradleDependencyVersion(path, artifact, version)
	}
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(base, ".xml") || strings.HasSuffix(base, ".pom") {
		if artifact.Plugin {
			return SetPOMPluginVersion(path, artifact, version)
		}
		return SetDependencyVersion(path, artifact, version)
	}
	return VersionUpdate{}, fmt.Errorf("unsupported build file %q: use pom.xml, build.gradle, or build.gradle.kts", filepath.Base(path))
}
