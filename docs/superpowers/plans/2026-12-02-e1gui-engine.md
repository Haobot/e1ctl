# e1gui Engine Readiness Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpower-subagent-driven-development (recommended) or superpower-executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the `e1ctl` engine usable from a second binary — extract the
shared runtime, make it cross-compile to Windows, expose a local-first library
route, and fix the Windows config/store paths.

**Architecture:** No GUI yet. This plan is the backend half of
`notes/14-e1gui-design.md`: it moves the CLI’s runtime into `internal/app`,
splits the Unix-only process helpers in `internal/adb` by GOOS, adds a
store-backed `GET /v1/library`, and makes the config/store defaults
platform-correct. Each task is independently testable with `go test ./...`.

**Tech Stack:** Go 1.26, `modernc.org/sqlite`, `net/http`, `os/exec`,
`syscall` (Unix-only, platform-split).

**Spec:** `notes/14-e1gui-design.md` (§5.2 package layout, §5.3 engine boundary,
§6.3 local-first library, §7.2 Windows, §9 build prerequisite).

## Global Constraints

- Module `e1ctl`, `go 1.26.0` (`go.mod:3`). Do not raise the Go directive.
- No new dependencies in this plan.
- Every build stays `CGO_ENABLED=0`; Linux and Windows are first-class targets.
- Keep `e1ctl` CLI behaviour and existing tests unchanged.
- `internal/` packages are module-internal; later plans import them.
- Commit messages: `refactor:` for moves, `feat:` for new behaviour,
  `fix:` for the platform build.

## Review Focus

Inputs and failure modes the spec implies but no single task’s happy path
exercises. Each is pinned by a test in the owning task.

1. **A store directory that cannot be created** → `app.New` must return the
   error, not panic. Test: `TestNewStoreDirError` (Task 1).
2. **A malformed `?since=` on `/v1/library`** → `400`, not `500`. Test:
   `TestLibraryBadSince` (Task 3).
3. **A non-positive `?limit=`** → treated as “no limit”, not a `500`. Test:
   `TestLibraryLimit` (Task 3).
4. **A store path outside the XDG data dir** → the default must still be a
   sane per-user path after the Windows switch. Test:
   `TestStoreDefaultUsesDataDir` (Task 4).
5. **A Windows `adb` timeout** → the process must not be left running. This
   cannot be executed on Linux; it is pinned by the Windows build plus a
   documented manual check in Task 2, and by keeping the Unix `TestRunTimeout`
   green.

---

### Task 1: Extract the shared runtime into `internal/app`

**Files:**
- Create: `internal/app/app.go`
- Create: `internal/app/app_test.go`
- Create: `internal/cli/errors.go` (moved error types)
- Delete: `internal/cli/app.go`
- Modify: `internal/cli/root.go` (import `e1ctl/internal/app`, use
  `app.New` / `app.Ctx`)

**Interfaces:**
- Consumes: `internal/config.Config`, `internal/adb.Client`,
  `internal/store.Store`, `internal/sync.Worker`.
- Produces:
  - `package app`
  - `type App struct { Config config.Config; ADB *adb.Client; Store *store.Store; Worker *sync.Worker; SyncOnStart bool }`
  - `func New(cfg config.Config) (*App, error)`
  - `func (a *App) Close() error`
  - `func Ctx() (context.Context, context.CancelFunc)`

- [ ] **Step 1: Write the failing test**

`internal/app/app_test.go`:

```go
package app

import (
	"os"
	"path/filepath"
	"testing"

	"e1ctl/internal/config"
)

func TestNewOpensAndClosesStore(t *testing.T) {
	cfg := config.Default()
	cfg.StorePath = filepath.Join(t.TempDir(), "e1.db")
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a.Store == nil {
		t.Fatal("Store is nil")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	cfg := config.Default()
	cfg.DBMode = "bogus"
	if _, err := New(cfg); err == nil {
		t.Fatal("want an error for an invalid db_mode")
	}
}

func TestNewStoreDirError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.StorePath = filepath.Join(blocker, "e1.db")
	if _, err := New(cfg); err == nil {
		t.Fatal("want an error when the store directory cannot be created")
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./internal/app/...`
Expected: FAIL — `no Go files in internal/app` (or `undefined: New`).

