package static

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const manifestJSON = `{
  "src/app.css": {"file": "assets/app-DZ.css", "src": "src/app.css", "isEntry": true},
  "_vendor.js": {"file": "assets/vendor-AA.js", "css": ["assets/vendor-CC.css"]},
  "src/islands/NoteDuplicate.tsx": {"file": "assets/NoteDuplicate-2U.js", "isDynamicEntry": true, "imports": ["src/main.ts"]},
  "src/main.ts": {"file": "assets/main-pZ.js", "src": "src/main.ts", "isEntry": true,
    "imports": ["_vendor.js"], "css": ["assets/main-BB.css"], "dynamicImports": ["src/islands/NoteDuplicate.tsx"]}
}`

func testBuild() fstest.MapFS {
	return fstest.MapFS{
		".vite/manifest.json":  {Data: []byte(manifestJSON)},
		"assets/main-pZ.js":    {Data: []byte("console.log(1)")},
		"assets/app-DZ.css":    {Data: []byte("body{}")},
		"assets/vendor-AA.js":  {Data: []byte("")},
		"assets/vendor-CC.css": {Data: []byte("")},
	}
}

func TestManifestTags(t *testing.T) {
	m, err := ReadManifest(testBuild())
	if err != nil {
		t.Fatalf("ReadManifest: %v", err)
	}

	got, err := m.Tags("src/app.css", "src/main.ts")
	if err != nil {
		t.Fatalf("Tags: %v", err)
	}

	want := `<link rel="stylesheet" href="/static/assets/app-DZ.css">` +
		`<link rel="stylesheet" href="/static/assets/main-BB.css">` +
		`<link rel="stylesheet" href="/static/assets/vendor-CC.css">` +
		`<link rel="modulepreload" href="/static/assets/vendor-AA.js">` +
		`<script type="module" src="/static/assets/main-pZ.js"></script>`
	if got != want {
		t.Errorf("Tags:\n got %s\nwant %s", got, want)
	}
}

func TestManifestTagsUnknownEntry(t *testing.T) {
	m, err := ReadManifest(testBuild())
	if err != nil {
		t.Fatalf("ReadManifest: %v", err)
	}

	if _, err := m.Tags("src/missing.ts"); err == nil || !strings.Contains(err.Error(), `"src/missing.ts"`) {
		t.Fatalf("Tags(missing) error = %v, want it to name the entry", err)
	}
}

func TestReadManifestWithoutBuild(t *testing.T) {
	_, err := ReadManifest(fstest.MapFS{".gitkeep": {}})

	if err == nil || !strings.Contains(err.Error(), "run task generate") {
		t.Fatalf("ReadManifest error = %v, want a hint to build the frontend", err)
	}
}

func TestDevTags(t *testing.T) {
	got := DevTags("src/app.css", "src/main.ts")

	want := `<script type="module" src="/static/@vite/client"></script>` +
		`<link rel="stylesheet" href="/static/src/app.css">` +
		`<script type="module" src="/static/src/main.ts"></script>`
	if got != want {
		t.Errorf("DevTags:\n got %s\nwant %s", got, want)
	}
}

func TestAssetHandler(t *testing.T) {
	h, err := AssetHandler(testBuild())
	if err != nil {
		t.Fatalf("AssetHandler: %v", err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/assets/main-pZ.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("GET asset = %d %q, want 200 and the file", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q, want immutable", got)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/assets/nope.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing asset = %d, want 404", rec.Code)
	}
}

func TestNotifyReload(t *testing.T) {
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
	}))
	t.Cleanup(srv.Close)

	if err := NotifyReload(t.Context(), srv.URL+"/__dev/reload"); err != nil {
		t.Fatalf("NotifyReload: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method = %s, want POST", gotMethod)
	}
}

func TestNotifyReloadRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	if err := NotifyReload(t.Context(), srv.URL); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("NotifyReload error = %v, want the 403 reported", err)
	}
}
