package repository

import (
	"context"
	"fmt"

	"github.com/jwhumphries/app-base/templ/internal/model"
)

// ListNotes returns every note, newest first.
func (r *Repo) ListNotes(ctx context.Context) ([]model.Note, error) {
	notes := []model.Note{}
	if err := r.db.WithContext(ctx).Order("created_at DESC, id DESC").Find(&notes).Error; err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	return notes, nil
}

// CreateNote stores a new note and returns it with its ID and timestamp.
func (r *Repo) CreateNote(ctx context.Context, body string) (model.Note, error) {
	note := model.Note{Body: body}
	if err := r.db.WithContext(ctx).Create(&note).Error; err != nil {
		return model.Note{}, fmt.Errorf("create note: %w", err)
	}
	return note, nil
}

// DeleteNote removes a note, or returns ErrNotFound.
func (r *Repo) DeleteNote(ctx context.Context, id uint) error {
	res := r.db.WithContext(ctx).Delete(&model.Note{}, id)
	if res.Error != nil {
		return fmt.Errorf("delete note: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
