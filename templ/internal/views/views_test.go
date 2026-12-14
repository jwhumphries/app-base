package views

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/jwhumphries/app-base/templ/internal/model"
	"github.com/jwhumphries/app-base/templ/internal/views/components"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(t.Context(), &sb); err != nil {
		t.Fatalf("Render: %v", err)
	}
	return sb.String()
}

func mustContain(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(html, want) {
			t.Fatalf("output does not contain %q:\n%s", want, html)
		}
	}
}

func mustNotContain(t *testing.T, html string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(html, u) {
			t.Fatalf("output contains %q:\n%s", u, html)
		}
	}
}

func populatedPage() Page {
	return Page{
		Meta:  Meta{Title: "Notes", Description: "All the notes", Canonical: "https://example.com/notes", NoIndex: true},
		Nav:   NavNotes,
		Flash: &components.Toast{Level: components.LevelSuccess, Message: "Saved."},
		Assets: templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, `<script type="module" src="/static/assets/main-x.js"></script>`)
			return err
		}),
	}
}

func TestLayout(t *testing.T) {
	html := render(t, NotesPage(NotesVM{Page: populatedPage()}))

	mustContain(t, html,
		"<title>Notes · Blank Slate</title>",
		`<meta name="description" content="All the notes">`,
		`<link rel="canonical" href="https://example.com/notes">`,
		`<meta name="robots" content="noindex">`,
		`src="/static/assets/main-x.js"`,
		`class="menu-active" aria-current="page"`,
		`id="toasts"`, "Saved.", "alert-success",
	)
}

func TestNotesPageZeroValue(t *testing.T) {
	html := render(t, NotesPage(NotesVM{}))

	mustContain(t, html, "<!doctype html>", "<title>Blank Slate</title>", `id="note-form"`, "No notes yet.", "0 notes", `id="toasts"`)
	mustNotContain(t, html, "<script", `name="description"`, "aria-current", "alert-")
}

func TestNotesPagePopulated(t *testing.T) {
	vm := NotesVM{
		Page: populatedPage(),
		Notes: []model.Note{
			{ID: 7, Body: "buy <milk>", CreatedAt: time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)},
			{ID: 3, Body: "call mum", CreatedAt: time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)},
		},
		Form: NoteFormProps{Body: "draft", Error: "Write something first."},
	}

	html := render(t, NotesPage(vm))

	mustContain(t, html,
		"2 notes",
		"buy &lt;milk&gt;",
		`datetime="2026-12-14T09:30:00Z"`, "14 Dec 2026 09:30",
		`hx-delete="/notes/7"`, `data-dialog-open="delete-note-7"`, `<dialog id="delete-note-7"`,
		`aria-label="Delete note: call mum"`,
		`<react-island data-name="NoteDuplicate" data-props="{&#34;body&#34;:&#34;buy \u003cmilk\u003e&#34;}">`,
		`<input type="hidden" name="body" value="buy &lt;milk&gt;">`,
		">draft</textarea>", "Write something first.",
	)
	mustNotContain(t, html, "<milk>")
}

func TestNoteListOne(t *testing.T) {
	html := render(t, NoteList([]model.Note{{ID: 1, Body: "only"}}))

	mustContain(t, html, `<section id="notes" hx-get="/notes" hx-trigger="notes-changed from:body" hx-swap="outerHTML">`, "1 note<")
	mustNotContain(t, html, "<html")
}

func TestErrorPage(t *testing.T) {
	zero := render(t, ErrorPage(ErrorVM{}))
	mustContain(t, zero, "<!doctype html>", "Something went wrong", `href="/"`)

	html := render(t, ErrorPage(ErrorVM{Page: populatedPage(), Status: 400, Message: "invalid note id"}))
	mustContain(t, html, "<h1 class=\"text-3xl font-bold\">Bad Request</h1>", "invalid note id")
}

func TestNotFoundPage(t *testing.T) {
	zero := render(t, NotFoundPage(NotFoundVM{}))
	mustContain(t, zero, "<!doctype html>", "Page not found")

	html := render(t, NotFoundPage(NotFoundVM{Page: Page{Meta: Meta{Title: "Not found", NoIndex: true}}}))
	mustContain(t, html, "<title>Not found · Blank Slate</title>", `content="noindex"`)
}

func TestIslandNeedsAFallback(t *testing.T) {
	err := NoteDuplicate(NoteDuplicateProps{Body: "x"}, nil).Render(t.Context(), io.Discard)

	if err == nil || !strings.Contains(err.Error(), "fallback is required") {
		t.Fatalf("Render error = %v, want the missing fallback reported", err)
	}
}

func TestIslandRendersFallbackInside(t *testing.T) {
	html := render(t, NoteDuplicate(NoteDuplicateProps{Body: "x"}, templ.Raw("<form>fallback</form>")))

	mustContain(t, html, `<react-island data-name="NoteDuplicate" data-props="{&#34;body&#34;:&#34;x&#34;}"><form>fallback</form></react-island>`)
}
