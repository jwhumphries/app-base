# Conventions

The owner's rules for app-base apps. **Lint** names the rule that fails
`task check`; **judgement** rules have no checker, with the reason why.
Configs: `.golangci.yml`, `frontend/eslint.config.js`,
`frontend/tsconfig.json` (shared by both flavors) and the templ flavor's
`internal/views/views_conventions_test.go`.

## Go

### Layout and wiring

| Rule | Enforced by |
|---|---|
| No `init()`; `newRootCmd()` builds the cobra tree | lint: `gochecknoinits` |
| No package-level variables outside `version/` and tests | lint: `gochecknoglobals` |
| `cmd/<app>/` stays thin: cobra root, `runServer`, `newServer` (the one route table, built by tests) | judgement: file roles are not machine-checkable |
| Flat `internal/` packages named for what they hold (`handlers`, `repository`, `model`, `config`, `static`, `views`); no `service/` | judgement: naming |
| Interfaces only with two real implementations, in the owning package | judgement: no linter counts implementations |
| Handler dependencies: one `handlers.API` struct built as a literal | judgement: `exhaustruct` was rejected as noise |
| `ctx context.Context` first on every I/O method; repository uses `db.WithContext(ctx)` | lint (partial): `contextcheck`, `noctx` for outbound requests; parameter order is judgement |
| Server runs through `echo.StartConfig{...}.Start(ctx, e)`; no hand-written shutdown | judgement: not configured in forbidigo |
| `/healthz` returns `{"status":"ok"}`; unknown `/api/*` is a JSON 404 | judgement, covered by the template's tests |
| Version comes from `-X <module>/version.Version` and cobra's `--version` | judgement, covered by `server_test.go` |
| Module path `github.com/jwhumphries/<app>`; local imports grouped last | lint (grouping only): `goimports` `local-prefixes` |

### Errors

| Rule | Enforced by |
|---|---|
| stdlib `errors` and `fmt.Errorf("...: %w", err)` only | lint: `depguard` (`github.com/pkg/errors`) |
| `errors.Is` / `errors.As`, never `==` or type assertions | lint: `errorlint` |
| Sentinels `ErrX`, types `XError` | lint: `errname` |
| `errors.New` when there are no format args | lint: `perfsprint` |
| No nil return after a non-nil error | lint: `nilerr` |
| Wrap messages are lowercase, say what was being done, never "failed to" | lint (partial): `revive` `error-strings`; wording is judgement |
| One central error handler maps errors to responses and logs every 5xx with its cause; handlers return errors or 4xx `echo.NewHTTPError` | judgement: the handler's argument is invisible to lint |
| `internal/repository` maps storage errors to its own `ErrNotFound` / `ErrConflict` | lint: `depguard` `gorm-only-in-repository` keeps gorm out of every other package |

### Logging, config, I/O

| Rule | Enforced by |
|---|---|
| `log/slog` only; no logrus, std `log`, `fmt.Print*`, `print` | lint: `depguard`, `forbidigo` |
| One injected `*slog.Logger`; key/value pairs, static lowercase messages, camelCase keys, no `time`/`level`/`msg`/`source` keys | lint: `sloglint` (`no-global: all`, `kv-only`, `static-msg`, `msg-style`, `key-naming-case`, `forbidden-keys`) |
| Only `main` calls `os.Exit` | lint: `forbidigo` (excluded in `cmd/*/main.go`) |
| viper and the environment are read only in `internal/config`, once, into a typed, validated `Config`; env prefix is the app name in UPPER_SNAKE | lint: `forbidigo` (`viper.Get*`, `os.Getenv`, `os.LookupEnv`) and `depguard` `no-cli-in-internal` (viper, cobra) |
| Outbound HTTP: `http.NewRequestWithContext`, a client with a timeout, bodies closed | lint: `forbidigo` (`http.Get`, `http.DefaultClient`), `noctx`, `bodyclose` |
| Passwords: argon2id; sessions: random token in an `HttpOnly`, `SameSite=Lax` cookie, SHA-256 stored server-side; both come from `app-base/auth` (`auth/README.md`) | lint (partial): `depguard` bans bcrypt; the session model is judgement |
| CSRF is Echo's `Sec-Fetch-Site` check, no tokens | judgement: middleware wiring |
| `//nolint` names the linter and gives a reason | lint: `nolintlint` |
| Switches over enums are exhaustive (`default` counts) | lint: `exhaustive` |
| gosec findings are fixed or carry a reasoned nolint | lint: `gosec` (G104 off: errcheck covers it) |
| `io/ioutil` is gone | lint: `depguard` |
| Runtime file I/O goes through an injected `afero.Fs` (`afero.NewOsFs()` from `main`, `afero.NewMemMapFs()` in tests), never `os` or `filepath.Glob`/`Walk`; embedded assets stay `fs.FS`; raw `os` only where afero cannot do the job, with a reasoned `//nolint:forbidigo` | lint: `forbidigo` |

### Tests

