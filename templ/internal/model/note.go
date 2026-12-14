// Package model holds the types stored in the database and sent as JSON.
package model

import "time"

// Note is a short piece of text.
type Note struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Body      string    `gorm:"not null" json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}
