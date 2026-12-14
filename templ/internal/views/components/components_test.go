package components

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(t.Context(), &sb); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return sb.String()
}

func TestAlert(t *testing.T) {
	tests := []struct {
		level Level
		want  string
	}{
		{LevelInfo, `class="alert alert-info `},
		{LevelSuccess, `class="alert alert-success `},
		{LevelWarning, `class="alert alert-warning `},
		{LevelError, `class="alert alert-error mt-2"`},
	}
	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			p := AlertProps{Level: tt.level, Message: "<hi>"}
			if tt.level == LevelError {
				p.Class = "mt-2"
			}

			html := render(t, Alert(p))

			if !strings.Contains(html, tt.want) || !strings.Contains(html, "&lt;hi&gt;") || !strings.Contains(html, `role="alert"`) {
				t.Fatalf("Alert = %s, want %s and the escaped message", html, tt.want)
			}
		})
	}
}

func TestToasts(t *testing.T) {
	if html := render(t, Toasts(nil)); !strings.Contains(html, `id="toasts"`) || strings.Contains(html, "alert") {
		t.Fatalf("Toasts(nil) = %s, want an empty container", html)
	}
	html := render(t, Toasts(&Toast{Level: LevelSuccess, Message: "Saved."}))
	if !strings.Contains(html, "alert-success") || !strings.Contains(html, "Saved.") {
		t.Fatalf("Toasts(flash) = %s, want the flash alert", html)
	}
}

func TestField(t *testing.T) {
	plain := render(t, Field(FieldProps{ID: "title", Name: "title", Label: "Title", Value: "v"}))
	if !strings.Contains(plain, `<input id="title" name="title" value="v" class="input w-full">`) || strings.Contains(plain, "aria-invalid") {
		t.Fatalf("Field = %s, want a valid input", plain)
	}

	invalid := render(t, Field(FieldProps{ID: "body", Name: "body", Label: "Body", Error: "Required.", Multiline: true}))
	for _, want := range []string{`<label class="fieldset-legend" for="body">Body</label>`, `class="textarea w-full textarea-error"`, `aria-invalid="true"`, `aria-describedby="body-error"`, `<p id="body-error" class="label text-error">Required.</p>`} {
		if !strings.Contains(invalid, want) {
			t.Fatalf("Field = %s, want %s", invalid, want)
		}
	}
}

func TestConfirmModal(t *testing.T) {
	html := render(t, ConfirmModal(ConfirmModalProps{
		ID:           "delete-1",
		TriggerLabel: "Delete",
		TriggerAria:  "Delete note: x",
		Title:        "Delete this note?",
		ConfirmLabel: "Delete",
		ConfirmAttrs: templ.Attributes{"hx-delete": "/notes/1"},
	}))

	for _, want := range []string{
		`data-dialog-open="delete-1" aria-label="Delete note: x"`,
		`<dialog id="delete-1" class="modal" aria-labelledby="delete-1-title">`,
		`<h3 id="delete-1-title"`,
		`<form method="dialog"><button type="submit" class="btn">Cancel</button></form>`,
		`hx-delete="/notes/1"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("ConfirmModal = %s, want %s", html, want)
		}
	}
	if strings.Contains(html, `class="py-4"`) {
		t.Fatal("an empty message rendered a paragraph")
	}
}
