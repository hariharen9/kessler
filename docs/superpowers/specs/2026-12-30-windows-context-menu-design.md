# Right-click "Clean with Kessler" on Windows

Status: waiting for approval. Items marked *(proposal)* are Claude's calls, open to change.

## Why

Clean a project straight from File Explorer: right-click a folder, review what
would go in a small window, confirm. No terminal needed.

## What the user sees

Menu entry **Clean with Kessler** on a folder, and on the empty space inside an
open folder. On Windows 11 it sits under **Show more options** (Shift+F10).

1. **Scanning:** the dialog opens at once with a moving progress bar and Cancel.
2. **Review:**

   ```
   Clean 1.4 GB from "my-app"?

   node_modules     1.1 GB
   .next            310 MB
   ! node.exe is running in this folder

   [ ] Include builds and binaries (deep)
   [Move to Recycle Bin]  [Details]  [Cancel]
   ```

3. **Cleaning:** a progress bar. Cancel stops before the next item.
4. **Result:** space freed, plus anything skipped or failed and why.

## Behaviour

- Cancel is the default button, so Enter alone never deletes. *(proposal)*
- Safe tier unless the deep box is ticked. Ticking it updates the list and total
  without rescanning. A `deep: true` setting in config.yaml is ignored here. *(proposal)*
- Gitignored extras are never included; use Details for those. *(proposal)*
- With several projects, show the five largest and "and N more". *(proposal)*
- **Details** closes the dialog and opens the dashboard on that folder in a terminal.
- If a process is running in a project, the dialog names it and the button reads
  **Clean anyway**. A process that starts after the review blocks its project. *(proposal)*
- If git could not check a repo, say so instead of "nothing to clean". The scanner
  has to report skipped repos for this. *(proposal)*
- Nothing is permanently deleted without a prompt. Today Windows may silently destroy
  items too big for the Recycle Bin; here Windows must ask first
  (`FOF_WANTNUKEWARNING`). *(proposal)*
- Cleans are recorded in Kessler's history like any other.
- One folder at a time: the entry is hidden for multiple selections. *(proposal)*

### Folders it refuses *(proposal)*

The menu appears on every folder, so the dialog explains and stops for:

- drive roots, Windows, Program Files and ProgramData
- the home folder itself, its parents, AppData, and dot-folders directly in home
  (`.vscode`, `.cargo`): these hold installed tools that look like projects
- `node_modules` or anything inside it. Confirmed by dry run: scanning
  `node_modules` offers its nested `node_modules` and `dist` for cleaning

## Commands

- `kessler context-menu --install | --uninstall | --status`, same style as `daemon`.
  Per user (HKCU), no admin rights, opt-in, never added by an installer.
- `--install` again repairs the entry if Kessler has moved.
- `kessler review <folder>`: hidden command that the menu entry runs.

## Approaches considered

| Approach | Trade-off |
|---|---|
| **Native Windows dialog (picked)** | Looks like Windows, small, no new dependency. No per-item ticking; Details covers that. |
| Small terminal window | Least work, per-item ticking, but does not feel native. |
| Custom window | Full control, but a UI toolkit and a second interface to maintain. |

## How it is built

- **Dialog:** `TaskDialogIndirect`, called through syscalls as the Recycle Bin code
  already does. It covers the checkbox, custom buttons, progress bar and page changes.
- **Manifest embedded in `kessler.exe`:** required for that dialog (common controls v6).
  It also sets `consoleAllocationPolicy` to `detached`, so Windows 11 24H2 and later
  opens no console from Explorer. Older Windows ignores it and may flash a console
  briefly. This replaces the separate helper `.exe` suggested earlier, so every
  install method keeps working. The generated `.syso` files are committed so
  `go install` gets the manifest too.
- **Side effects to handle:**
  - Cobra exits with a "this is a command line tool" message when Explorer is the
    parent process. `review` must turn that off.
  - Double-clicking `kessler.exe` must still show something, so allocate a console there.
  - `git` must run with no window, or each call flashes a console.
- **Structure:** decisions (list, totals, button text, refusals) go in plain code that
  tests can run without a window. The Windows calls stay a thin layer on top.
  Scanning and cleaning reuse `engine` unchanged, apart from reporting skipped repos.

## Order of work

1. Prove the dialog and manifest work from Go: no console window, all four pages.
   If this fails, stop and reconsider.
2. Review logic and refusals, test first.
3. Dialog, then the `context-menu` command.
4. README section, and the new tests running on Windows in CI. *(proposal)*

## Checking it

Automated tests cover the logic and registry values. By hand on Windows 11: install,
right-click, clean, cancel at each stage, paths with spaces and non-English letters,
a running dev server, uninstall. `--install` must be run from a normal terminal: from
the Claude app, registry changes stay private to that app.

## Not included

- The first-level Windows 11 menu: needs a native DLL and a signed package
- macOS and Linux file managers
- Permanent delete, or cleaning global caches

## Fix first *(proposal)*

With a `.sln` file and no git, the whole `packages/` folder counts as safe to clean,
source included. A quick yes/no dialog makes that mistake easier to make, so fix
that rule before releasing this.
