package maven

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	// A quoted coordinate string: 'group:artifact[:version[:classifier]][@ext]'.
	// It is matched anywhere on a line, then a context check rejects assignments
	// and comments.
	gradleQuotedCoordinate = regexp.MustCompile(`['"]([A-Za-z0-9_.\-]+):([A-Za-z0-9_.\-]+)(?::([^'":@]+))?(?::[^'"]+)?(?:@[^'"]+)?['"]`)
	// Map notation in Groovy (group: '...') or Kotlin (group = "...") form.
	// The version may be quoted or an unquoted variable reference.
	gradleMapDependency = regexp.MustCompile(`group[ \t]*[:=][ \t]*['"]([^'"]+)['"][ \t]*,[ \t]*name[ \t]*[:=][ \t]*['"]([^'"]+)['"][ \t]*,[ \t]*version[ \t]*[:=][ \t]*(?:['"]([^'"]+)['"]|([A-Za-z_]\w*))`)
	// String-valued variables: def/val/var, optional types, and ext.name forms.
	gradleVariable   = regexp.MustCompile(`(?m)^[ \t]*(?:(?:private|protected|public|internal|const)[ \t]+)*(?:def[ \t]+|val[ \t]+|var[ \t]+)?(?:ext\.)?([A-Za-z_]\w*)[ \t]*(?::[ \t]*[A-Za-z_][\w.<>?]*)?[ \t]*=[ \t]*['"]([^'"]+)['"]`)
	gradleExtra      = regexp.MustCompile(`(?m)^[ \t]*(?:ext|extra)[ \t]*\[[ \t]*['"]([A-Za-z_]\w*)['"][ \t]*\][ \t]*=[ \t]*['"]([^'"]+)['"]`)
	gradleValByExtra = regexp.MustCompile(`(?m)^[ \t]*(?:val|var)[ \t]+([A-Za-z_]\w*)[ \t]+by[ \t]+extra[ \t]*\([ \t]*['"]([^'"]+)['"][ \t]*\)`)
	// A plugin declaration: id 'x' version 'y', id("x") version "y", or
	// id 'x' version someVariable.
	gradlePlugin = regexp.MustCompile(`(?m)^[ \t]*id[ \t]*\(?[ \t]*['"]([^'"]+)['"][ \t]*\)?[ \t]+version[ \t]*\(?[ \t]*(?:['"]([^'"]+)['"]|([A-Za-z_]\w*))`)
	// Kotlin DSL shorthand: kotlin("jvm") version "1.9.22".
	gradleKotlinPlugin = regexp.MustCompile(`(?m)^[ \t]*kotlin[ \t]*\([ \t]*['"]([^'"]+)['"][ \t]*\)[ \t]+version[ \t]*\(?[ \t]*(?:['"]([^'"]+)['"]|([A-Za-z_]\w*))`)
)

type gradlePluginDeclaration struct {
	ID      string
	Version string
	// Variable is set when the version is an unquoted variable reference.
	Variable string
	// VersionStart and VersionEnd surround the raw version or variable name.
	VersionStart int
	VersionEnd   int
}

type gradleDeclaration struct {
	GroupID    string
	ArtifactID string
	Version    string
	// Variable is set when map notation names the version without quotes.
	Variable string
	// VersionStart and VersionEnd surround the raw version inside the string.
	// They are -1 for versionless string notation (group:artifact).
	VersionStart int
	VersionEnd   int
	// InsertAt is where ":version" is appended for versionless notation.
	InsertAt int
}

// ParseGradleFile reads a Gradle build file and returns its dependencies and
// versioned plugins.
func ParseGradleFile(path string) ([]Artifact, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseGradle(data), nil
}

