# mvn-central-search

A terminal UI for browsing Maven artifacts. The landing screen has an ASCII-art
banner and a centered search bar that stays centered while you type; searching
starts when you press Enter. Press `Ctrl+O` to open a local build file
(`pom.xml`, `build.gradle`, or `build.gradle.kts`), pick the file, and browse
its direct dependencies and build plugins in the same list/detail flow as search
results. Build files in the current directory are offered first; `Esc` goes on to
the directory picker.

For POM files, `${...}` properties and versions from `<dependencyManagement>`
are resolved when present, and `<build><plugins>` are listed (a plugin without a
`<groupId>` defaults to `org.apache.maven.plugins`). For Gradle files, string
notation (`implementation "group:artifact:version"`), map notation
(`group: '...', name: '...', version: '...'`), and versions that reference a
string variable defined in the same build file are recognised. Gradle plugin
declarations with an explicit version (`id 'id' version '1.0'` or
`kotlin("jvm") version "1.9.22"`) are listed too; plugin versions are looked up
through their Gradle marker artifact, falling back to the Gradle Plugin Portal.

Results are ordered by most recently updated artifact, using the update
timestamp from Maven Central's `search.maven.org` index. Versions and
latest-version labels come from the authoritative `maven-metadata.xml` in the
repository (the legacy search index can be stale). Artifact links open on
mvnrepository.com for reference, and Gradle plugins open on the Gradle Plugin
Portal. mvnrepository.com has no public API and blocks automated queries, so it
is not queried directly.

## Run

```sh
go run ./cmd/mvn-central-search
go run ./cmd/mvn-central-search -q guava
go run ./cmd/mvn-central-search --file ./build.gradle
go run ./cmd/mvn-central-search --file ./build.gradle.kts
go run ./cmd/mvn-central-search --file ./pom.xml
```

Flags:

| Flag | Description |
| --- | --- |
| `-q <query>` | Prefill the search input; press Enter to search. |
| `-f`, `--file <file>` | Open a POM or Gradle build file and list its dependencies and plugins on startup. |

The build file type is detected from its name: `.xml`/`.pom` uses the POM
parser, and `.gradle`/`.kts` uses the Gradle parser.

Pressing `Ctrl+O` first offers any `pom.xml`, `*.pom`, `build.gradle`, or
`build.gradle.kts` found in the current directory. Select one with `Enter`, or
press `Esc` to cancel the list and open the normal directory picker.

## Keys

| Screen | Keys |
| --- | --- |
| Search | type query, `Enter` search, `Ctrl+O` open build file, `Ctrl+C` quit |
| Build file suggestions | `↑/↓` select, `Enter` open, `Esc` cancel and open the directory picker, `q` quit |
| Build file picker | `↑/↓` select, `Enter` open, `Esc` back, `q` quit |
| Results | `↑/↓` select, `Enter` details, `n/p` page, `Esc` edit query, `q` quit |
| Details | `Tab` switch snippet, `↑/↓` version, `c` copy, `o` open in browser, `Ctrl+A` set version in the opened build file, `Esc` back, `q` quit |

Copying uses `pbcopy` on macOS, `wl-copy`/`xclip` on Linux, and `clip` on Windows.
Opening a browser uses `open`, `xdg-open`, or `rundll32`.

## Applying a version

`Ctrl+A` on a dependency or plugin opened from a build file updates only that
entry.

### POM

```sh
mvn -f <pom> versions:use-dep-version -Dincludes=<group>:<artifact> -DdepVersion=<version> -DforceVersion=true
```

If its `<version>` is a local `${property}` (for example `${slf4j.version}`), it
runs `versions:set-property` instead, because `use-dep-version` ignores
property-versioned dependencies. The app re-reads the POM afterward and reports
an error if Maven did not actually change the version. This requires `mvn` on
your `PATH` and downloads `versions-maven-plugin` on first use.

POM plugins are edited directly because versions-maven-plugin has no goal for
pinning one plugin to a specific version. A literal `<version>` is replaced in
place, a local `${property}` is updated at its definition, and a plugin without
a version gets one inserted. Versions inherited from a parent POM or a profile
cannot be updated here.

### Gradle

Gradle has no command-line equivalent, so the build file is edited directly:

- a literal version (`"group:artifact:1.0"`) is replaced in place;
- a version variable (`$guavaVersion` or `${guavaVersion}`) is updated at its
  `def`/`val`/`var`/`ext[...]`/`by extra(...)` definition;
- a versionless declaration (`"group:artifact"`) gets the selected version
  appended;
- a plugin declaration (`id 'id' version '1.0'` or `kotlin("jvm") version
  "1.9.22"`) is updated in place or at its version variable.

The file is re-read after editing and the app reports an error if the selected
entry still does not resolve to the requested version. Gradle version catalogs
(`libs.versions.toml`), versions inherited from plugins or BOMs, and variables
defined in `gradle.properties` are not resolved or updated.
