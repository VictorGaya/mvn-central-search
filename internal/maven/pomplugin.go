package maven

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	pomPluginBlockRE     = regexp.MustCompile(`(?s)<plugin\b[^>]*>.*?</plugin>`)
	pomPluginGroupTag    = regexp.MustCompile(`(?s)<groupId\b[^>]*>(.*?)</groupId>`)
	pomPluginArtifactTag = regexp.MustCompile(`(?s)<artifactId\b[^>]*>(.*?)</artifactId>`)
	pomPluginVersionTag  = regexp.MustCompile(`(?s)<version\b[^>]*>(.*?)</version>`)
	pomPropertiesBlockRE = regexp.MustCompile(`(?s)<properties\b[^>]*>.*?</properties>`)
)

// SetPOMPluginVersion pins a Maven plugin to version in pomPath. The
// versions-maven-plugin has no goal for setting one plugin to a specific
// version, so the plugin section is rewritten directly.
func SetPOMPluginVersion(pomPath string, artifact Artifact, version string) (VersionUpdate, error) {
	abs, err := filepath.Abs(pomPath)
	if err != nil {
		return VersionUpdate{}, err
	}
	before, err := os.ReadFile(abs)
	if err != nil {
		return VersionUpdate{}, err
	}

	declared := pomPluginVersion(before, artifact)
	if !declared.Found {
		return VersionUpdate{}, fmt.Errorf("plugin %s was not found in %s", artifact.Coordinates(), filepath.Base(abs))
	}
	if declared.Resolved == version {
		return VersionUpdate{}, nil
	}
	if name, ok := simplePropertyRef(declared.Raw); ok && declared.Property == "" {
		return VersionUpdate{}, fmt.Errorf(
			"version for plugin %s uses ${%s}, which is not defined in this POM; update the parent POM instead",
			artifact.Coordinates(), name)
	}

	var doc pomDocument
	if err := xml.Unmarshal(before, &doc); err != nil {
		return VersionUpdate{}, err
	}
	edited, err := updatePOMPluginText(string(before), pomPropertyMap(doc), artifact, declared.Raw, declared.Property, version)
	if err != nil {
		return VersionUpdate{}, err
	}
	after := []byte(edited)
	if got := pomPluginVersion(after, artifact); !got.Found || got.Resolved != version {
		return VersionUpdate{}, fmt.Errorf(
			"rewrote %s but could not verify plugin %s at v%s; the version may be managed by a parent POM or profile",
			filepath.Base(abs), artifact.Coordinates(), version)
	}

	info, err := os.Stat(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	if err := os.WriteFile(abs, after, info.Mode().Perm()); err != nil {
		return VersionUpdate{}, err
	}
	return VersionUpdate{Changed: true, Property: declared.Property}, nil
}

func pomPluginVersion(data []byte, artifact Artifact) declaredVersion {
	var doc pomDocument
	if err := xml.Unmarshal(data, &doc); err != nil {
		return declaredVersion{}
	}
	props := pomPropertyMap(doc)
	coords := artifact.Coordinates()

	managed := map[string]declaredVersion{}
	for _, plugin := range doc.Build.PluginManagement.Plugins {
		key := pomPluginCoordinates(plugin, props)
		if key == "" {
			continue
		}
		raw := strings.TrimSpace(plugin.Version)
		managed[key] = declaredVersion{
			Raw:      raw,
			Resolved: resolveProperties(raw, props),
			Found:    true,
		}
	}

	var declared declaredVersion
	for _, plugin := range doc.Build.Plugins {
		if pomPluginCoordinates(plugin, props) != coords {
			continue
		}
		raw := strings.TrimSpace(plugin.Version)
		resolved := resolveProperties(raw, props)
		if resolved == "" {
			if managedVersion, ok := managed[coords]; ok {
				raw, resolved = managedVersion.Raw, managedVersion.Resolved
			}
		}
		declared = declaredVersion{Raw: raw, Resolved: resolved, Found: true}
		break
	}
	if !declared.Found {
		if managedVersion, ok := managed[coords]; ok {
			declared = managedVersion
		}
	}
	if name, ok := simplePropertyRef(declared.Raw); ok {
		if _, local := doc.Properties[name]; local {
			declared.Property = name
		}
	}
	return declared
}

func updatePOMPluginText(text string, props map[string]string, artifact Artifact, rawVersion, property, version string) (string, error) {
	if property != "" {
		updated, ok := replacePOMProperty(text, property, version)
		if !ok {
			return "", fmt.Errorf("property %s was not found in the POM", property)
		}
		return updated, nil
	}

	block, ok := findPOMPluginBlock(text, props, artifact, rawVersion)
	if !ok {
		return "", fmt.Errorf("plugin %s was not found in the POM", artifact.Coordinates())
	}
	if block.versionStart >= 0 {
		return text[:block.versionStart] + version + text[block.versionEnd:], nil
	}
	insert := "\n      <version>" + version + "</version>"
	return text[:block.artifactEnd] + insert + text[block.artifactEnd:], nil
}

type pomPluginLocation struct {
	versionStart int
	versionEnd   int
	artifactEnd  int
	rawVersion   string
}

func findPOMPluginBlock(text string, props map[string]string, artifact Artifact, preferredRaw string) (pomPluginLocation, bool) {
	var matches []pomPluginLocation
	for _, bounds := range pomPluginBlockRE.FindAllStringIndex(text, -1) {
		blockStart, blockEnd := bounds[0], bounds[1]
		block := text[blockStart:blockEnd]

		// A version inside <configuration>, <executions>, or a plugin-level
		// <dependencies> block belongs to configuration, not to the plugin.
		headEnd := len(block)
		for _, marker := range []string{"<configuration", "<executions", "<dependencies"} {
			if i := strings.Index(block, marker); i >= 0 && i < headEnd {
				headEnd = i
			}
		}
		head := block[:headEnd]

		groupRaw, _, _, _, _ := pomTagMatch(pomPluginGroupTag, head)
		group := resolveProperties(groupRaw, props)
		if group == "" {
			group = "org.apache.maven.plugins"
		}
		artifactRaw, _, _, artifactEnd, ok := pomTagMatch(pomPluginArtifactTag, head)
		if !ok || resolveProperties(artifactRaw, props) != artifact.ArtifactID || group != artifact.GroupID {
			continue
		}

		location := pomPluginLocation{versionStart: -1, versionEnd: -1, artifactEnd: blockStart + artifactEnd}
		if versionRaw, start, end, _, ok := pomTagMatch(pomPluginVersionTag, head); ok {
			location.rawVersion = strings.TrimSpace(versionRaw)
			location.versionStart = blockStart + start
			location.versionEnd = blockStart + end
		}
		matches = append(matches, location)
	}
	if len(matches) == 0 {
		return pomPluginLocation{}, false
	}
	for _, match := range matches {
		if match.versionStart >= 0 && match.rawVersion == preferredRaw {
			return match, true
		}
	}
	for _, match := range matches {
		if match.versionStart >= 0 {
			return match, true
		}
	}
	return matches[0], true
}

// pomTagMatch returns the first tag's inner value and byte bounds. The inner
// bounds cover the value only; tagEnd covers the closing tag as well.
func pomTagMatch(tag *regexp.Regexp, text string) (value string, innerStart, innerEnd, tagEnd int, ok bool) {
	loc := tag.FindStringSubmatchIndex(text)
	if loc == nil {
		return "", 0, 0, 0, false
	}
	return text[loc[2]:loc[3]], loc[2], loc[3], loc[1], true
}

func replacePOMProperty(text, name, version string) (string, bool) {
	bounds := pomPropertiesBlockRE.FindStringIndex(text)
	if bounds == nil {
		return text, false
	}
	block := text[bounds[0]:bounds[1]]
	tag := regexp.MustCompile(`(?s)(<` + regexp.QuoteMeta(name) + `\b[^>]*>)(.*?)(</` + regexp.QuoteMeta(name) + `>)`)
	loc := tag.FindStringSubmatchIndex(block)
	if loc == nil {
		return text, false
	}
	replaced := block[:loc[4]] + version + block[loc[5]:]
	return text[:bounds[0]] + replaced + text[bounds[1]:], true
}
