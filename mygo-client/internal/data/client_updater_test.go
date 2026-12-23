package data

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCheckClientUpdate403FallsBackToWebManifest(t *testing.T) {
	platform := clientUpdatePlatform()
	manifest := ClientUpdateManifest{
		Schema:      1,
		Version:     "v0.1.10",
		Platform:    platform,
		Package:     "client-update-" + platform + "-v0.1.10.zip",
		PackageSHA:  strings.Repeat("a", 64),
		PackageSize: 12345,
	}
	manifestBytes, _ := json.Marshal(manifest)

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Host, "api.github.com") {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Status:     "403 Forbidden",
					Body:       io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`)),
					Header:     make(http.Header),
				}, nil
			}
			if strings.HasSuffix(req.URL.Path, "/download/client-update-"+platform+".json") {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(string(manifestBytes))),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Status:     "404 Not Found",
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}

	got, err := CheckClientUpdate(context.Background(), "v0.1.8", client)
	if err != nil {
		t.Fatalf("expected web fallback to succeed on 403, got err: %v", err)
	}
	if got.Version != "v0.1.10" {
		t.Fatalf("version = %q, want v0.1.10", got.Version)
	}
	if got.Manifest == nil || !strings.HasSuffix(got.AssetURL, "/download/"+manifest.Package) {
		t.Fatalf("expected manifest and package URL, got %+v", got)
	}
}

func TestCheckClientUpdate403FallsBackToWebTagRedirect(t *testing.T) {
	webLatest := deriveWebReleaseLatestURL(DefaultClientReleaseAPI)
	tagLocation := strings.TrimSuffix(webLatest, "/latest") + "/tag/v0.1.10"

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Host, "api.github.com") {
				return &http.Response{
					StatusCode: http.StatusForbidden,
					Status:     "403 Forbidden",
					Body:       io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`)),
					Header:     make(http.Header),
				}, nil
			}
			if strings.Contains(req.URL.Path, "/download/") {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Status:     "404 Not Found",
					Body:       io.NopCloser(strings.NewReader("")),
					Header:     make(http.Header),
				}, nil
			}
			hdr := make(http.Header)
			hdr.Set("Location", tagLocation)
			return &http.Response{
				StatusCode: http.StatusFound,
				Status:     "302 Found",
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     hdr,
			}, nil
		}),
	}

	got, err := CheckClientUpdate(context.Background(), "v0.1.9", client)
	if err != nil {
		t.Fatalf("expected redirect fallback to succeed, got err: %v", err)
	}
	if got.Version != "v0.1.10" || got.Manifest != nil {
		t.Fatalf("expected tag v0.1.10 without manifest, got %+v", got)
	}
}