| Rule | Enforced by |
|---|---|
| stdlib `testing` only: no testify, gomock | lint: `depguard` (ReadWillBe exempt while it converts) |
| Helpers take `t` first and call `t.Helper()` | lint: `thelper` |
| `t.TempDir()`, `t.Context()`, `t.Chdir()` over the os and context versions | lint: `usetesting` |
| `t.Setenv` over `os.Setenv` | judgement: `usetesting` `os-setenv` is not enabled |
| Real sqlite per test through `repository.Open(":memory:")`; seed rows with small helpers | judgement: test design |
| Handler tests go through the router (`e.ServeHTTP`); one `server_test.go` covers the full middleware stack | judgement: test design |
| Hand-written fakes for side-effect boundaries only; no mock generators, golden files or `t.Parallel` | lint (partial): `depguard` bans gomock; the rest is judgement |
| `-race` on | `dagger check` (`race` defaults to true) |

## React and TypeScript

| Rule | Enforced by |
|---|---|
| No default exports (config and `.d.ts` files exempt) | lint: `no-restricted-exports` |
| String-literal unions, not enums | lint: `no-restricted-syntax` (`TSEnumDeclaration`) |
| `interface` for object shapes | lint: `@typescript-eslint/consistent-type-definitions` |
| Separate `import type` lines | lint: `@typescript-eslint/consistent-type-imports`, `no-import-type-side-effects` |
| No `any`; strict type-checked rules | lint: `typescript-eslint` `strictTypeChecked`, `stylisticTypeChecked` |
| Exhaustive switches over unions | lint: `@typescript-eslint/switch-exhaustiveness-check` |
| `fetch` only in `src/api/` | lint: `no-restricted-globals` |
| `useQuery`, `useMutation`, `useSuspenseQuery` only in `src/api/` | lint: `no-restricted-imports` |
| Import from `react-router`, never `react-router-dom` | lint: `no-restricted-imports` |
| Hooks rules | lint: `react-hooks` `recommended-latest` (owns the hook rules; the `@eslint-react` ports are off) |
| React correctness, no index keys, explicit button `type` | lint: `@eslint-react` `recommended-type-checked`, `no-array-index-key`, `dom-no-missing-button-type` |
| Accessibility | lint: `jsx-a11y-x` `recommended` |
| TanStack Query usage | lint: `@tanstack/eslint-plugin-query` `flat/recommended` |
| Fast-refresh-safe modules | lint: `react-refresh` `vite` |
| `eqeqeq`; no `console.log` | lint: `eqeqeq`, `no-console` |
| No focused or skipped tests | lint: `vitest/no-focused-tests`, `vitest/no-disabled-tests` |
| Zero warnings | lint: `eslint . --max-warnings 0` |
| `strict`, `noUncheckedIndexedAccess`, `noImplicitOverride`, no unused code | typecheck: `tsconfig.json` |
| Vitest functions are imported, not global | typecheck: Vitest `globals` is off |
| Prettier formats everything, run on its own | `format:check` (`eslint-config-prettier` only turns off clashing rules) |
| Server data lives only in TanStack Query; no state library | judgement: copying query data into state is not detectable |
| API types hand-written in `src/api/types.ts`, matching Go `json` tags | judgement: no generator yet |
| `react-router` 8 declarative mode with a not-found route and an error boundary | judgement: structure |
| Plain controlled forms; no react-hook-form or zod | judgement: dependency choice |
| Modals open with `dialog.showModal()` | judgement: DOM API choice |
| Tests on happy-dom; stub `fetch` with real `Response` objects; no MSW | judgement: test design |
| Exact dependency pins, `bun.lock` committed, `packageManager` set | judgement: Renovate moves versions |
| Uniform scripts: `dev`, `build`, `typecheck`, `lint`, `format`, `format:check`, `test` | judgement; the Dagger module calls them by name |

## templ, htmx and islands

The templ flavor's `internal/views/views_conventions_test.go` runs in
`go test`, so it gates `task check` like lint.

| Rule | Enforced by |
|---|---|
| `.templ` files hold only templ declarations; Go goes in a sibling `.go` file | test: `TestTemplRules` |
| No templ `script` or `css` blocks, no `<script>` tags, no CDN assets | test: `TestTemplRules` |
| Asset URLs come from the Vite manifest (`static.Tags`), never `/static/...` literals | test: `TestTemplRules` |
| No `templ.Raw` | test: `TestTemplRules` |
| Class names are full literals (`templ.KV` for conditions), DaisyUI 5 names only | test: `TestTemplRules` |
| Island props are typed Go structs; islands render through their typed constructor | test: `TestTemplRules` |
| Render errors are returned, never dropped | test: `TestTemplRules` |
| A component that renders `@Layout` is named `XPage` and has a render test | test: `TestPagesAreNamedPageAndTested` |
| `views/components` imports only templ and the standard library | test: `TestComponentsImportNothingInternal` |
| `templ fmt` clean | Dagger: `templ-fmt` check |
| One flat `internal/views` package, one file per feature | judgement: layout |
| Each page takes one view model embedding `views.Page`; no app data read from context | judgement: data flow |
| The render helper renders into a buffer, then writes status and body | judgement: one helper in `handlers` |
| Same URL serves the page or the fragment; handlers do not branch on `HX-Request` except the error handler | judgement: routing |
| Mutations answer 303 or `HX-Location`; validation errors re-render the form with 422 | judgement: response shape |
| htmx is a bun dependency imported by the Vite entry | test (partial): no-CDN rule; the import is judgement |
| Islands are `<react-island>` elements that mount and unmount themselves; one eager entry, a lazy chunk per island | judgement: architecture |
| Use an island only for client state htmx cannot express | judgement: design |
| Web push and PWA are opt-in recipes, off in the template | judgement: scope |
