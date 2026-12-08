package maven

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const searchJSON = `{"responseHeader":{"status":0},"response":{"numFound":42,"start":20,"docs":[` +
	`{"g":"com.example","a":"widget","latestVersion":"2.0","p":"jar","versionCount":7,` +
	`"timestamp":1000,"repositoryId":"central"}]}}`

const metadataXML = `<?xml version="1.0"?><metadata><versioning>` +
	`<latest>5.9.0.7382</latest><release>5.9.0.7382</release>` +
	`<versions><version>5.1.0.4751</version><version>5.9.0.7382</version></versions>` +
	`</versioning></metadata>`

func TestSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got, want := q.Get("q"), `"guava" "core"`; got != want {
			t.Errorf("q = %q, want %q", got, want)
		}
		if got, want := q.Get("start"), "20"; got != want {
			t.Errorf("start = %q, want %q", got, want)
		}
		if got, want := q.Get("rows"), "5"; got != want {
			t.Errorf("rows = %q, want %q", got, want)
		}
		if got, want := q.Get("sort"), "timestamp desc"; got != want {
			t.Errorf("sort = %q, want %q", got, want)
		}
		_, _ = w.Write([]byte(searchJSON))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTP: server.Client()}
	result, err := client.Search(context.Background(), "guava core", 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 42 || len(result.Artifacts) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	a := result.Artifacts[0]
	if a.Coordinates() != "com.example:widget" || a.LatestVersion != "2.0" || a.VersionCount != 7 {
		t.Errorf("unexpected artifact: %+v", a)
	}
	if a.Repository != "central" || !a.Updated.Equal(time.UnixMilli(1000)) {
		t.Errorf("unexpected metadata: %+v", a)
	}
}

func TestSearchSortsByLatestUpdate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"responseHeader":{"status":0},"response":{"numFound":3,"docs":[` +
			`{"g":"com.example","a":"old","timestamp":1000},` +
			`{"g":"com.example","a":"new","timestamp":3000},` +
			`{"g":"com.example","a":"middle","timestamp":2000}]}}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTP: server.Client()}
	result, err := client.Search(context.Background(), "example", 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"com.example:new", "com.example:middle", "com.example:old"}
	for i, coordinates := range want {
		if got := result.Artifacts[i].Coordinates(); got != coordinates {
			t.Errorf("artifact[%d] = %q, want %q", i, got, coordinates)
		}
	}
}

func TestQueryEscaping(t *testing.T) {
	got := buildQuery(`guava" OR *:*`)
	want := `"guava\"" "OR" "*:*"`
	if got != want {
		t.Fatalf("buildQuery = %q, want %q", got, want)
	}
}

func TestMetadata(t *testing.T) {
	wantPath := "/org/sonarsource/scanner/maven/sonar-maven-plugin/maven-metadata.xml"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Path; got != wantPath {
			t.Errorf("path = %q, want %q", got, wantPath)
		}
		_, _ = w.Write([]byte(metadataXML))
	}))
	defer server.Close()

	client := &Client{RepositoryURL: server.URL, HTTP: server.Client()}
	meta, err := client.Metadata(context.Background(), "org.sonarsource.scanner.maven", "sonar-maven-plugin")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Latest != "5.9.0.7382" {
		t.Errorf("latest = %q", meta.Latest)
	}
	if len(meta.Versions) != 2 || meta.Versions[0] != "5.9.0.7382" || meta.Versions[1] != "5.1.0.4751" {
		t.Fatalf("unexpected versions: %+v", meta.Versions)
	}
}

func TestSearchErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		code int
	}{
		{name: "http error", code: http.StatusNotFound, body: "not found"},
		{name: "bad json", code: http.StatusOK, body: "{"},
		{name: "solr status", code: http.StatusOK, body: `{"responseHeader":{"status":1}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.code)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := &Client{BaseURL: server.URL, HTTP: server.Client()}
			if _, err := client.Search(context.Background(), "guava", 0, 5); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestRetryOnServerError(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"responseHeader":{"status":0},"response":{"numFound":0,"docs":[]}}`))
	}))
	defer server.Close()

	client := &Client{BaseURL: server.URL, HTTP: server.Client()}
	if _, err := client.Search(context.Background(), "guava", 0, 5); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("got %d calls, want 2", calls)
	}
}
