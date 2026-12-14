package static

import (
	"testing"
	"testing/fstest"
)

func TestEntry(t *testing.T) {
	assets := fstest.MapFS{".vite/manifest.json": {Data: []byte(`{"src/islands/main.tsx":{"file":"assets/main-abc.js"}}`)}}
	got, err := Entry(assets, "src/islands/main.tsx")
	if err != nil {
		t.Fatal(err)
	}
	if got != "assets/main-abc.js" {
		t.Errorf("Entry = %q, want assets/main-abc.js", got)
	}
	if _, err := Entry(assets, "missing.ts"); err == nil {
		t.Error("Entry(missing) returned no error")
	}
}
