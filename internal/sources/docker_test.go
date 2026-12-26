package sources

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDockerHubParse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := dockerTagResponse{
			Results: []dockerTagResult{
				{Name: "version-1.5.3", LastUpdated: "2024-01-01"},
				{Name: "version-1.5.3-ls123", LastUpdated: "2024-01-02"},
				{Name: "latest", LastUpdated: "2024-01-03"},
				{Name: "1.4.0", LastUpdated: "2024-01-04"},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	d := &DockerHub{client: server.Client()}
	originalURL := dockerHubAPI
	dockerHubAPI = server.URL
	defer func() { dockerHubAPI = originalURL }()

	tags, err := d.Fetch()
	if err != nil {
		t.Fatalf("Fetch() error: %v", err)
	}

	if len(tags) != 2 {
		t.Fatalf("expected 2 tags, got %d: %+v", len(tags), tags)
	}

	if tags[0].Version != "1.5.3" {
		t.Errorf("expected version 1.5.3, got %s", tags[0].Version)
	}
	if tags[1].Version != "1.4.0" {
		t.Errorf("expected version 1.4.0, got %s", tags[1].Version)
	}
}

func TestDockerHubEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := dockerTagResponse{}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	d := &DockerHub{client: server.Client()}
	originalURL := dockerHubAPI
	dockerHubAPI = server.URL
	defer func() { dockerHubAPI = originalURL }()

	tags, err := d.Fetch()
	if err != nil {
		t.Fatalf("Fetch() error: %v", err)
	}

	if len(tags) != 0 {
		t.Errorf("expected 0 tags, got %d", len(tags))
	}
}

func TestDockerHubName(t *testing.T) {
	d := NewDockerHub()
	if d.Name() != "docker" {
		t.Errorf("expected docker, got %s", d.Name())
	}
}

func TestDockerHubHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	d := &DockerHub{client: server.Client()}
	originalURL := dockerHubAPI
	dockerHubAPI = server.URL
	defer func() { dockerHubAPI = originalURL }()

	_, err := d.Fetch()
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

func TestDockerHubBadJSON(t *testing.T) {
	// A body that is not valid JSON drives the decode error branch.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer server.Close()

	originalURL := dockerHubAPI
	dockerHubAPI = server.URL
	defer func() { dockerHubAPI = originalURL }()

	d := NewDockerHub()
	if _, err := d.Fetch(); err == nil {
		t.Error("expected a decode error for invalid JSON")
	}
}

func TestDockerHubSkipsNoiseAndZeroVersions(t *testing.T) {
	// Noise tags and versions whose first numeric part is zero must be
	// filtered, which drives the continue branches.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":3,"next":"","results":[
			{"name":"latest","last_updated":"2024-01-01T00:00:00Z"},
			{"name":"version-0.13.19","last_updated":"2024-01-02T00:00:00Z"},
			{"name":"version-1.0.0","last_updated":"2024-01-03T00:00:00Z"}
		]}`))
	}))
	defer server.Close()

	originalURL := dockerHubAPI
	dockerHubAPI = server.URL
	defer func() { dockerHubAPI = originalURL }()

	tags, err := NewDockerHub().Fetch()
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(tags) != 1 || tags[0].Version != "1.0.0" {
		t.Errorf("expected only 1.0.0, got %+v", tags)
	}
}
