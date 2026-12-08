package maven

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writePOM(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "pom.xml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakeMvn(t *testing.T, script string) (logPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake mvn executable uses a POSIX shell script")
	}
	dir := t.TempDir()
	logPath = filepath.Join(dir, "args.txt")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + logPath + "\"\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(dir, "mvn"), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func TestSetDependencyVersionRunsVersionsPlugin(t *testing.T) {
	logPath := fakeMvn(t, `sed -i.bak 's#<version>1.7.36</version>#<version>2.0.16</version>#' "$3"
rm -f "$3.bak"`)

	dir := t.TempDir()
	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>1.7.36</version></dependency></dependencies></project>`)

	update, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "" {
		t.Errorf("update = %+v, want changed with no property", update)
	}

	got, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"-B",
		"-f",
		pomPath,
		"versions:use-dep-version",
		"-Dincludes=org.slf4j:slf4j-api",
		"-DdepVersion=2.0.16",
		"-DforceVersion=true",
	}, "\n") + "\n"
	if string(got) != want {
		t.Errorf("mvn args:\n got %q\nwant %q", got, want)
	}

	artifacts, err := ParsePOMFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].LatestVersion != "2.0.16" {
		t.Errorf("pom versions = %+v, want 2.0.16", artifacts)
	}
}

func TestSetDependencyVersionUpdatesProperty(t *testing.T) {
	logPath := fakeMvn(t, `sed -i.bak 's#<slf4j.version>1.7.36</slf4j.version>#<slf4j.version>2.0.16</slf4j.version>#' "$3"
rm -f "$3.bak"`)

	dir := t.TempDir()
	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><properties><slf4j.version>1.7.36</slf4j.version></properties>`+
		`<dependencies><dependency><groupId>org.slf4j</groupId><artifactId>slf4j-api</artifactId>`+
		`<version>${slf4j.version}</version></dependency></dependencies></project>`)

	update, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "slf4j.version" {
		t.Errorf("update = %+v, want changed slf4j.version", update)
	}

	got, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"-B",
		"-f",
		pomPath,
		"versions:set-property",
		"-Dproperty=slf4j.version",
		"-DnewVersion=2.0.16",
	}, "\n") + "\n"
	if string(got) != want {
		t.Errorf("mvn args:\n got %q\nwant %q", got, want)
	}

	artifacts, err := ParsePOMFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].LatestVersion != "2.0.16" {
		t.Errorf("pom versions = %+v, want 2.0.16", artifacts)
	}
}

func TestSetDependencyVersionSkipsWhenAlreadyAtVersion(t *testing.T) {
	dir := t.TempDir()
	sentinel := filepath.Join(dir, "ran")
	fakeMvn(t, `touch "`+sentinel+`"
exit 1`)

	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>2.0.16</version></dependency></dependencies></project>`)

	update, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err != nil {
		t.Fatal(err)
	}
	if update.Changed {
		t.Error("expected no change")
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Error("mvn should not run when the POM already has the version")
	}
}

func TestSetDependencyVersionReportsMavenFailure(t *testing.T) {
	fakeMvn(t, `echo '[ERROR] version not found'
exit 1`)

	dir := t.TempDir()
	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>1.7.36</version></dependency></dependencies></project>`)

	_, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "9.9.9")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "version not found") {
		t.Errorf("error = %q, want Maven output", err)
	}
}

func TestSetDependencyVersionRejectsUnchangedPOM(t *testing.T) {
	fakeMvn(t, `exit 0`)

	dir := t.TempDir()
	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>1.7.36</version></dependency></dependencies></project>`)

	_, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err == nil || !strings.Contains(err.Error(), "still does not use") {
		t.Fatalf("error = %v, want a no-op explanation", err)
	}
}

func TestSetDependencyVersionRejectsExternalProperty(t *testing.T) {
	dir := t.TempDir()
	sentinel := filepath.Join(dir, "ran")
	fakeMvn(t, `touch "`+sentinel+`"
exit 1`)

	pomPath := writePOM(t, dir, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>${external.version}</version></dependency></dependencies></project>`)

	_, err := SetDependencyVersion(pomPath, Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16")
	if err == nil || !strings.Contains(err.Error(), "not defined in this POM") {
		t.Fatalf("error = %v, want an external property explanation", err)
	}
	if _, err := os.Stat(sentinel); err == nil {
		t.Error("mvn should not run for a property defined outside the POM")
	}
}

func TestMavenErrorLinePrefersFirstError(t *testing.T) {
	output := "[INFO] Scanning for projects...\n" +
		"[ERROR] 'modelVersion' is missing. @ line 1\n" +
		"[ERROR] The build could not read 1 project\n" +
		"[Help 1] http://cwiki.apache.org/confluence/display/MAVEN/ProjectBuildingException\n"
	want := "[ERROR] 'modelVersion' is missing. @ line 1"
	if got := mavenErrorLine(output); got != want {
		t.Errorf("mavenErrorLine = %q, want %q", got, want)
	}
}

func TestSetDependencyVersionHandlesRelativePath(t *testing.T) {
	logPath := fakeMvn(t, `sed -i.bak 's#<version>1.7.36</version>#<version>2.0.16</version>#' "$3"
rm -f "$3.bak"`)

	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	writePOM(t, sub, `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<version>1.0</version><dependencies><dependency><groupId>org.slf4j</groupId>`+
		`<artifactId>slf4j-api</artifactId><version>1.7.36</version></dependency></dependencies></project>`)
	t.Chdir(dir)

	if _, err := SetDependencyVersion(filepath.Join("sub", "pom.xml"), Artifact{GroupID: "org.slf4j", ArtifactID: "slf4j-api"}, "2.0.16"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), filepath.Join(sub, "pom.xml")) {
		t.Errorf("mvn should receive an absolute POM path, got %q", got)
	}
}
