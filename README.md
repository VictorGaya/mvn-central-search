# mvn-central-search

A terminal UI for browsing Maven artifacts. The landing screen has an ASCII-art
banner and a centered search bar that stays centered while you type; searching
starts when you press Enter. Press `Ctrl+O` to open a local `pom.xml`, pick the
file, and browse its direct `<dependencies>` in the same list/detail flow as
search results. `${...}` properties and versions from `<dependencyManagement>`
are resolved when present. Results are ordered by most recently updated artifact, using the update
timestamp from Maven Central's `search.maven.org` index. Versions and
latest-version labels come from the authoritative `maven-metadata.xml` in the
repository (the legacy search index can be stale). Artifact links open on
mvnrepository.com for reference.
mvnrepository.com has no public API and blocks automated queries, so it is not
queried directly.

## Run

```sh
go run ./cmd/mvn-central-search
go run ./cmd/mvn-central-search -q guava
go run ./cmd/mvn-central-search --pom ./pom.xml
go run ./cmd/mvn-central-search -p ./pom.xml
```

Flags:

| Flag | Description |
| --- | --- |
| `-q <query>` | Prefill the search input; press Enter to search. |
| `-p`, `--pom <file>` | Open a POM file and list its dependencies on startup. |

## Keys

| Screen | Keys |
| --- | --- |
| Search | type query, `Enter` search, `Ctrl+O` open POM, `Ctrl+C` quit |
| POM picker | `↑/↓` select, `Enter` open, `Esc` back, `q` quit |
| Results | `↑/↓` select, `Enter` details, `n/p` page, `Esc` edit query, `q` quit |
| Details | `Tab` switch snippet, `↑/↓` version, `c` copy, `o` open in browser, `Ctrl+A` set version in the opened POM, `Esc` back, `q` quit |

Copying uses `pbcopy` on macOS, `wl-copy`/`xclip` on Linux, and `clip` on Windows.
Opening a browser uses `open`, `xdg-open`, or `rundll32`.

`Ctrl+A` on a dependency opened from a POM updates only that dependency:

```sh
mvn -f <pom> versions:use-dep-version -Dincludes=<group>:<artifact> -DdepVersion=<version> -DforceVersion=true
```

If its `<version>` is a local `${property}` (for example `${slf4j.version}`), it
runs `versions:set-property` instead, because `use-dep-version` ignores
property-versioned dependencies. The app re-reads the POM afterward and reports
an error if Maven did not actually change the version.

This requires `mvn` on your `PATH` and downloads `versions-maven-plugin` on first use.
