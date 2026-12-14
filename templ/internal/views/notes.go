package views

import (
	"strconv"

	"github.com/jwhumphries/app-base/templ/internal/model"
)

// NotesVM is the view model of NotesPage.
type NotesVM struct {
	Page
	Notes []model.Note
	Form  NoteFormProps
}

// NoteFormProps is the create form's state: the submitted body and its
// validation error.
type NoteFormProps struct {
	Body  string
	Error string
}

// NotesChanged is the body event that refreshes NoteList.
const NotesChanged = "notes-changed"

func noteCount(n int) string {
	if n == 1 {
		return "1 note"
	}
	return strconv.Itoa(n) + " notes"
}

func noteURL(id uint) string {
	return "/notes/" + strconv.FormatUint(uint64(id), 10)
}

func deleteDialogID(id uint) string {
	return "delete-note-" + strconv.FormatUint(uint64(id), 10)
}
