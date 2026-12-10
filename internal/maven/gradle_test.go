package maven

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGradleDependencies(t *testing.T) {
	build := `
plugins {
    id 'java'
}
def guavaVersion = "33.0.0-jre"
val slf4jVersion: String = "2.0.16"
extra["junitVersion"] = "4.13.2"
val ktorVersion by extra("2.3.12")
def unquotedVersion = "7.7.7"

dependencies {
    implementation 'com.google.guava:guava:33.0.0-jre'
    api("org.slf4j:slf4j-api:$slf4jVersion")
    testImplementation "junit:junit:${junitVersion}"
    implementation platform('io.ktor:ktor-bom:2.3.12')
    implementation "io.ktor:ktor-client-core:$ktorVersion"
    implementation 'com.example:versionless'
    implementation project(':core')
    implementation libs.guava
    implementation group: 'commons-io', name: 'commons-io', version: '2.15.1'
    implementation(group = "org.jetbrains.kotlin", name = "kotlin-stdlib", version = "1.9.22")
    implementation group: 'com.example', name: 'unquoted', version: unquotedVersion
    // implementation 'commented:out:9.9'
    /* api 'commented:block:9.9' */
}
dependencies { implementation("com.example:oneline:1.2.3") }
`

	artifacts := ParseGradle([]byte(build))
	want := []Artifact{
		{GroupID: "com.google.guava", ArtifactID: "guava", LatestVersion: "33.0.0-jre", Packaging: "jar", Repository: "gradle"},
		{GroupID: "org.slf4j", ArtifactID: "slf4j-api", LatestVersion: "2.0.16", Packaging: "jar", Repository: "gradle"},
		{GroupID: "junit", ArtifactID: "junit", LatestVersion: "4.13.2", Packaging: "jar", Repository: "gradle"},
		{GroupID: "io.ktor", ArtifactID: "ktor-bom", LatestVersion: "2.3.12", Packaging: "jar", Repository: "gradle"},
		{GroupID: "io.ktor", ArtifactID: "ktor-client-core", LatestVersion: "2.3.12", Packaging: "jar", Repository: "gradle"},
		{GroupID: "com.example", ArtifactID: "versionless", LatestVersion: "", Packaging: "jar", Repository: "gradle"},
		{GroupID: "com.example", ArtifactID: "oneline", LatestVersion: "1.2.3", Packaging: "jar", Repository: "gradle"},
		{GroupID: "commons-io", ArtifactID: "commons-io", LatestVersion: "2.15.1", Packaging: "jar", Repository: "gradle"},
		{GroupID: "org.jetbrains.kotlin", ArtifactID: "kotlin-stdlib", LatestVersion: "1.9.22", Packaging: "jar", Repository: "gradle"},
		{GroupID: "com.example", ArtifactID: "unquoted", LatestVersion: "7.7.7", Packaging: "jar", Repository: "gradle"},
	}
	if len(artifacts) != len(want) {
		t.Fatalf("got %d dependencies, want %d: %+v", len(artifacts), len(want), artifacts)
	}
	for i := range want {
		if artifacts[i] != want[i] {
			t.Errorf("dependency[%d] = %+v, want %+v", i, artifacts[i], want[i])
		}
	}
}

func TestParseGradlePlugins(t *testing.T) {
	build := `
def lombokVersion = "8.6"
plugins {
    id 'java'
    id 'org.springframework.boot' version '3.2.0'
    id("com.github.ben-manes.versions") version "0.51.0"
    kotlin("jvm") version "1.9.22"
    id 'io.freefair.lombok' version lombokVersion
}
dependencies {
    implementation 'com.google.guava:guava:33.0.0-jre'
}
`

	artifacts := ParseGradle([]byte(build))
	want := []Artifact{
		{GroupID: "org.springframework.boot", ArtifactID: "org.springframework.boot.gradle.plugin", PluginID: "org.springframework.boot", LatestVersion: "3.2.0", Packaging: "plugin", Repository: "gradle", Plugin: true},
		{GroupID: "com.github.ben-manes.versions", ArtifactID: "com.github.ben-manes.versions.gradle.plugin", PluginID: "com.github.ben-manes.versions", LatestVersion: "0.51.0", Packaging: "plugin", Repository: "gradle", Plugin: true},
		{GroupID: "org.jetbrains.kotlin.jvm", ArtifactID: "org.jetbrains.kotlin.jvm.gradle.plugin", PluginID: "org.jetbrains.kotlin.jvm", LatestVersion: "1.9.22", Packaging: "plugin", Repository: "gradle", Plugin: true},
		{GroupID: "io.freefair.lombok", ArtifactID: "io.freefair.lombok.gradle.plugin", PluginID: "io.freefair.lombok", LatestVersion: "8.6", Packaging: "plugin", Repository: "gradle", Plugin: true},
		{GroupID: "com.google.guava", ArtifactID: "guava", LatestVersion: "33.0.0-jre", Packaging: "jar", Repository: "gradle"},
	}
	if len(artifacts) != len(want) {
		t.Fatalf("got %d artifacts, want %d: %+v", len(artifacts), len(want), artifacts)
	}
	for i := range want {
		if artifacts[i] != want[i] {
			t.Errorf("artifact[%d] = %+v, want %+v", i, artifacts[i], want[i])
		}
	}
	if got := artifacts[0].Label(); got != "org.springframework.boot" {
		t.Errorf("label = %q, want plugin id", got)
	}
}

