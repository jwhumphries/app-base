package views

import (
	"bytes"
	"strings"
	"testing"
)

func TestIndexIncludesScript(t *testing.T) {
	var buf bytes.Buffer
	if err := Index("/static/assets/main.js").Render(t.Context(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `src="/static/assets/main.js"`) {
		t.Errorf("rendered %q, want the script src", buf.String())
	}
}
