package maven

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// VersionUpdate describes what SetDependencyVersion changed in the POM.
type VersionUpdate struct {
	Changed  bool
	Property string // set when a <properties> entry was updated instead of the dependency
}

// SetDependencyVersion pins artifact to version in pomPath using
// versions-maven-plugin, rewriting the POM in place. Dependencies whose version
// comes from a simple ${property} are updated through versions:set-property,
// because use-dep-version ignores them.
func SetDependencyVersion(pomPath string, artifact Artifact, version string) (VersionUpdate, error) {
	abs, err := filepath.Abs(pomPath)
	if err != nil {
		return VersionUpdate{}, err
	}
	before, err := os.ReadFile(abs)
	if err != nil {
		return VersionUpdate{}, err
	}

	declared := dependencyVersion(before, artifact)
	if declared.Found && declared.Resolved == version {
		return VersionUpdate{}, nil
	}
	if name, ok := simplePropertyRef(declared.Raw); ok && declared.Property == "" {
		return VersionUpdate{}, fmt.Errorf(
			"version for %s uses ${%s}, which is not defined in this POM; update the parent POM instead",
			artifact.Coordinates(), name)
	}

	args := []string{"-B", "-f", abs}
	update := VersionUpdate{}
	if declared.Property != "" {
		update.Property = declared.Property
		args = append(args, "versions:set-property",
			"-Dproperty="+declared.Property,
			"-DnewVersion="+version)
	} else {
		args = append(args, "versions:use-dep-version",
			"-Dincludes="+artifact.Coordinates(),
			"-DdepVersion="+version,
			"-DforceVersion=true")
	}

	cmd := exec.Command("mvn", args...)
	cmd.Dir = filepath.Dir(abs)
	output, err := cmd.CombinedOutput()
	if err != nil {
		detail := mavenErrorLine(string(output))
		if detail == "" {
			detail = err.Error()
		}
		return VersionUpdate{}, fmt.Errorf("mvn %s: %s", args[3], detail)
	}

	after, err := os.ReadFile(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	if got := dependencyVersion(after, artifact); !got.Found || got.Resolved != version {
		return VersionUpdate{}, fmt.Errorf(
			"mvn reported success but %s still does not use v%s; the version may be managed by a parent POM or profile",
			artifact.Coordinates(), version)
	}
	update.Changed = !bytes.Equal(before, after)
	return update, nil
}

type declaredVersion struct {
	Raw      string
	Resolved string
	Property string
	Found    bool
}

func dependencyVersion(data []byte, artifact Artifact) declaredVersion {
	var doc pomDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return declaredVersion{}
	}
	props := pomPropertyMap(doc)
	coords := artifact.Coordinates()

	var declared declaredVersion
	for _, dep := range doc.Dependencies {
		if dependencyCoordinates(dep, props) == coords {
			declared.Found = true
			declared.Raw = strings.TrimSpace(dep.Version)
			break
		}
	}
	if declared.Raw == "" {
		for _, dep := range doc.DependencyManagement.Dependencies {
			if dependencyCoordinates(dep, props) == coords {
				declared.Found = true
				declared.Raw = strings.TrimSpace(dep.Version)
				break
			}
		}
	}
	declared.Resolved = resolveProperties(declared.Raw, props)
	if name, ok := simplePropertyRef(declared.Raw); ok {
		if _, local := doc.Properties[name]; local {
			declared.Property = name
		}
	}
	return declared
}

func dependencyCoordinates(dep pomDependency, props map[string]string) string {
	group := resolveProperties(dep.GroupID, props)
	artifact := resolveProperties(dep.ArtifactID, props)
	if group == "" || artifact == "" {
		return ""
	}
	return group + ":" + artifact
}

func simplePropertyRef(value string) (string, bool) {
	if strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}") {
		name := value[2 : len(value)-1]
		if name != "" && !strings.ContainsAny(name, "${}") {
			return name, true
		}
	}
	return "", false
}

// mavenErrorLine picks the first [ERROR] line, which is usually the cause;
// Maven's last line is often just a link to the help page.
func mavenErrorLine(output string) string {
	var last string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		last = line
		if strings.Contains(line, "[ERROR]") {
			return line
		}
	}
	return last
}