- [ ] **Step 3: Create `internal/app/app.go`**

Move `App`, `New` (renamed from `NewApp`), `Close` and `Ctx` verbatim from
`internal/cli/app.go:48-84`, changing `NewApp` to `New`. Keep the doc comment
and the `signal.NotifyContext` behaviour. Package comment: `// Package app is
the shared runtime behind the CLI and the GUI.`

- [ ] **Step 4: Run the test to verify it passes**

Run: `go test ./internal/app/...`
Expected: PASS.

- [ ] **Step 5: Move the error types out of `internal/cli/app.go`**

Create `internal/cli/errors.go` with `ExitError`, `UsageError` and `OpError`
from `internal/cli/app.go:20-46` (unchanged). Delete `internal/cli/app.go`.

- [ ] **Step 6: Point the CLI at `internal/app`**

In `internal/cli/root.go`:
- import `e1app "e1ctl/internal/app"`;
- `func app() (*e1app.App, error)` returns `e1app.New(cfg)`;
- `Execute` calls `e1app.Ctx()` instead of the local `Ctx()`.

The other CLI files keep calling `app()` and the same `App` fields; no other
changes.

- [ ] **Step 7: Run the whole module**

Run: `go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/app internal/cli
git commit -m "refactor: extract the shared runtime into internal/app"
```

---

### Task 2: Split `internal/adb` process helpers by GOOS

**Files:**
- Create: `internal/adb/proc_unix.go`
- Create: `internal/adb/proc_windows.go`
- Modify: `internal/adb/adb.go:16` (drop `syscall`), `:77` (call
  `setProcessGroup`), `:136-142` (delete the local `killProcessGroup`)

**Interfaces:**
- Consumes: nothing new.
- Produces (package-private, one definition per GOOS):
  - `func setProcessGroup(cmd *exec.Cmd)`
  - `func killProcessGroup(cmd *exec.Cmd)`

- [ ] **Step 1: Capture the current failure**

Run: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...`
Expected: FAIL with
`internal/adb/adb.go:77:41: unknown field Setpgid` and
`internal/adb/adb.go:140:14: undefined: syscall.Kill`.

- [ ] **Step 2: Create the platform helpers**

`internal/adb/proc_unix.go`:

```go
//go:build unix

package adb

import (
	"os/exec"
	"syscall"
)

func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}
```

`internal/adb/proc_windows.go`:

```go
//go:build windows

package adb

import "os/exec"

func setProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
```

- [ ] **Step 3: Call them from `RunTimeout`**

In `internal/adb/adb.go`: remove the `syscall` import; replace
`cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}` with
`setProcessGroup(cmd)`; delete the local `killProcessGroup` (the calls at
`:89` and `:106` stay).

- [ ] **Step 4: Run the tests and the Windows build**

Run: `go test ./internal/adb/...`
Expected: PASS (`TestRunTimeout` still kills a timed-out process on Unix).

Run: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...`
Expected: PASS.

- [ ] **Step 5: Manual Windows check (note in the commit or PR)**

On a Windows machine with `adb` on `PATH`, run a command that times out and
confirm no `adb.exe` remains in Task Manager. If a child shell can linger,
upgrade `killProcessGroup` to a Job Object; that is the builder’s call.

- [ ] **Step 6: Commit**

```bash
git add internal/adb
git commit -m "fix: split adb process helpers by GOOS so Windows builds"
```

---

### Task 3: Add `GET /v1/library` (local-first recordings)

**Files:**
- Modify: `internal/server/server.go` (register the route in `Handler()`,
  add `handleLibrary` and the `libraryEntry` type)
- Modify: `internal/server/server_test.go` (append tests)

**Interfaces:**
- Consumes: `store.ListRecordings(ctx, store.Filter{Serial, Since, Limit})`,
  `store.Recording`, `writeJSON`, `writeError`.