// ParseGradle returns the direct dependencies and versioned plugins declared in
// a Gradle build file. Both Groovy and Kotlin DSL string and map notations are
// recognised; versions that reference a string variable defined in the same
// file are resolved.
func ParseGradle(data []byte) []Artifact {
	text := string(data)
	variables := gradleVariables(text)
	seen := map[string]bool{}
	var artifacts []Artifact

	// Plugins come from the plugins block, which usually appears first. Only
	// declarations with an explicit version are included: core plugins such as
	// id 'java' are not published as versioned artifacts.
	for _, decl := range gradlePluginDeclarations(text) {
		key := "plugin:" + decl.ID
		if seen[key] {
			continue
		}
		seen[key] = true
		artifacts = append(artifacts, Artifact{
			GroupID:       decl.ID,
			ArtifactID:    decl.ID + ".gradle.plugin",
			PluginID:      decl.ID,
			LatestVersion: resolveGradleVersion(decl.Version, variables),
			Packaging:     "plugin",
			Repository:    "gradle",
			Plugin:        true,
		})
	}

	for _, decl := range gradleDeclarations(text) {
		coords := decl.GroupID + ":" + decl.ArtifactID
		key := "dep:" + coords
		if seen[key] {
			continue
		}
		seen[key] = true
		artifacts = append(artifacts, Artifact{
			GroupID:       decl.GroupID,
			ArtifactID:    decl.ArtifactID,
			LatestVersion: resolveGradleVersion(decl.Version, variables),
			Packaging:     "jar",
			Repository:    "gradle",
		})
	}
	return artifacts
}

