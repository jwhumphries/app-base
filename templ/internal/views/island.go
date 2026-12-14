package views

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/a-h/templ"
)

// NoteDuplicateProps mirrors NoteDuplicateProps in
// frontend/src/islands/NoteDuplicate.tsx.
type NoteDuplicateProps struct {
	Body string `json:"body"`
}

// NoteDuplicate is the island that copies a note through the JSON API.
func NoteDuplicate(props NoteDuplicateProps, fallback templ.Component) templ.Component {
	return island("NoteDuplicate", props, fallback)
}

// island renders <react-island> with JSON props around a no-JS fallback,
// which React replaces once the island mounts.
func island(name string, props any, fallback templ.Component) templ.Component {
	if fallback == nil {
		return failed(fmt.Errorf("island %s: a no-JS fallback is required", name))
	}
	b, err := json.Marshal(props)
	if err != nil {
		return failed(fmt.Errorf("island %s props: %w", name, err))
	}
	return islandElement(name, string(b), fallback)
}

func failed(err error) templ.Component {
	return templ.ComponentFunc(func(context.Context, io.Writer) error { return err })
}
