// Package components holds the hand-written DaisyUI wrappers. It imports
// only templ and the standard library.
package components

import "github.com/a-h/templ"

// Level is the severity of an alert or toast.
type Level string

// Levels map to DaisyUI alert variants.
const (
	LevelInfo    Level = "info"
	LevelSuccess Level = "success"
	LevelWarning Level = "warning"
	LevelError   Level = "error"
)

// Toast is one message on the toast channel. The same JSON is sent in a
// flash cookie, an HX-Trigger "toast" event and an island's toast() call.
type Toast struct {
	Level   Level  `json:"level"`
	Message string `json:"message"`
}

// AlertProps configures Alert.
type AlertProps struct {
	Level   Level
	Message string
	Class   string
}

// FieldProps configures Field: a labelled input or textarea with its
// validation error.
type FieldProps struct {
	ID        string
	Name      string
	Label     string
	Value     string
	Error     string
	Multiline bool
	Class     string
}

// ConfirmModalProps configures ConfirmModal. ConfirmAttrs go on the
// confirm button, typically hx-delete, hx-target and hx-swap.
type ConfirmModalProps struct {
	ID           string
	TriggerLabel string
	TriggerAria  string
	Title        string
	Message      string
	ConfirmLabel string
	ConfirmAttrs templ.Attributes
}