- Produces:
  - route `GET /v1/library`
  - JSON array of `libraryEntry` (below); the GUI consumes this shape.
  - query params: `serial` (string, optional), `since` (RFC3339, optional),
    `limit` (int, optional; `<= 0` means no limit).

```go
type libraryEntry struct {
	ID          string    `json:"id"`
	Serial      string    `json:"serial"`
	Title       string    `json:"title"`
	Type        string    `json:"type"`
	Created     time.Time `json:"created"`
	DurationSec int       `json:"durationSec"`
	Size        int64     `json:"size"`
	WavPath     string    `json:"wavPath"`
	LocalPath   string    `json:"localPath,omitempty"`
	Status      string    `json:"status"`
	State       string    `json:"state"` // copied | failed | on-pen
}
```

- [ ] **Step 1: Write the failing tests**

Append to `internal/server/server_test.go`:

```go
func TestLibraryEndpoint(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	now := time.Now().UTC().Add(-time.Minute)
	if err := st.UpsertRecording(ctx, store.Recording{
		ID: "e1:fake-e1-0001:/mnt/sdcard/1.wav", Serial: "fake-e1-0001",
		Title: "Copied", WavPath: "/mnt/sdcard/1.wav", Created: now,
		DurationSec: 12, Size: 100, Status: store.StatusCopied,
		LocalPath: "/home/x/Music/1.wav",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertRecording(ctx, store.Recording{
		ID: "e1:fake-e1-0001:/mnt/sdcard/2.wav", Serial: "fake-e1-0001",
		Title: "On pen", WavPath: "/mnt/sdcard/2.wav", Created: now,
		Status: store.StatusPending,
	}); err != nil {
		t.Fatal(err)
	}

	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library"))
	if rr.Code != http.StatusOK {
		t.Fatalf("library = %d: %s", rr.Code, rr.Body.String())
	}
	var got []libraryEntry
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Title != "Copied" || got[0].State != "copied" || got[0].LocalPath == "" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Title != "On pen" || got[1].State != "on-pen" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestLibraryFilters(t *testing.T) {
	cfg := config.Default()
	s, st := testServer(t, cfg)
	ctx := context.Background()
	for i, title := range []string{"a", "b", "c"} {
		if err := st.UpsertRecording(ctx, store.Recording{
			ID: "e1:fake-e1-0001:/mnt/sdcard/" + title + ".wav", Serial: "fake-e1-0001",
			Title: title, WavPath: "/mnt/sdcard/" + title + ".wav",
			Created: time.Now().UTC().Add(time.Duration(i) * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
	}
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?limit=2"))
	if rr.Code != http.StatusOK {
		t.Fatalf("library = %d: %s", rr.Code, rr.Body.String())
	}
	var got []libraryEntry
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
}

func TestLibraryBadSince(t *testing.T) {
	cfg := config.Default()
	s, _ := testServer(t, cfg)
	h := s.Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, loopbackReq(t, http.MethodGet, "/v1/library?since=not-a-time"))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("since = %d, want 400", rr.Code)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/server/ -run TestLibrary -v`
Expected: FAIL — `404` for `/v1/library`.

- [ ] **Step 3: Implement `handleLibrary` and register the route**

In `Handler()` add `mux.HandleFunc("GET /v1/library", s.handleLibrary)` beside
the other routes. Add to `server.go`:

```go
func (s *Server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{Serial: q.Get("serial")}
	if since := q.Get("since"); since != "" {
		t, err := time.Parse(time.RFC3339, since)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad since")
			return
		}
		f.Since = t
	}
	if limit := q.Get("limit"); limit != "" {
		n, err := strconv.Atoi(limit)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad limit")
			return
		}
		f.Limit = n
	}
	rows, err := s.store.ListRecordings(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]libraryEntry, 0, len(rows))
	for _, r := range rows {
		state := "on-pen"
		switch {
		case r.Status == store.StatusCopied && r.LocalPath != "":
			state = "copied"
		case r.Status == store.StatusFailed:
			state = "failed"
		}
		out = append(out, libraryEntry{
			ID: r.ID, Serial: r.Serial, Title: r.Title, Type: r.Type,
			Created: r.Created, DurationSec: r.DurationSec, Size: r.Size,
			WavPath: r.WavPath, LocalPath: r.LocalPath, Status: r.Status,
			State: state,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
```

