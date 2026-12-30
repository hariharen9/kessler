# Windows "Clean with Kessler" Menu Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Right-click a folder in File Explorer, review what Kessler would clean in a native dialog, and move it to the Recycle Bin.

**Architecture:** A per-user registry entry runs the hidden command `kessler review <folder>`. `internal/review` decides everything (refusals, lists, wording, flow) and is tested without a window; `internal/taskdialog` is a thin wrapper over `TaskDialogIndirect`. Scanning and cleaning stay in `engine`.

**Tech Stack:** Go 1.24, Cobra, `golang.org/x/sys/windows` (+ `/registry`), `mousetrap`. The last two are already in `go.sum` and become direct dependencies. `go-winres` v0.3.3 generates the manifest files; it is not a dependency.

**Spec:** [2026-12-30-windows-context-menu-design.md](../specs/2026-12-30-windows-context-menu-design.md)

## Global Constraints

- Menu text: `Clean with Kessler`. Dialog title: `Kessler`.
- Buttons: `Move to Recycle Bin`, `Clean anyway`, `Details`, Cancel. Checkbox: `Include builds and binaries (deep)`.
- Cancel (or Close) is always the default button. Never offer permanent deletion.
- `deep` and `include_global_targets` in config.yaml are ignored by the dialog; `excludes` and custom rules apply. Gitignored extras are never included.
- HKCU only, no admin rights, opt-in.
- Linux and macOS behaviour must not change. Windows-only files use `//go:build windows` or a `_windows.go` name.
- Tests never touch the real Recycle Bin, Kessler history, or the real menu registry keys.
- Match each file's line endings. CRLF: `main.go`, `README.md`, `cmd/root.go`, `engine/scanner.go`, `engine/types.go`, `assets/default-rules.yaml`. LF: `engine/safety.go`, `engine/cleaner.go`, `internal/platform/trash_windows.go`.
- Never push. Commit trailer: `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`
- "Full check" below means these, run in parallel: `go vet ./...`, `go test -count=1 ./...`, `GOOS=linux go vet ./...`, `GOOS=darwin go vet ./engine ./cmd ./internal/...`. All must be clean.

## Review Focus

