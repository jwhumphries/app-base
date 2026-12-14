package views

import "net/http"

// ErrorVM is the view model of ErrorPage.
type ErrorVM struct {
	Page
	Status  int
	Message string
}

// Heading is the status text, or a generic one for a zero status.
func (vm ErrorVM) Heading() string {
	if text := http.StatusText(vm.Status); text != "" {
		return text
	}
	return "Something went wrong"
}

// NotFoundVM is the view model of NotFoundPage.
type NotFoundVM struct {
	Page
}