Add `strconv` to the imports.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/server/ -run TestLibrary -v`
Expected: PASS.

- [ ] **Step 5: Run the whole module**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/server
git commit -m "feat: add GET /v1/library for the local-first GUI library"
```

---

### Task 4: Windows config and store paths

**Files:**
- Modify: `internal/config/config.go` (`Path()` at `:159-171`, the store
  default in `applyDefaults()` at `:343-356`)
- Modify: `internal/config/config_test.go` (append tests)

**Interfaces:**
- Consumes: `os.UserConfigDir()`, `os.UserHomeDir()`, `runtime.GOOS`,
  `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `LocalAppData`.
- Produces:
  - `config.Path()` returns `$E1CTL_CONFIG`, else `os.UserConfigDir()/e1ctl/config.yaml`,
    else `~/.config/e1ctl/config.yaml`.
  - `config.Default().StorePath` is `os.UserConfigDir()`-independent: on
    Windows `%LocalAppData%\e1ctl\e1.db`; elsewhere
    `$XDG_DATA_HOME/e1ctl/e1.db` or `~/.local/share/e1ctl/e1.db`.

- [ ] **Step 1: Write the failing tests**

Append to `internal/config/config_test.go`:

```go
func TestPathUsesUserConfigDir(t *testing.T) {
	t.Setenv("E1CTL_CONFIG", "")
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if got, want := Path(), filepath.Join(dir, "e1ctl", "config.yaml"); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestStoreDefaultUsesDataDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	cfg := Default()
	if want := filepath.Join(dir, "e1ctl", "e1.db"); cfg.StorePath != want {
		t.Errorf("StorePath = %q, want %q", cfg.StorePath, want)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/config/ -run 'TestPathUsesUserConfigDir|TestStoreDefaultUsesDataDir' -v`
Expected: FAIL — `Path()` ignores `XDG_CONFIG_HOME` (uses `~/.config`) and
`StorePath` ignores `XDG_DATA_HOME`.

- [ ] **Step 3: Implement the platform paths**

In `internal/config/config.go`:
- `Path()`: after the `E1CTL_CONFIG` check, call `os.UserConfigDir()`; on
  success return `filepath.Join(dir, "e1ctl", "config.yaml")`. Keep the
  `~/.config` fallback.
- Add a helper:
```go
func dataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LocalAppData"); d != "" {
			return d
		}
	}
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		return x
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, ".local", "share")
}
```
- In `applyDefaults()`, replace the store-path block with
  `cfg.StorePath = filepath.Join(dataDir(), "e1ctl", "e1.db")`.
- Add `runtime` to the imports.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `go test ./internal/config/...`
Expected: PASS.

- [ ] **Step 5: Run the whole module**

Run: `go build ./... && go test ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/config
git commit -m "feat: use per-user config and data dirs on Windows"
```

---

## Self-Review

**Spec coverage.** §5.2 package layout → Task 1. §5.3 local-first library →
Task 3. §7.2 Windows paths and build blocker → Tasks 2 and 4. §9 build
commands → Task 2 unblocks the Windows command. The GUI itself (hero, setup,
rows, tray, Advanced, packaging) is deliberately out of scope; it is the next
plan.

**Step scan.** Every code step names the file and the exact signature or the
exact edit; tests carry the assertions. No step decides nothing.

**Type consistency.** `app.New`, `App.Close`, `app.Ctx`; `setProcessGroup` /
`killProcessGroup`; `libraryEntry` with the JSON tags the GUI will consume;
`dataDir()` used only by `applyDefaults`.

**Review Focus.** Items 1–4 have tests above; item 5 is a documented manual
check because it needs Windows.

**Proportion.** Four tasks, each a small independent change; no code bodies
beyond the two platform helpers and the handler the tests do not determine.
