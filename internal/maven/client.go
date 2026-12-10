package maven

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is Maven Central's Solr search endpoint. Its index can lag
	// behind the repository itself, so versions come from RepositoryURL instead.
	DefaultBaseURL = "https://search.maven.org/solrsearch/select"
	// DefaultRepositoryURL serves the authoritative maven-metadata.xml files.
	DefaultRepositoryURL = "https://repo1.maven.org/maven2"
	// DefaultPluginRepositoryURL serves metadata for plugins that are only
	// published on the Gradle Plugin Portal.
	DefaultPluginRepositoryURL = "https://plugins.gradle.org/m2"
)

// Client queries Maven Central. It is safe for concurrent use.
type Client struct {
	BaseURL             string
	RepositoryURL       string
	PluginRepositoryURL string
	HTTP                *http.Client
}

// NewClient returns a client with a sane timeout.
func NewClient() *Client {
	return &Client{
		BaseURL:             DefaultBaseURL,
		RepositoryURL:       DefaultRepositoryURL,
		PluginRepositoryURL: DefaultPluginRepositoryURL,
		HTTP:                &http.Client{Timeout: 10 * time.Second},
	}
}

// Search finds artifacts matching the whitespace-separated terms in query.
func (c *Client) Search(ctx context.Context, query string, start, rows int) (SearchResult, error) {
	values := url.Values{
		"q":     {buildQuery(query)},
		"wt":    {"json"},
		"rows":  {strconv.Itoa(rows)},
		"start": {strconv.Itoa(start)},
		"sort":  {"timestamp desc"},
	}

	body, err := c.get(ctx, c.BaseURL+"?"+values.Encode())
	if err != nil {
		return SearchResult{}, err
	}
	var response solrEnvelope[searchDoc]
	if err := json.Unmarshal(body, &response); err != nil {
		return SearchResult{}, fmt.Errorf("decode Maven Central response: %w", err)
	}
	if err := checkStatus(response.ResponseHeader.Status); err != nil {
		return SearchResult{}, err
	}

	result := SearchResult{
		Total: response.Response.NumFound,
		Start: response.Response.Start,
	}
	for _, doc := range response.Response.Docs {
		if doc.Group == "" || doc.Artifact == "" {
			continue
		}
		result.Artifacts = append(result.Artifacts, Artifact{
			GroupID:       doc.Group,
			ArtifactID:    doc.Artifact,
			LatestVersion: doc.LatestVersion,
			Packaging:     doc.Packaging,
			VersionCount:  doc.VersionCount,
			Updated:       millisToTime(doc.Timestamp),
			Repository:    doc.Repository,
		})
	}
	// The Solr endpoint ignores the `sort` parameter, so order the page here.
	sort.Slice(result.Artifacts, func(i, j int) bool {
		a, b := result.Artifacts[i], result.Artifacts[j]
		if a.Updated.Equal(b.Updated) {
			return a.Coordinates() < b.Coordinates()
		}
		return a.Updated.After(b.Updated)
	})
	return result, nil
}

// Metadata reads maven-metadata.xml, which is newer than the Solr search index.
// Gradle plugin markers fall back to the plugin portal when they are not on
// Maven Central.
func (c *Client) Metadata(ctx context.Context, group, artifact string) (Metadata, error) {
	meta, err := c.metadataFrom(ctx, c.RepositoryURL, group, artifact)
	if err != nil && c.PluginRepositoryURL != "" && strings.HasSuffix(artifact, ".gradle.plugin") {
		if pluginMeta, pluginErr := c.metadataFrom(ctx, c.PluginRepositoryURL, group, artifact); pluginErr == nil {
			return pluginMeta, nil
		}
	}
	return meta, err
}

func (c *Client) metadataFrom(ctx context.Context, repositoryURL, group, artifact string) (Metadata, error) {
	segments := strings.Split(group, ".")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	endpoint := strings.TrimRight(repositoryURL, "/") + "/" +
		strings.Join(segments, "/") + "/" + url.PathEscape(artifact) + "/maven-metadata.xml"

	body, err := c.get(ctx, endpoint)
	if err != nil {
		return Metadata{}, err
	}
	var document metadataDocument
	if err := xml.Unmarshal(body, &document); err != nil {
		return Metadata{}, fmt.Errorf("decode maven-metadata.xml: %w", err)
	}

	versions := document.Versioning.Versions
	for i, j := 0, len(versions)-1; i < j; i, j = i+1, j-1 {
		versions[i], versions[j] = versions[j], versions[i]
	}
	return Metadata{
		Latest:   document.Versioning.Latest,
		Release:  document.Versioning.Release,
		Versions: versions,
	}, nil
}

type searchDoc struct {
	Group         string `json:"g"`
	Artifact      string `json:"a"`
	LatestVersion string `json:"latestVersion"`
	Packaging     string `json:"p"`
	VersionCount  int    `json:"versionCount"`
	Timestamp     int64  `json:"timestamp"`
	Repository    string `json:"repositoryId"`
}

type solrEnvelope[T any] struct {
	ResponseHeader struct {
		Status int `json:"status"`
	} `json:"responseHeader"`
	Response struct {
		NumFound int `json:"numFound"`
		Start    int `json:"start"`
		Docs     []T `json:"docs"`
	} `json:"response"`
}

type metadataDocument struct {
	Versioning struct {
		Latest   string   `xml:"latest"`
		Release  string   `xml:"release"`
		Versions []string `xml:"versions>version"`
	} `xml:"versioning"`
}

func (c *Client) get(ctx context.Context, endpoint string) ([]byte, error) {
	for attempt := 0; attempt < 2; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("Accept", "application/json, application/xml")
		request.Header.Set("User-Agent", "mvn-central-search/0.1")

		response, err := c.HTTP.Do(request)
		if err != nil {
			if attempt == 0 {
				continue
			}
			return nil, err
		}

		body, readErr := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		response.Body.Close()
		if readErr != nil {
			return nil, readErr
		}

		// Central occasionally throttles; one short retry keeps the TUI usable.
		if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
			if attempt == 0 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(200 * time.Millisecond):
					continue
				}
			}
		}
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("Maven Central returned %s for %s", response.Status, endpoint)
		}
		return body, nil
	}
	return nil, fmt.Errorf("Maven Central request failed for %s", endpoint)
}

func checkStatus(status int) error {
	if status != 0 {
		return fmt.Errorf("Maven Central reported status %d", status)
	}
	return nil
}

// quoteTerm escapes a term and quotes it so user input cannot inject Solr syntax.
func quoteTerm(term string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(strings.TrimSpace(term))
	return `"` + escaped + `"`
}

func buildQuery(query string) string {
	terms := strings.Fields(query)
	for i, term := range terms {
		terms[i] = quoteTerm(term)
	}
	return strings.Join(terms, " ")
}

func millisToTime(ms int64) time.Time {
	if ms <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
