package repository

import (
	"errors"
	"path/filepath"
	"testing"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	repo, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return repo
}

func TestOpenMigratesSchema(t *testing.T) {
	repo := testRepo(t)

	if !repo.db.Migrator().HasTable("notes") {
		t.Fatal("notes table not migrated")
	}
}

func TestOpenAppliesPragmas(t *testing.T) {
	repo, err := Open(filepath.Join(t.TempDir(), "sub", "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := repo.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})

	var mode string
	if err := repo.db.Raw("PRAGMA journal_mode").Scan(&mode).Error; err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q (err %v), want wal", mode, err)
	}
	var fk int
	if err := repo.db.Raw("PRAGMA foreign_keys").Scan(&fk).Error; err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d (err %v), want 1", fk, err)
	}
}

func TestNotesRoundTrip(t *testing.T) {
	repo := testRepo(t)
	ctx := t.Context()

	first, err := repo.CreateNote(ctx, "first")
	if err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	if first.ID == 0 || first.CreatedAt.IsZero() {
		t.Fatalf("CreateNote = %+v, want ID and CreatedAt set", first)
	}
	if _, err := repo.CreateNote(ctx, "second"); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	notes, err := repo.ListNotes(ctx)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(notes) != 2 || notes[0].Body != "second" || notes[1].Body != "first" {
		t.Fatalf("ListNotes = %+v, want second then first", notes)
	}

	if err := repo.DeleteNote(ctx, first.ID); err != nil {
		t.Fatalf("DeleteNote: %v", err)
	}
	notes, err = repo.ListNotes(ctx)
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(notes) != 1 || notes[0].Body != "second" {
		t.Fatalf("ListNotes after delete = %+v, want only second", notes)
	}
}

func TestListNotesEmptyIsNotNil(t *testing.T) {
	repo := testRepo(t)

	notes, err := repo.ListNotes(t.Context())
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if notes == nil {
		t.Fatal("ListNotes = nil, want an empty slice so the JSON is []")
	}
}

func TestDeleteMissingNoteIsNotFound(t *testing.T) {
	repo := testRepo(t)

	if err := repo.DeleteNote(t.Context(), 42); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteNote = %v, want ErrNotFound", err)
	}
}