func TestSetGradlePluginVersionLiteral(t *testing.T) {
	path := writeGradle(t, `
plugins {
    id 'org.springframework.boot' version '3.1.0'
    id 'java'
}
`)

	update, err := SetGradlePluginVersion(path, Artifact{
		GroupID: "org.springframework.boot", ArtifactID: "org.springframework.boot.gradle.plugin",
		PluginID: "org.springframework.boot", Plugin: true,
	}, "3.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "" {
		t.Errorf("update = %+v, want changed with no property", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, "id 'org.springframework.boot' version '3.2.0'") {
		t.Errorf("plugin version was not updated:\n%s", got)
	}
}

func TestSetGradlePluginVersionVariable(t *testing.T) {
	path := writeGradle(t, `
def bootVersion = "3.1.0"
plugins {
    id 'org.springframework.boot' version bootVersion
}
`)

	update, err := SetGradlePluginVersion(path, Artifact{
		GroupID: "org.springframework.boot", ArtifactID: "org.springframework.boot.gradle.plugin",
		PluginID: "org.springframework.boot", Plugin: true,
	}, "3.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "bootVersion" {
		t.Errorf("update = %+v, want changed bootVersion", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, `bootVersion = "3.2.0"`) {
		t.Errorf("version variable was not updated:\n%s", got)
	}
}

func TestSetGradlePluginVersionKotlinShorthand(t *testing.T) {
	path := writeGradle(t, `
plugins {
    kotlin("jvm") version "1.9.0"
}
`)

	update, err := SetGradlePluginVersion(path, Artifact{
		GroupID: "org.jetbrains.kotlin.jvm", ArtifactID: "org.jetbrains.kotlin.jvm.gradle.plugin",
		PluginID: "org.jetbrains.kotlin.jvm", Plugin: true,
	}, "1.9.22")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed {
		t.Errorf("update = %+v, want changed", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, `kotlin("jvm") version "1.9.22"`) {
		t.Errorf("kotlin plugin version was not updated:\n%s", got)
	}
}

func TestSetBuildFilePluginVersionDispatches(t *testing.T) {
	gradlePath := writeGradle(t, `
plugins {
    id 'org.springframework.boot' version '3.1.0'
}
`)
	if _, err := SetBuildFileDependencyVersion(gradlePath, Artifact{
		GroupID: "org.springframework.boot", ArtifactID: "org.springframework.boot.gradle.plugin",
		PluginID: "org.springframework.boot", Plugin: true,
	}, "3.2.0"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, gradlePath); !strings.Contains(got, "version '3.2.0'") {
		t.Errorf("Gradle plugin dispatch did not update:\n%s", got)
	}

	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId>`+
		`<version>3.11.0</version></plugin></plugins></build></project>`)
	if _, err := SetBuildFileDependencyVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-compiler-plugin", Plugin: true,
	}, "3.13.0"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, pomPath); !strings.Contains(got, "<version>3.13.0</version>") {
		t.Errorf("POM plugin dispatch did not update:\n%s", got)
	}
}

func TestSetGradleDependencyVersionLiteral(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation 'com.google.guava:guava:32.0.0-jre'
    testImplementation 'junit:junit:4.13.2'
}
`)

	update, err := SetGradleDependencyVersion(path, Artifact{GroupID: "com.google.guava", ArtifactID: "guava"}, "33.0.0-jre")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "" {
		t.Errorf("update = %+v, want changed with no property", update)
	}

	got := readFile(t, path)
	if !strings.Contains(got, "guava:33.0.0-jre") {
		t.Errorf("guava was not updated:\n%s", got)
	}
	if !strings.Contains(got, "junit:4.13.2") {
		t.Errorf("unrelated dependency changed:\n%s", got)
	}
}

func TestSetGradleDependencyVersionVariable(t *testing.T) {
	path := writeGradle(t, `
def slf4jVersion = "1.7.36"
dependencies {
    implementation "org.slf4j:slf4j-api:$slf4jVersion"
    implementation "org.slf4j:slf4j-simple:$slf4jVersion"
}
`)

	update, err := SetGradleDependencyVersion(path, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "slf4jVersion" {
		t.Errorf("update = %+v, want changed property slf4jVersion", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, `slf4jVersion = "2.0.16"`) {
		t.Errorf("version variable was not updated:\n%s", got)
	}
	if strings.Contains(got, "1.7.36") {
		t.Errorf("old version remains:\n%s", got)
	}
}

func TestSetGradleDependencyVersionUnquotedMapVariable(t *testing.T) {
	path := writeGradle(t, `
def guavaVersion = "32.0.0-jre"
dependencies {
    implementation group: 'com.google.guava', name: 'guava', version: guavaVersion
}
`)

	update, err := SetGradleDependencyVersion(path, Artifact{GroupID: "com.google.guava", ArtifactID: "guava"}, "33.0.0-jre")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "guavaVersion" {
		t.Errorf("update = %+v, want changed property guavaVersion", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, `guavaVersion = "33.0.0-jre"`) {
		t.Errorf("version variable was not updated:\n%s", got)
	}
}

func TestSetGradleDependencyVersionAddsMissingVersion(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation 'com.example:versionless'
}
`)

	update, err := SetGradleDependencyVersion(path, Artifact{GroupID: "com.example", ArtifactID: "versionless"}, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed {
		t.Errorf("update = %+v, want changed", update)
	}
	got := readFile(t, path)
	if !strings.Contains(got, `'com.example:versionless:1.2.3'`) {
		t.Errorf("version was not appended:\n%s", got)
	}
}

func TestSetGradleDependencyVersionPreservesClassifier(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation 'io.netty:netty-transport-native-epoll:4.1.100.Final:linux-x86_64'
}
`)

	artifacts := ParseGradle([]byte(readFile(t, path)))
	if len(artifacts) != 1 || artifacts[0].LatestVersion != "4.1.100.Final" {
		t.Fatalf("parse = %+v, want version without classifier", artifacts)
	}

	if _, err := SetGradleDependencyVersion(path, artifacts[0], "4.1.101.Final"); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, path)
	if !strings.Contains(got, "4.1.101.Final:linux-x86_64") {
		t.Errorf("classifier was not preserved:\n%s", got)
	}
}

func TestSetGradleDependencyVersionNoOp(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation 'com.google.guava:guava:33.0.0-jre'
}
`)

	update, err := SetGradleDependencyVersion(path, Artifact{GroupID: "com.google.guava", ArtifactID: "guava"}, "33.0.0-jre")
	if err != nil {
		t.Fatal(err)
	}
	if update.Changed {
		t.Errorf("update = %+v, want no change", update)
	}
}

func TestSetGradleDependencyVersionIgnoresCommentedVariable(t *testing.T) {
	path := writeGradle(t, `
// def slf4jVersion = "1.7.36"
dependencies {
    implementation "org.slf4j:slf4j-api:$slf4jVersion"
}
`)

	_, err := SetGradleDependencyVersion(path, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err == nil || !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("err = %v, want undefined-variable error", err)
	}
	if got := readFile(t, path); strings.Contains(got, "2.0.16") {
		t.Errorf("commented-out variable was edited:\n%s", got)
	}
}

func TestSetGradleDependencyVersionUnknownVariable(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation "org.slf4j:slf4j-api:$slf4jVersion"
}
`)

	_, err := SetGradleDependencyVersion(path, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err == nil || !strings.Contains(err.Error(), "not defined") {
		t.Fatalf("err = %v, want undefined-variable error", err)
	}
}

func TestSetGradleDependencyVersionMissingDependency(t *testing.T) {
	path := writeGradle(t, `
dependencies {
    implementation 'com.google.guava:guava:33.0.0-jre'
}
`)

	_, err := SetGradleDependencyVersion(path, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err == nil || !strings.Contains(err.Error(), "could not find") {
		t.Fatalf("err = %v, want missing-dependency error", err)
	}
}

func TestParseBuildFileChoosesParser(t *testing.T) {
	dir := t.TempDir()
	gradlePath := filepath.Join(dir, "build.gradle.kts")
	if err := os.WriteFile(gradlePath, []byte(`dependencies { implementation("com.google.guava:guava:33.0.0-jre") }`), 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts, err := ParseBuildFile(gradlePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].Coordinates() != "com.google.guava:guava" {
		t.Fatalf("Gradle parse = %+v", artifacts)
	}

	pomPath := filepath.Join(dir, "pom.xml")
	if err := os.WriteFile(pomPath, []byte(`<project><dependencies><dependency>`+
		`<groupId>org.slf4j</groupId><artifactId>slf4j-api</artifactId><version>2.0.16</version>`+
		`</dependency></dependencies></project>`), 0o600); err != nil {
		t.Fatal(err)
	}
	artifacts, err = ParseBuildFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].Coordinates() != "org.slf4j:slf4j-api" {
		t.Fatalf("POM parse = %+v", artifacts)
	}

	if _, err := ParseBuildFile(filepath.Join(dir, "notes.txt")); err == nil {
		t.Fatal("expected unsupported-file error")
	}
}

func writeGradle(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "build.gradle")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
