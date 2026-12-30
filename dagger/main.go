// Shared checks, builds and releases for app-base Go + Vite apps.
//
// Apps consume it as a module in dagger.toml and set the
// constructor arguments below as customizations.
package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"dagger/app-base/internal/dagger"
)

type AppBase struct {
	Source      *dagger.Directory
	AppName     string
	CmdPath     string
	VersionVar  string
	FrontendDir string
	DistPath    string
	Templ       bool
	Race        bool
	Hook        []string
	GoInclude   []string
	HugoDir     string
	ChartDir    string
	DataDir     string
	ChownData   bool

	LitestreamDBVar string
}

func New(
	// App source; defaults to the git repository root.
	// +defaultPath="/"
	// +ignore=["**/node_modules", "**/dist", "!**/dist/.gitkeep", ".git", ".worktrees", ".claude", ".superpowers", ".dagger", ".task", "tmp", "bin", "data", "coverage", "**/*_templ.go", "**/.DS_Store", "**/.env"]
	source *dagger.Directory,
	// App name; defaults to the last element of the go.mod module path.
	// +optional
	appName string,
	// Main package; defaults to ./cmd/<appName>.
	// +optional
	cmdPath string,
	// Version variable, relative to the module path, stamped with -X.
	// +default="version.Version"
	versionVar string,
	// +default="frontend"
	frontendDir string,
	// Directory the Vite build writes and Go embeds.
	// +default="internal/static/dist"
	distPath string,
	// Run `go generate ./...` (templ) before compiling.
	// +optional
	templ bool,
	// Run Go tests with -race.
	// +default=true
	race bool,
	// Command run in the Go container after the frontend build and before
	// the Go build, e.g. "go,run,./cmd/app,ssg".
	// +optional
	hook []string,
	// Extra globs the Go checks and build need, such as go:embed inputs.
	// +optional
	goInclude []string,
	// Hugo site directory. When set, Hugo builds the site into distPath in
	// place of the Vite build, and check runs hugo-build instead of the bun
	// checks.
	// +optional
	hugoDir string,
	// +default="chart"
	chartDir string,
	// Directory created in the release image and owned by the app user.
	// +optional
	dataDir string,
	// Start the release image as root, chown dataDir, then drop to the app
	// user. For platforms that mount volumes root-owned.
	// +optional
	chownData bool,
	// Environment variable that holds the app's SQLite path, e.g.
	// MY_APP_DB_PATH. When set, the release image restores and continuously
	// replicates that database with Litestream.
	// +optional
	litestreamDbVar string,
) *AppBase {
	return &AppBase{
		Source:      source,
		AppName:     appName,
		CmdPath:     cmdPath,
		VersionVar:  versionVar,
		FrontendDir: frontendDir,
		DistPath:    distPath,
		Templ:       templ,
		Race:        race,
		Hook:        hook,
		GoInclude:   goInclude,
		HugoDir:     hugoDir,
		ChartDir:    chartDir,
		DataDir:     dataDir,
		ChownData:   chownData,

		LitestreamDBVar: litestreamDbVar,
	}
}

// Settings prints the resolved settings, for checking customizations.
func (m *AppBase) Settings(ctx context.Context) (string, error) {
	mod, err := m.modulePath(ctx)
	if err != nil {
		return "", err
	}
	name := m.name(mod)
	return fmt.Sprintf(
		"module=%s\nappName=%s\ncmdPath=%s\nversionVar=%s\nfrontendDir=%s\ndistPath=%s\ntempl=%t\nrace=%t\nhook=%s\ngoInclude=%s\nhugoDir=%s\nchartDir=%s\ndataDir=%s\nchownData=%t\nlitestreamDbVar=%s\n",
		mod, name, m.cmd(name), m.VersionVar, m.FrontendDir, m.DistPath, m.Templ, m.Race,
		strings.Join(m.Hook, ","), strings.Join(m.GoInclude, ","), m.HugoDir, m.ChartDir, m.DataDir, m.ChownData, m.LitestreamDBVar,
	), nil
}

func (m *AppBase) modulePath(ctx context.Context) (string, error) {
	gomod, err := m.Source.File("go.mod").Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	for line := range strings.Lines(gomod) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`), nil
		}
	}
	return "", fmt.Errorf("go.mod has no module line")
}

func (m *AppBase) name(module string) string {
	if m.AppName != "" {
		return m.AppName
	}
	return path.Base(module)
}

func (m *AppBase) cmd(name string) string {
	if m.CmdPath != "" {
		return m.CmdPath
	}
	return "./cmd/" + name
}
