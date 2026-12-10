package maven

import (
	"os"
	"strings"
	"testing"
)

func TestParsePOMPlugins(t *testing.T) {
	pom := `<project>
		<groupId>com.example</groupId>
		<artifactId>app</artifactId>
		<version>1.0.0</version>
		<properties>
			<surefire.version>3.2.5</surefire.version>
		</properties>
		<build>
			<pluginManagement>
				<plugins>
					<plugin>
						<artifactId>maven-compiler-plugin</artifactId>
						<version>3.13.0</version>
					</plugin>
				</plugins>
			</pluginManagement>
			<plugins>
				<plugin>
					<groupId>org.apache.maven.plugins</groupId>
					<artifactId>maven-surefire-plugin</artifactId>
					<version>${surefire.version}</version>
				</plugin>
				<plugin>
					<artifactId>maven-compiler-plugin</artifactId>
				</plugin>
				<plugin>
					<groupId>org.codehaus.mojo</groupId>
					<artifactId>build-helper-maven-plugin</artifactId>
					<version>3.5.0</version>
				</plugin>
			</plugins>
		</build>
	</project>`

	artifacts, err := ParsePOM([]byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	want := []Artifact{
		{GroupID: "org.apache.maven.plugins", ArtifactID: "maven-surefire-plugin", LatestVersion: "3.2.5", Packaging: "plugin", Repository: "pom", Plugin: true},
		{GroupID: "org.apache.maven.plugins", ArtifactID: "maven-compiler-plugin", LatestVersion: "3.13.0", Packaging: "plugin", Repository: "pom", Plugin: true},
		{GroupID: "org.codehaus.mojo", ArtifactID: "build-helper-maven-plugin", LatestVersion: "3.5.0", Packaging: "plugin", Repository: "pom", Plugin: true},
	}
	if len(artifacts) != len(want) {
		t.Fatalf("got %d plugins, want %d: %+v", len(artifacts), len(want), artifacts)
	}
	for i := range want {
		if artifacts[i] != want[i] {
			t.Errorf("plugin[%d] = %+v, want %+v", i, artifacts[i], want[i])
		}
	}
}

func TestSetPOMPluginVersionLiteral(t *testing.T) {
	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<build><plugins><plugin><groupId>org.apache.maven.plugins</groupId>`+
		`<artifactId>maven-surefire-plugin</artifactId><version>3.1.2</version></plugin>`+
		`<plugin><groupId>org.apache.maven.plugins</groupId>`+
		`<artifactId>maven-compiler-plugin</artifactId><version>3.11.0</version></plugin>`+
		`</plugins></build></project>`)

	update, err := SetPOMPluginVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-surefire-plugin", Plugin: true,
	}, "3.2.5")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "" {
		t.Errorf("update = %+v, want changed with no property", update)
	}
	got, err := os.ReadFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "<version>3.2.5</version>") {
		t.Errorf("plugin version was not updated:\n%s", got)
	}
	if !strings.Contains(string(got), "<version>3.11.0</version>") {
		t.Errorf("unrelated plugin changed:\n%s", got)
	}
}

func TestSetPOMPluginVersionUpdatesProperty(t *testing.T) {
	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<properties><surefire.version>3.1.2</surefire.version></properties>`+
		`<build><plugins><plugin><groupId>org.apache.maven.plugins</groupId>`+
		`<artifactId>maven-surefire-plugin</artifactId><version>${surefire.version}</version>`+
		`</plugin></plugins></build></project>`)

	update, err := SetPOMPluginVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-surefire-plugin", Plugin: true,
	}, "3.2.5")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed || update.Property != "surefire.version" {
		t.Errorf("update = %+v, want changed surefire.version", update)
	}
	got, err := os.ReadFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "<surefire.version>3.2.5</surefire.version>") {
		t.Errorf("property was not updated:\n%s", got)
	}
	if strings.Contains(string(got), "3.1.2") {
		t.Errorf("old version remains:\n%s", got)
	}
}

func TestSetPOMPluginVersionAddsMissingVersion(t *testing.T) {
	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId>`+
		`</plugin></plugins></build></project>`)

	update, err := SetPOMPluginVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-compiler-plugin", Plugin: true,
	}, "3.13.0")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed {
		t.Errorf("update = %+v, want changed", update)
	}
	artifacts, err := ParsePOMFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].LatestVersion != "3.13.0" {
		t.Errorf("plugins = %+v, want maven-compiler-plugin 3.13.0", artifacts)
	}
}

func TestSetPOMPluginVersionUsesPluginManagement(t *testing.T) {
	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<build><pluginManagement><plugins><plugin><artifactId>maven-compiler-plugin</artifactId>`+
		`<version>3.11.0</version></plugin></plugins></pluginManagement>`+
		`<plugins><plugin><artifactId>maven-compiler-plugin</artifactId></plugin></plugins></build></project>`)

	update, err := SetPOMPluginVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-compiler-plugin", Plugin: true,
	}, "3.13.0")
	if err != nil {
		t.Fatal(err)
	}
	if !update.Changed {
		t.Errorf("update = %+v, want changed", update)
	}
	got, err := os.ReadFile(pomPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "<version>3.13.0</version>") {
		t.Errorf("pluginManagement version was not updated:\n%s", got)
	}
}

func TestSetPOMPluginVersionNoOp(t *testing.T) {
	pomPath := writePOM(t, t.TempDir(), `<project><groupId>com.example</groupId><artifactId>demo</artifactId>`+
		`<build><plugins><plugin><artifactId>maven-compiler-plugin</artifactId>`+
		`<version>3.13.0</version></plugin></plugins></build></project>`)

	update, err := SetPOMPluginVersion(pomPath, Artifact{
		GroupID: "org.apache.maven.plugins", ArtifactID: "maven-compiler-plugin", Plugin: true,
	}, "3.13.0")
	if err != nil {
		t.Fatal(err)
	}
	if update.Changed {
		t.Errorf("update = %+v, want no change", update)
	}
}
