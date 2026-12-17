package main

import (
	"dagger/app-base/internal/dagger"
)

// Fmt applies gofmt and goimports (with the app's golangci-lint formatter
// settings), templ fmt when templ is on, and prettier unless hugoDir is set. Export or apply the
// returned changeset.
func (m *AppBase) Fmt() *dagger.Changeset {
	goCtr := m.withGoSource(dag.Container().From(lintImage), false).
		WithExec([]string{"golangci-lint", "fmt", "-E", "gofmt", "-E", "goimports"})
	if m.Templ {
		goCtr = goCtr.WithExec([]string{"go", "tool", "templ", "fmt", "."})
	}
	goOut := goCtr.Directory(srcDir).Filter(dagger.DirectoryFilterOpts{
		Include: []string{"**/*.go", "**/*.templ"},
		Exclude: []string{"**/*_templ.go"},
	})
	after := m.Source.WithDirectory(".", goOut)
	if m.HugoDir == "" {
		feOut := m.BunBase().
			WithExec([]string{"bun", "run", "format"}).
			Directory(srcDir + "/" + m.FrontendDir).
			WithoutDirectory("node_modules")
		after = after.WithDirectory(m.FrontendDir, feOut)
	}
	return after.Changes(m.Source)
}
