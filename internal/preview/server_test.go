package preview

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestPublishedFilesExcludeMarkersAndListings(t *testing.T) {
	files := publishedFS{source: fstest.MapFS{
		"index.html":                  {Data: []byte("home")},
		".cress-output.json":          {Data: []byte("token")},
		"assets/file.txt":             {Data: []byte("asset")},
		"about/index.html":            {Data: []byte("about")},
		"listing/index.html/file.txt": {Data: []byte("not an index page")},
	}}
	for _, name := range []string{".cress-output.json", ".CRESS-OUTPUT.JSON", "assets", "listing"} {
		if file, err := files.Open(name); err == nil {
			t.Errorf("private marker or directory listing available: %s", name)
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{".", "index.html", "about", "assets/file.txt"} {
		file, err := files.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUnavailableServer(t *testing.T) {
	response := httptest.NewRecorder()
	(&pageServer{}).ServeHTTP(response, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/", nil,
	))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatal(response.Code)
	}
}
