package maven

import (
	"encoding/xml"
	"fmt"
	"os"
	"strings"
)

// ParsePOMFile reads a Maven POM and returns its direct dependencies.
func ParsePOMFile(path string) ([]Artifact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParsePOM(data)
}

// ParsePOM returns the direct dependencies declared in a Maven POM.
func ParsePOM(data []byte) ([]Artifact, error) {
	var doc pomDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("decode pom: %w", err)
	}

	properties := pomPropertyMap(doc)
	resolve := func(value string) string { return resolveProperties(value, properties) }

	managed := map[string]string{}
	for _, dep := range doc.DependencyManagement.Dependencies {
		groupID, artifactID := resolve(dep.GroupID), resolve(dep.ArtifactID)
		if groupID != "" && artifactID != "" {
			managed[groupID+":"+artifactID] = resolve(dep.Version)
		}
	}

	seen := map[string]bool{}
	artifacts := make([]Artifact, 0, len(doc.Dependencies))
	for _, dep := range doc.Dependencies {
		groupID, artifactID := resolve(dep.GroupID), resolve(dep.ArtifactID)
		if groupID == "" || artifactID == "" {
			continue
		}
		depVersion := resolve(dep.Version)
		if depVersion == "" {
			depVersion = managed[groupID+":"+artifactID]
		}
		key := groupID + ":" + artifactID + ":" + depVersion
		if seen[key] {
			continue
		}
		seen[key] = true
		packaging := resolve(dep.Type)
		if packaging == "" {
			packaging = "jar"
		}
		artifacts = append(artifacts, Artifact{
			GroupID:       groupID,
			ArtifactID:    artifactID,
			LatestVersion: depVersion,
			Packaging:     packaging,
			Repository:    "pom",
		})
	}
	return artifacts, nil
}

type pomDocument struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Parent     struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
		Version    string `xml:"version"`
	} `xml:"parent"`
	Properties           pomProperties   `xml:"properties"`
	Dependencies         []pomDependency `xml:"dependencies>dependency"`
	DependencyManagement struct {
		Dependencies []pomDependency `xml:"dependencies>dependency"`
	} `xml:"dependencyManagement"`
}

type pomDependency struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Type       string `xml:"type"`
}

type pomProperties map[string]string

func (p *pomProperties) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	*p = pomProperties{}
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch element := token.(type) {
		case xml.StartElement:
			var value string
			if err := decoder.DecodeElement(&value, &element); err != nil {
				return err
			}
			(*p)[element.Name.Local] = strings.TrimSpace(value)
		case xml.EndElement:
			if element.Name == start.Name {
				return nil
			}
		}
	}
}

func resolveProperties(value string, properties map[string]string) string {
	for range 10 {
		start := strings.Index(value, "${")
		if start < 0 {
			break
		}
		end := strings.Index(value[start+2:], "}")
		if end < 0 {
			break
		}
		end += start + 2
		replacement, ok := properties[value[start+2:end]]
		if !ok {
			break
		}
		value = value[:start] + replacement + value[end+1:]
	}
	return value
}

func pomPropertyMap(doc pomDocument) map[string]string {
	group := firstNonEmpty(doc.GroupID, doc.Parent.GroupID)
	version := firstNonEmpty(doc.Version, doc.Parent.Version)
	properties := map[string]string{}
	for key, value := range doc.Properties {
		properties[key] = value
	}
	properties["project.groupId"] = group
	properties["pom.groupId"] = group
	properties["project.artifactId"] = doc.ArtifactID
	properties["pom.artifactId"] = doc.ArtifactID
	properties["project.version"] = version
	properties["pom.version"] = version
	properties["project.parent.groupId"] = doc.Parent.GroupID
	properties["project.parent.artifactId"] = doc.Parent.ArtifactID
	properties["project.parent.version"] = doc.Parent.Version
	return properties
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