// SetGradlePluginVersion rewrites a plugins-block version in a Gradle build
// file. Literal versions are replaced in place; variable versions are updated
// at their definition.
func SetGradlePluginVersion(path string, artifact Artifact, version string) (VersionUpdate, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return VersionUpdate{}, err
	}
	before, err := os.ReadFile(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	text := string(before)
	id := artifact.PluginID
	if id == "" {
		id = artifact.GroupID
	}

	if gradlePluginAtVersion(text, id, version) {
		return VersionUpdate{}, nil
	}
	edited, property, changed, err := updateGradlePluginText(text, id, version)
	if err != nil {
		return VersionUpdate{}, err
	}
	if !changed {
		return VersionUpdate{}, fmt.Errorf("could not find plugin %s with a version in %s", id, filepath.Base(abs))
	}

	info, err := os.Stat(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	if err := os.WriteFile(abs, []byte(edited), info.Mode().Perm()); err != nil {
		return VersionUpdate{}, err
	}
	if !gradlePluginAtVersion(edited, id, version) {
		return VersionUpdate{}, fmt.Errorf(
			"rewrote %s but could not verify plugin %s at v%s; multiple declarations may disagree",
			filepath.Base(abs), id, version)
	}
	return VersionUpdate{Changed: true, Property: property}, nil
}

// SetGradleDependencyVersion rewrites artifact's version in a Gradle build
// file. Gradle has no equivalent of versions:use-dep-version, so the file is
// edited directly: literal versions in place, and version variables at their
// definition.
func SetGradleDependencyVersion(path string, artifact Artifact, version string) (VersionUpdate, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return VersionUpdate{}, err
	}
	before, err := os.ReadFile(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	text := string(before)

	if gradleAlreadyAtVersion(text, artifact, version) {
		return VersionUpdate{}, nil
	}
	edited, property, changed, err := updateGradleText(text, artifact, version)
	if err != nil {
		return VersionUpdate{}, err
	}
	if !changed {
		return VersionUpdate{}, fmt.Errorf("could not find %s with a version in %s", artifact.Coordinates(), filepath.Base(abs))
	}

	info, err := os.Stat(abs)
	if err != nil {
		return VersionUpdate{}, err
	}
	if err := os.WriteFile(abs, []byte(edited), info.Mode().Perm()); err != nil {
		return VersionUpdate{}, err
	}
	if !gradleAlreadyAtVersion(edited, artifact, version) {
		return VersionUpdate{}, fmt.Errorf(
			"rewrote %s but could not verify %s at v%s; multiple declarations may disagree",
			filepath.Base(abs), artifact.Coordinates(), version)
	}
	return VersionUpdate{Changed: true, Property: property}, nil
}

type textEdit struct {
	start, end int
	text       string
}

func applyTextEdits(text string, edits []textEdit, subject string) (string, error) {
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, edit := range edits {
		if edit.start < 0 || edit.end > len(text) || edit.start > edit.end {
			return "", fmt.Errorf("invalid edit range for %s", subject)
		}
		text = text[:edit.start] + edit.text + text[edit.end:]
	}
	return text, nil
}

func updateGradleText(text string, artifact Artifact, version string) (string, string, bool, error) {
	coords := artifact.Coordinates()
	var edits []textEdit
	var refs []string
	for _, decl := range gradleDeclarations(text) {
		if decl.GroupID+":"+decl.ArtifactID != coords {
			continue
		}
		if decl.VersionStart < 0 {
			// Versionless notation: g:a -> g:a:version.
			edits = append(edits, textEdit{start: decl.InsertAt, end: decl.InsertAt, text: ":" + version})
			continue
		}
		if decl.Variable != "" {
			refs = append(refs, decl.Variable)
			continue
		}
		raw := text[decl.VersionStart:decl.VersionEnd]
		if name, ok := gradleVariableRef(raw); ok {
			refs = append(refs, name)
			continue
		}
		edits = append(edits, textEdit{start: decl.VersionStart, end: decl.VersionEnd, text: version})
	}

	variableEdits, property, err := gradleVariableEdits(text, coords, refs, version)
	if err != nil {
		return "", "", false, err
	}
	edits = append(edits, variableEdits...)
	if len(edits) == 0 {
		return text, "", false, nil
	}
	edited, err := applyTextEdits(text, edits, coords)
	if err != nil {
		return "", "", false, err
	}
	return edited, property, true, nil
}

func updateGradlePluginText(text, id, version string) (string, string, bool, error) {
	var edits []textEdit
	var refs []string
	for _, decl := range gradlePluginDeclarations(text) {
		if decl.ID != id {
			continue
		}
		if decl.Variable != "" {
			refs = append(refs, decl.Variable)
			continue
		}
		raw := text[decl.VersionStart:decl.VersionEnd]
		if name, ok := gradleVariableRef(raw); ok {
			refs = append(refs, name)
			continue
		}
		edits = append(edits, textEdit{start: decl.VersionStart, end: decl.VersionEnd, text: version})
	}

	variableEdits, property, err := gradleVariableEdits(text, id, refs, version)
	if err != nil {
		return "", "", false, err
	}
	edits = append(edits, variableEdits...)
	if len(edits) == 0 {
		return text, "", false, nil
	}
	edited, err := applyTextEdits(text, edits, id)
	if err != nil {
		return "", "", false, err
	}
	return edited, property, true, nil
}

// gradleVariableEdits builds edits for each version variable used by a
// declaration. A single distinct variable is reported so the UI can explain
// that the variable, not the declaration, was rewritten.
func gradleVariableEdits(text, subject string, refs []string, version string) ([]textEdit, string, error) {
	variables := gradleVariables(text)
	masked := maskGradleComments(text)
	var edits []textEdit
	properties := map[string]bool{}
	for _, name := range refs {
		if properties[name] {
			continue
		}
		properties[name] = true
		if _, ok := variables[name]; !ok {
			return nil, "", fmt.Errorf(
				"version for %s uses $%s, which is not defined in this build file; it may come from gradle.properties or a version catalog",
				subject, name)
		}
		for _, idx := range gradleVariable.FindAllStringSubmatchIndex(masked, -1) {
			if masked[idx[2]:idx[3]] == name {
				edits = append(edits, textEdit{start: idx[4], end: idx[5], text: version})
			}
		}
		for _, idx := range gradleExtra.FindAllStringSubmatchIndex(masked, -1) {
			if masked[idx[2]:idx[3]] == name {
				edits = append(edits, textEdit{start: idx[4], end: idx[5], text: version})
			}
		}
		for _, idx := range gradleValByExtra.FindAllStringSubmatchIndex(masked, -1) {
			if masked[idx[2]:idx[3]] == name {
				edits = append(edits, textEdit{start: idx[4], end: idx[5], text: version})
			}
		}
	}
	property := ""
	if len(properties) == 1 {
		for name := range properties {
			property = name
		}
	}
	return edits, property, nil
}

func gradleDeclarations(text string) []gradleDeclaration {
	// Blank out comments while preserving byte offsets so matches and edits can
	// still use the original text.
	masked := maskGradleComments(text)
	var declarations []gradleDeclaration

	for _, idx := range gradleQuotedCoordinate.FindAllStringSubmatchIndex(masked, -1) {
		if !gradleDependencyContext(masked, idx[0]) {
			continue
		}
		decl := gradleDeclaration{
			GroupID:      masked[idx[2]:idx[3]],
			ArtifactID:   masked[idx[4]:idx[5]],
			VersionStart: -1,
			VersionEnd:   -1,
			InsertAt:     idx[5],
		}
		if idx[6] >= 0 {
			decl.Version = masked[idx[6]:idx[7]]
			decl.VersionStart, decl.VersionEnd = idx[6], idx[7]
		}
		declarations = append(declarations, decl)
	}
	for _, idx := range gradleMapDependency.FindAllStringSubmatchIndex(masked, -1) {
		if !gradleDependencyContext(masked, idx[0]) {
			continue
		}
		decl := gradleDeclaration{
			GroupID:      masked[idx[2]:idx[3]],
			ArtifactID:   masked[idx[4]:idx[5]],
			VersionStart: -1,
			VersionEnd:   -1,
			InsertAt:     -1,
		}
		switch {
		case idx[6] >= 0:
			decl.Version = masked[idx[6]:idx[7]]
			decl.VersionStart, decl.VersionEnd = idx[6], idx[7]
		case idx[8] >= 0:
			decl.Variable = masked[idx[8]:idx[9]]
			decl.Version = "$" + decl.Variable
			decl.VersionStart, decl.VersionEnd = idx[8], idx[9]
		default:
			continue
		}
		declarations = append(declarations, decl)
	}
	return declarations
}

// gradleDependencyContext reports whether start looks like the argument of a
// dependency configuration rather than an assignment, comment, or property.
func gradleDependencyContext(text string, start int) bool {
	lineStart := strings.LastIndexByte(text[:start], '\n') + 1
	prefix := strings.TrimRight(text[lineStart:start], " \t")
	if prefix != "" {
		if strings.HasSuffix(prefix, "exclude") || strings.HasSuffix(prefix, "include") {
			return false
		}
		last := prefix[len(prefix)-1]
		return last == '(' || isGradleIdentByte(last)
	}
	// Multi-line declaration: the previous non-empty line should open a call.
	for pos := lineStart; pos > 0; {
		prevEnd := pos - 1
		prevStart := strings.LastIndexByte(text[:prevEnd], '\n') + 1
		prev := strings.TrimRight(text[prevStart:prevEnd], " \t")
		pos = prevStart
		if prev == "" {
			continue
		}
		return strings.HasSuffix(prev, "(")
	}
	return false
}

func gradlePluginDeclarations(text string) []gradlePluginDeclaration {
	masked := maskGradleComments(text)
	var declarations []gradlePluginDeclaration

	add := func(id string, quotedStart, quotedEnd, variableStart, variableEnd int) {
		decl := gradlePluginDeclaration{ID: id, VersionStart: -1, VersionEnd: -1}
		switch {
		case quotedStart >= 0:
			decl.Version = masked[quotedStart:quotedEnd]
			decl.VersionStart, decl.VersionEnd = quotedStart, quotedEnd
		case variableStart >= 0:
			decl.Variable = masked[variableStart:variableEnd]
			decl.Version = "$" + decl.Variable
			decl.VersionStart, decl.VersionEnd = variableStart, variableEnd
		default:
			return
		}
		declarations = append(declarations, decl)
	}

	for _, idx := range gradlePlugin.FindAllStringSubmatchIndex(masked, -1) {
		add(masked[idx[2]:idx[3]], idx[4], idx[5], idx[6], idx[7])
	}
	for _, idx := range gradleKotlinPlugin.FindAllStringSubmatchIndex(masked, -1) {
		add("org.jetbrains.kotlin."+masked[idx[2]:idx[3]], idx[4], idx[5], idx[6], idx[7])
	}
	sort.Slice(declarations, func(i, j int) bool {
		return declarations[i].VersionStart < declarations[j].VersionStart
	})
	return declarations
}

func gradlePluginAtVersion(text, id, version string) bool {
	variables := gradleVariables(text)
	found := false
	for _, decl := range gradlePluginDeclarations(text) {
		if decl.ID != id {
			continue
		}
		found = true
		if resolveGradleVersion(decl.Version, variables) != version {
			return false
		}
	}
	return found
}

func gradleAlreadyAtVersion(text string, artifact Artifact, version string) bool {
	versions := gradleVersions(text, artifact)
	if len(versions) == 0 {
		return false
	}
	for _, current := range versions {
		if current != version {
			return false
		}
	}
	return true
}

func gradleVersions(text string, artifact Artifact) []string {
	coords := artifact.Coordinates()
	variables := gradleVariables(text)
	var versions []string
	for _, decl := range gradleDeclarations(text) {
		if decl.GroupID+":"+decl.ArtifactID == coords {
			versions = append(versions, resolveGradleVersion(decl.Version, variables))
		}
	}
	return versions
}

func gradleVariables(text string) map[string]string {
	masked := maskGradleComments(text)
	variables := map[string]string{}
	for _, match := range gradleVariable.FindAllStringSubmatch(masked, -1) {
		variables[match[1]] = match[2]
	}
	for _, match := range gradleExtra.FindAllStringSubmatch(masked, -1) {
		variables[match[1]] = match[2]
	}
	for _, match := range gradleValByExtra.FindAllStringSubmatch(masked, -1) {
		variables[match[1]] = match[2]
	}
	return variables
}

func resolveGradleVersion(raw string, variables map[string]string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if name, ok := gradleVariableRef(raw); ok {
		if value, found := variables[name]; found {
			return value
		}
	}
	return raw
}

func gradleVariableRef(raw string) (string, bool) {
	if strings.HasPrefix(raw, "${") && strings.HasSuffix(raw, "}") {
		name := raw[2 : len(raw)-1]
		if name != "" && !strings.ContainsAny(name, "${}") {
			return name, true
		}
	}
	if strings.HasPrefix(raw, "$") {
		name := raw[1:]
		if name != "" && !strings.ContainsAny(name, "${}") {
			return name, true
		}
	}
	return "", false
}

// maskGradleComments replaces // and /* */ comment bytes with spaces without
// changing the length of the text, leaving strings untouched.
func maskGradleComments(text string) string {
	const (
		normal = iota
		lineComment
		blockComment
		singleQuote
		doubleQuote
	)
	out := []byte(text)
	state := normal
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch state {
		case normal:
			switch {
			case c == '/' && i+1 < len(out) && out[i+1] == '/':
				out[i], out[i+1] = ' ', ' '
				i++
				state = lineComment
			case c == '/' && i+1 < len(out) && out[i+1] == '*':
				out[i], out[i+1] = ' ', ' '
				i++
				state = blockComment
			case c == '\'':
				state = singleQuote
			case c == '"':
				state = doubleQuote
			}
		case lineComment:
			if c == '\n' {
				state = normal
			} else {
				out[i] = ' '
			}
		case blockComment:
			if c == '*' && i+1 < len(out) && out[i+1] == '/' {
				out[i], out[i+1] = ' ', ' '
				i++
				state = normal
			} else if c != '\n' {
				out[i] = ' '
			}
		case singleQuote:
			if c == '\\' {
				i++
			} else if c == '\'' {
				state = normal
			}
		case doubleQuote:
			if c == '\\' {
				i++
			} else if c == '"' {
				state = normal
			}
		}
	}
	return string(out)
}

func isGradleIdentByte(c byte) bool {
	return c == '_' || c == '.' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