1. Broken `config.yaml` or rules file, launched from Explorer: the dialog shows the error. Nothing fails silently. (Task 6)
2. Empty space in a drive root (`E:\`): a trailing `\` before a quote corrupts the argument. The folder must arrive intact and be refused. (Tasks 4, 8)
3. An item disappears between review and confirm: reported as already gone, not as a failure code. (Task 5)
4. Folder names containing `&`, `;`, `%`, spaces, a leading `-` or non-English letters: Details opens exactly that folder. (Task 2)
5. `--install` run from a temporary build (`go run`): refused, or the menu entry breaks once the file is gone. (Task 8)

## Beyond the spec

- `engine.CleanRequest` gains an optional `Trash` function. The spec expected only the skipped-repo report to change in `engine`, but the Recycle Bin warning needs it, and it keeps tests out of the real Recycle Bin.
- `include_global_targets` is ignored like `deep`, so the quick dialog never offers editor settings folders.
- The deep checkbox is hidden when it would add nothing.
- Details and double-clicking share one hidden flag, `--new-console`, because the manifest stops Windows from creating a console for either.

## Files

| File | Responsibility |
|---|---|
| `winres/winres.json`, `winres/kessler.manifest`, `rsrc_windows_{amd64,arm64}.syso` | Embedded manifest |
| `internal/taskdialog/page.go`, `dialog_windows.go` | Page type; window |
| `internal/platform/console_windows.go`, `console_other.go` | Consoles, hidden child processes, opening the dashboard |
| `internal/review/folder.go`, `plan.go`, `pages.go`, `flow.go` | Refusals; what to clean; wording; steps |
| `internal/shellmenu/shellmenu_windows.go` | Registry entry |
| `cmd/startup_windows.go`, `startup_other.go`, `review_windows.go`, `context_menu_windows.go` | Commands |

---

### Task 0: Branch

- [ ] `git switch -c feat/windows-context-menu`
- [ ] Commit the finished git safety work on its own: `git add engine/safety.go engine/safety_test.go engine/scanner.go engine/types.go`, message `fix: protect git-tracked files when git fails or case differs`
- [ ] Commit `docs/superpowers`, message `docs: design and plan for the Windows context menu`

### Task 1: Prove the dialog (stop here if it fails)

**Files:** Create the manifest files, `main_windows_test.go`, `internal/taskdialog/page.go`, `dialog_windows.go`, `dialog_windows_test.go`, and temporary `cmd/dialog_demo_windows.go`.

**Interfaces — Produces:**

```go
package taskdialog

const (ButtonCancel = 2; ButtonClose = 8)
type Button struct { ID int; Text string }
type Progress int // NoProgress, Marquee, Bar
type Page struct {
	Heading, Body string
	Buttons       []Button // custom buttons, IDs from 100
	Dismiss       int      // ButtonCancel or ButtonClose; always present, always the default
	Checkbox      string   // "" hides it
	Checked       bool
	Progress      Progress
	Warning       bool     // warning icon
	OnButton      func(id int) (stay bool) // Esc, Alt+F4 and the X arrive as ButtonCancel
	OnCheck       func(checked bool)
}
func New() *Dialog
func (d *Dialog) Run(first Page) error               // blocks until closed
func (d *Dialog) Show(p Page)                        // any goroutine
func (d *Dialog) Progress(percent int, text string)  // any goroutine; text replaces Body
func (d *Dialog) Handle() uintptr                    // 0 before creation
```

- [ ] **Step 1: Failing manifest test** in `main_windows_test.go`: `TestManifestEnablesTaskDialog` asserts `windows.NewLazySystemDLL("comctl32.dll").NewProc("TaskDialogIndirect").Find() == nil`. Run `go test .`; expected FAIL "procedure could not be found".
- [ ] **Step 2: Add the manifest.** `winres/winres.json` is `{"RT_MANIFEST":{"#1":{"0000":"kessler.manifest"}}}`. `winres/kessler.manifest`:

```xml
<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
  <dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
    <consoleAllocationPolicy xmlns="http://schemas.microsoft.com/SMI/2024/WindowsSettings">detached</consoleAllocationPolicy>
  </windowsSettings></application>
</assembly>
```

  Add to `main.go`: `//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,arm64 --out rsrc`. Run `go generate .`, then `go test .`; expected PASS. (Already confirmed in a scratch project, including an arm64 build.)
- [ ] **Step 3: Failing layout test.** `TestConfigLayout` calls `encodeConfig(p Page, callback uintptr) *config` (`config.buf []byte` plus everything it points to) and asserts: length 160; `cbSize` = 160; default button at offset 72 equals `Dismiss`; `cButtons` at 60 equals `len(p.Buttons)`; the UTF-16 strings behind offsets 44, 52 and 92 equal Heading, Body and Checkbox; a hidden checkbox leaves offset 92 zero.
- [ ] **Step 4: Implement the dialog.** `commctrl.h` packs these structs to 1 byte, so a Go struct cannot match: write fields into a byte buffer.

  | Offset | Field | Offset | Field |
  |---|---|---|---|
  | 0 | cbSize u32 | 64 | pButtons ptr |
  | 4 | hwndParent ptr | 72 | nDefaultButton i32 |
  | 20 | dwFlags u32 | 92 | pszVerificationText ptr |
  | 24 | dwCommonButtons u32 | 140 | pfCallback ptr |
  | 28 | pszWindowTitle ptr | 148 | lpCallbackData ptr |
  | 36 | pszMainIcon ptr | 156 | cxWidth u32 |
  | 44 / 52 | heading / body ptr | 60 | cButtons u32 |

  - `TASKDIALOG_BUTTON` is 12 bytes: id i32, then text ptr at 4.
  - Go's garbage collector cannot see pointers in a byte buffer: pin them with `runtime.Pinner` and keep every page's config until `Run` returns.
  - Flags: allow-cancel `0x8`, checked `0x100`, progress bar `0x200`, marquee `0x400`, timer `0x800`. Never enable hyperlinks: folder names are untrusted text. Common buttons: cancel `0x8`, close `0x20`. Warning icon: `0xFFFF`.
  - Notifications: created 0, button 2, timer 4, destroyed 5, checkbox 8. In the button callback, return 1 to stay open.
  - `Show` and `Progress` only store the latest request under a mutex; the 200 ms timer callback applies it with `SendMessageW`: navigate `0x400+101`, marquee on `+107`, bar position `+106`, body text `+108` (wParam 0). This keeps window calls on the dialog's thread.
  - `Run` calls `runtime.LockOSThread` and returns an error for a non-zero HRESULT. Create the callback once per process.
- [ ] **Step 5:** `go test ./internal/taskdialog .`; expected PASS.
- [ ] **Step 6: Demo command.** Hidden `dialog-demo`, which sets `cobra.MousetrapHelpText = ""` in `init` and shows, with fake data only: marquee page → after 2 s a review page whose checkbox changes heading, body and button text → on the button, a bar page counting to 100 → a result page with Close.
- [ ] **Step 7: Hand check with the user.** Build `kessler-dev.exe` in the repo root (ignored by git). The user presses Win+R and runs `E:\Projects\kessler\kessler-dev.exe dialog-demo`, which starts it from Explorer. Confirm: no console window; all four pages; sharp text; ticking updates the page; Enter on the review page closes without "cleaning"; Esc and X work on every page.

  **If any of these cannot be made to work, stop and return to the user with what failed.**
- [ ] **Step 8:** Full check, then commit `feat: native Windows dialog and manifest`.

### Task 2: Console behaviour

**Files:** Create `internal/platform/console_windows.go`, `console_other.go`, `cmd/startup_windows.go`, `startup_other.go` and tests. Modify `cmd/root.go` (`Execute`, flags) and `engine/safety.go` (`runGit`).

**Interfaces — Produces** (package `platform`; the first two are no-ops off Windows, the rest Windows only):

```go
func HideWindow(cmd *exec.Cmd)          // CREATE_NO_WINDOW, 0x08000000
func OpenConsole() error                // AllocConsole, then reopen os.Stdin/Stdout/Stderr on CONIN$/CONOUT$
func HasConsole() bool                  // GetConsoleCP() != 0
func CloseConsole()                     // FreeConsole
func DashboardCommand(exe, folder string) *exec.Cmd
```

- [ ] **Step 1: Failing tests**
  - `TestStartupAction`, a table over pure `startupAction(args []string, fromExplorer, hasConsole bool) action`:

    | args | fromExplorer | hasConsole | action |
    |---|---|---|---|
    | `review X` | yes | yes (older Windows) | `closeConsole` |
    | `review X` | any | no | `none` |
    | `review X` | no | yes | `none` |
    | `--new-console -- X` | no | no | `openConsole` |
    | none | yes | no | `openConsole` |
    | `daemon --run` | no | no | `none` |
    | `scan` | no | yes | `none` |

  - `TestDashboardCommandKeepsFolderExact`: for `E:\a & b;c %PATH% ü` and `-odd`, `cmd.Args[1:]` equals `["--new-console", "--", folder]` and the creation flags are `DETACHED_PROCESS` (0x8).
  - `TestGitRunsWithoutWindow` (Windows, package engine): new helper `gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd` sets `0x08000000`.
- [ ] **Step 2:** Run them; expected FAIL, undefined names.
- [ ] **Step 3: Implement.** `Execute` first calls `prepareConsole(os.Args[1:])`, which reads `mousetrap.StartedByExplorer()` and performs the action. For `review` it also sets `cobra.MousetrapHelpText = ""`. After `OpenConsole`, call `lipgloss.DefaultRenderer().SetOutput(termenv.NewOutput(os.Stdout))`, or the dashboard loses its colours. Register hidden persistent flag `--new-console`. `runGit` uses `gitCommand`.
- [ ] **Step 4:** Full check.
- [ ] **Step 5: Hand check:** double-clicking `kessler-dev.exe` still shows Cobra's message; `kessler-dev.exe scan .` and the dashboard behave as before in Windows Terminal; Win+R with `kessler-dev.exe --new-console -- E:\Projects\kessler` opens a coloured, working dashboard.
- [ ] **Step 6:** Commit `feat: handle console windows when started from Explorer`.

### Task 3: Engine hooks

**Files:** Modify `engine/cleaner.go`, `engine/safety.go`, `engine/scanner.go`, `internal/platform/trash_windows.go`, and their tests.

**Interfaces — Produces:**

```go
// engine.CleanRequest gains:
Trash func(absPath string) error // nil means platform.MoveToTrash
func (s *Scanner) UnverifiedRepos() []string // sorted repo roots git could not list; call after Scan
// platform, Windows only:
var ErrNotRecycled = errors.New("Windows did not move it to the Recycle Bin")
func MoveToTrashConfirm(absPath string, owner uintptr) error
```

- [ ] **Step 1: Failing tests:** `TestCleanUsesTrashHook` (the hook receives the absolute path, the result is `StatusCleaned`, the file is still on disk). `TestScannerReportsUnverifiedRepos` (reuse the setup from `TestScanProtectsRepoWhenGitCommandFails`; result is exactly `[repoRoot]`, and empty for a healthy repo).
- [ ] **Step 2:** Run; expected FAIL, undefined names.
- [ ] **Step 3: Implement.** `MoveToTrashConfirm` shares the existing call but sets `hwnd` to `owner` and adds `FOF_WANTNUKEWARNING` (0x4000). An aborted operation or code `0x4C7` returns `ErrNotRecycled`. `MoveToTrash` keeps today's flags exactly.
- [ ] **Step 4:** Full check, then commit `feat: engine hooks for the review dialog`.

### Task 4: Folders it refuses

**Files:** Create `internal/review/folder.go`, `folder_windows.go`, `folder_windows_test.go`.

**Interfaces — Produces:**

```go
type SystemFolders struct { Home string; Protected []string } // Protected: the folder and everything inside
func Folders() SystemFolders // Windows, Program Files (both), ProgramData, <home>\AppData
func CheckFolder(folder string, sys SystemFolders) (refusal string) // "" means allowed
```

- [ ] **Step 1: Failing test** `TestCheckFolder`, using a temp directory as home. Refused: `C:\`, `\\server\share`, the home folder, its parent, `AppData` and a child, `.vscode\extensions` and `.cargo` in home, a protected folder in different case, `node_modules`, a folder inside `node_modules`, a missing folder, a file, and a junction pointing at a refused folder (create with `cmd /c mklink /J`). Allowed: `home\code\app`, `home\code\.config-app`, `home\node_modules_old`.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement.** Check both the cleaned path and its `filepath.EvalSymlinks` result, ignoring case, on path boundaries. Copy:
  - `This is a whole drive. Pick a project folder instead.`
  - `This folder belongs to Windows or your installed apps.`
  - `This is your home folder. Pick a project folder inside it.` (home and its parents)
  - `This folder holds installed tools, not a project.` (dot-folders in home)
  - `This is inside node_modules. Pick the project folder that contains it.`
  - `This folder no longer exists.` (missing, or not a folder)
- [ ] **Step 4:** Run; expected PASS. Commit `feat: refuse unsafe folders in the review dialog`.

### Task 5: What gets cleaned, and the wording

**Files:** Create `internal/review/plan.go`, `pages.go`, `plan_test.go`, `pages_test.go`.

**Interfaces — Consumes:** `taskdialog.Page`, `CleanRequest.Trash`. **Produces:**

```go
const (ButtonClean = 101; ButtonDetails = 102)
type Scan struct {
	Folder string; Projects []engine.Project; Unverified []string
	Procs *engine.ProcessSnapshot; DangerZone []string
}
type Plan struct {
	Projects []engine.Project; Items []engine.CleanItem; Total int64
	Active map[string][]engine.ActiveProcess // by project path
}
func (s Scan) Plan(deep bool) Plan // engine.FilterProjects, ShowIgnored false
func (p Plan) Clean(ctx context.Context, dangerZone []string, now *engine.ProcessSnapshot,
	trash func(string) error, onProgress func(done, total int, name string)) engine.CleanResult
func ScanningPage(folder string) taskdialog.Page
func ReviewPage(s Scan, deep bool) taskdialog.Page
func CleaningPage(total int) taskdialog.Page
func ResultPage(res engine.CleanResult, cancelled bool) taskdialog.Page
func MessagePage(heading, body string) taskdialog.Page // Close only
```

- [ ] **Step 1: Failing plan tests**
  - `TestPlanDeepAddsBuilds`: false gives safe items only; true adds deep items; ignored-tier items never appear.
  - `TestCleanAllowsOnlyProcessesTheUserSaw`: project A active at review, B active only in `now`. A is cleaned; B's items are `StatusBlocked`.
  - `TestCleanReportsVanishedItem`: the path is deleted first; `trash` is not called, status is `StatusBlocked`, reason `already gone`.
  - `TestCleanStopsWhenCancelled`: cancel inside the first `trash` call; one item cleaned, the rest blocked with reason `cancelled`.
- [ ] **Step 2: Failing page tests,** asserting exact text:
  - One project: heading `Clean 1.4 GB from "my-app"?`, one line per item as `node_modules – 1.1 GB`, buttons `Move to Recycle Bin` and `Details`, `Dismiss == ButtonCancel`.
  - Seven projects: the five largest by display name, then `and 2 more`. The same limit applies to items in one project.
  - Active process: line `! node.exe is running in this folder` (several projects: `in web-app`), `Warning` set, button `Clean anyway`.
  - Checkbox shown only when deep adds something, and `Checked` follows `deep`.
  - Only deep items, box unticked: heading `Nothing safe to clean in "my-app"`, checkbox shown, no clean button.
  - Nothing at all: heading `Nothing to clean in "my-app"`, `Details` and Close.
  - Unverified repo: line `Git could not check my-app, so Kessler left it alone. Run "git status" there to see why.`, with or without other items.
  - Result: `Freed 1.4 GB`, then `Skipped node_modules: already gone` or `Failed …: <reason>` lines, at most five plus `and N more`. Cancelled: `Stopped. Freed 310 MB`. Nothing cleaned: `Nothing was cleaned`.
- [ ] **Step 3:** Run; expected FAIL.
- [ ] **Step 4: Implement.** `Clean` splits items into two `engine.Clean` calls, `AllowActive: true` for projects in `p.Active` and `false` with `now` for the rest, and merges the results in item order. Progress counts across both.
- [ ] **Step 5:** Full check, then commit `feat: review plan and dialog wording`.

### Task 6: The flow and `kessler review`

**Files:** Create `internal/review/flow.go`, `flow_test.go`, `cmd/review_windows.go`, `review_windows_test.go`. Modify `cmd/root.go`: move the `PersistentPreRunE` body into `loadSettings(cmd *cobra.Command) error`. Delete `cmd/dialog_demo_windows.go`.

**Interfaces — Produces:**

```go
type UI interface { Show(taskdialog.Page); Progress(percent int, text string) }
type Deps struct {
	Refuse    func(folder string) string
	Scan      func(ctx context.Context) (Scan, error)
	Snapshot  func() *engine.ProcessSnapshot
	Trash     func(absPath string) error
	Dashboard func(folder string) error
	Save      func(engine.ScanHistoryEntry)
}
func Start(ctx context.Context, folder string, ui UI, d Deps) taskdialog.Page // first page; scans in the background
```

- [ ] **Step 1: Failing flow tests** with a fake UI that records pages; tests press buttons by calling `page.OnButton`:
  - A refused folder returns a message page and `Scan` is never called.
  - Scan → review → `ButtonClean` → cleaning → result; `Save` is called once with `ActionClean`, the folder and the freed bytes.
  - Cancel while scanning cancels the context, closes, and shows no further page.
  - Cancel while cleaning returns `stay == true`; the result page follows and `Save` still runs.
  - A second `ButtonClean` press while cleaning does nothing.
  - `OnCheck(true)` shows a new review page without calling `Scan` again.
  - `ButtonDetails` calls `Dashboard` and closes; if it fails, stay and show the error.
  - A scan error shows heading `Kessler could not scan this folder` with the error as body.
- [ ] **Step 2: Failing command test** `TestReviewShowsConfigError`: with `APPDATA` pointing at a temp folder holding an invalid `kessler\config.yaml`, `reviewStartPage(cmd *cobra.Command, folder string, ui review.UI) taskdialog.Page` returns heading `Kessler could not read its settings`, with the error in the body.
- [ ] **Step 3:** Run; expected FAIL.
- [ ] **Step 4: Implement.** `review` is hidden, takes exactly one argument, and has its own `PersistentPreRunE` that does nothing, so settings errors reach the dialog. It uses `newScanner`, `ScanOptions{}`, and `MoveToTrashConfirm(path, dialog.Handle())`.
- [ ] **Step 5:** Full check.
- [ ] **Step 6: Hand check** with throwaway projects in the scratchpad: clean, cancel at each stage, Details, a running process, an invalid config.
- [ ] **Step 7: Recycle Bin check.** Put a sparse file larger than the drive's Recycle Bin limit in a throwaway `node_modules` (`fsutil sparse setflag`, then `fsutil file seteof`). Windows must ask before deleting; answering No must leave the file and report it. If Windows deletes it without asking, stop: the design's promise does not hold and needs the user's decision.
- [ ] **Step 8:** Commit `feat: kessler review dialog`.

### Task 7: Stop offering source in `packages/`

**Files:** Modify `engine/types.go`, `engine/scanner.go`, `assets/default-rules.yaml` (the .NET rule), `engine/scanner_test.go`.

NuGet's old `packages/` folder holds one `<name>.<version>/` folder per package, each with a `.nupkg` file inside. Source folders do not.

**Interfaces — Produces:** `RuleTarget.EachDirHas string` with tag `yaml:"each_dir_has,omitempty"`: the target counts only if it has at least one subfolder and every subfolder directly contains a match.

- [ ] **Step 1: Failing tests:** `TestDotnetPackagesFolderWithSourceIsKept` (`.sln`, no git, `packages/web/index.ts`: not offered, and a Node project in `packages/web` is still found). `TestDotnetNuGetPackagesFolderIsOffered` (every subfolder has a `.nupkg`). `TestDotnetMixedPackagesFolderIsKept`. `Explain` reports status `not-generated` for the first.
- [ ] **Step 2:** Run; expected: the first and third FAIL because `packages` is offered.
- [ ] **Step 3: Implement.** Set `each_dir_has: "*.nupkg"` on `packages`. Apply one helper, `targetApplies(t RuleTarget, path string) bool`, in `inspectProject`, `Explain` and the `skipSubtrees` loop in `Scan`. When two rules or a user override name the same path, `mergeTargetSlices` and `collectCandidates` keep whichever guard is set, so an override cannot remove it. Document the field beside the other fields in the YAML header.
- [ ] **Step 4:** Full check, then commit `fix: only clean .NET packages folders that NuGet created`.

### Task 8: `kessler context-menu`

**Files:** Create `internal/shellmenu/shellmenu_windows.go`, its test, `cmd/context_menu_windows.go`, and its test.

**Interfaces — Produces:**

```go
const Classes = `Software\Classes`
type State int // NotInstalled, Installed, NeedsRepair
func Install(classes, exe string) error   // paths are relative to HKCU
func Uninstall(classes string) error      // nil if already absent
func Status(classes, exe string) (state State, target string, err error)
```

Keys written (`Kessler` is the verb name):

| Key under `classes` | Values |
|---|---|
| `Directory\shell\Kessler` | `MUIVerb` = `Clean with Kessler`, `MultiSelectModel` = `Single` |
| `Directory\shell\Kessler\command` | default = `"<exe>" review "%1\."` |
| `Directory\Background\shell\Kessler` | `MUIVerb` = `Clean with Kessler` |
| `Directory\Background\shell\Kessler\command` | default = `"<exe>" review "%V\."` |

The `\.` stops a drive root (`E:\`) from escaping the closing quote; `filepath.Clean` removes it.

- [ ] **Step 1: Failing tests** against `Software\KesslerTest-<random>`, removed in `t.Cleanup`:
  - `Install` writes exactly the table above; running it with a new exe replaces the old one.
  - `Uninstall` removes only the `Kessler` keys: a sibling verb `Directory\shell\Other` survives. A second run returns nil.
  - `Status`: not installed; installed; needs repair when the entry points at another exe, the exe is missing, or only one of the two entries exists.
  - `TestMenuCommandArgumentSurvivesDriveRoot`: substitute `E:\` and `E:\a b` into the command, split with `windows.DecomposeCommandLine`, clean the last argument; expect `E:\` and `E:\a b`.
  - `TestInstallRefusesTemporaryBuild`: `checkInstallable(exe, tempDir string) error` rejects an exe inside the temp folder.
- [ ] **Step 2:** Run; expected FAIL.
- [ ] **Step 3: Implement.** `--install`, `--uninstall`, `--status`; no flag means status, like `daemon`. More than one is an error. After install, print `Right-click a folder and choose "Clean with Kessler". On Windows 11 it is under "Show more options" (Shift+F10).`
- [ ] **Step 4:** Full check, then commit `feat: kessler context-menu command`.

### Task 9: CI and README

- [ ] Create `.github/workflows/test.yml`: on pull requests and pushes to `main`, run `go vet ./...` and `go test ./...` on `windows-latest` and `ubuntu-latest`, Go 1.24, `permissions: contents: read`.
- [ ] README: add `#### kessler context-menu` after the `daemon` section: the three flags, where the entry appears on Windows 11, what it refuses, that everything goes to the Recycle Bin, and that Windows before 11 24H2 may flash a console. Run `--uninstall` before removing Kessler.
- [ ] Commit `docs: context menu guide, and run tests on Windows`.

### Task 10: Final hand check

The user runs `--install` in a normal terminal (registry changes made by the Claude app stay private to it). Copy the build to a permanent folder first, not the temp folder.

- [ ] Entry appears on a folder and on empty space inside one; absent with two folders selected
- [ ] Clean, cancel at each stage, Details, deep box
- [ ] Folders named `a & b`, `ü 文`, and one with a running dev server
- [ ] Refused: `C:\`, the home folder, a `node_modules` folder
- [ ] No console or git window flashes
- [ ] `--status`, then `--uninstall` removes both entries
- [ ] Confirm the build is unaffected elsewhere: `GOOS=linux go build ./...`, `GOOS=darwin go build ./...`, `GOARCH=arm64 go build .`
