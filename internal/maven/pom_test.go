package maven

import "testing"

func TestParsePOMDependencies(t *testing.T) {
	pom := `<project>
		<groupId>com.example</groupId>
		<artifactId>app</artifactId>
		<version>1.0.0</version>
		<properties>
			<guava.version>33.0.0-jre</guava.version>
		</properties>
		<dependencyManagement>
			<dependencies>
				<dependency>
					<groupId>org.managed</groupId>
					<artifactId>lib</artifactId>
					<version>4.5</version>
				</dependency>
			</dependencies>
		</dependencyManagement>
		<dependencies>
			<dependency>
				<groupId>com.google.guava</groupId>
				<artifactId>guava</artifactId>
				<version>${guava.version}</version>
			</dependency>
			<dependency>
				<groupId>org.managed</groupId>
				<artifactId>lib</artifactId>
			</dependency>
			<dependency>
				<groupId>${project.groupId}</groupId>
				<artifactId>${project.artifactId}</artifactId>
				<version>${project.version}</version>
				<type>pom</type>
			</dependency>
			<dependency>
				<groupId>com.example</groupId>
				<artifactId>duplicate</artifactId>
				<version>1.0</version>
			</dependency>
			<dependency>
				<groupId>com.example</groupId>
				<artifactId>duplicate</artifactId>
				<version>1.0</version>
			</dependency>
		</dependencies>
	</project>`

	artifacts, err := ParsePOM([]byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	want := []Artifact{
		{GroupID: "com.google.guava", ArtifactID: "guava", LatestVersion: "33.0.0-jre", Packaging: "jar", Repository: "pom"},
		{GroupID: "org.managed", ArtifactID: "lib", LatestVersion: "4.5", Packaging: "jar", Repository: "pom"},
		{GroupID: "com.example", ArtifactID: "app", LatestVersion: "1.0.0", Packaging: "pom", Repository: "pom"},
		{GroupID: "com.example", ArtifactID: "duplicate", LatestVersion: "1.0", Packaging: "jar", Repository: "pom"},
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

func TestParsePOMWithoutDependencies(t *testing.T) {
	artifacts, err := ParsePOM([]byte(`<project><groupId>com.example</groupId><artifactId>empty</artifactId></project>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 0 {
		t.Fatalf("got %+v, want no dependencies", artifacts)
	}
}

func TestParsePOMRejectsInvalidXML(t *testing.T) {
	if _, err := ParsePOM([]byte(`<project>`)); err == nil {
		t.Fatal("expected an error")
	}
}
