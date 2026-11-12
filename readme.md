# commander-gui
commander's desktop UI: commanderd's workspace in a window, on
goframework's desktop-ui (Linux on X11 and Wayland, Windows, macOS), as
the web UI shows it, and an icon in the system tray that shows the jobs,
tells when one ends, and brings the window back.

The daemon, its API and the source plugins are in
[commander](https://github.com/codemodify/commander); the web UI is
commander-wui, the terminal UI commander-tui.

```
commander-gui              the window, and the tray icon
commander-gui --tray       the tray icon only; its menu opens the window
commander-gui --headless   paint the window offscreen into commander-gui.png and exit
commander-gui --daemon ws://host:50000/clients
```

It connects to commanderd's Unix socket in the user's runtime folder by
default, and connects again whenever the daemon goes and comes back.

# layout
- `main.go`: the flags, the connection
- `internal/app`: the shared context (the workspace mirror, the views, the
  hooks), the counterpart of the web UI's app.ts
- `internal/panes`: the window: header, the two panes, the file lists, keys,
  menus, drag and drop
- `internal/features`: terminals, the quick viewer, jobs and their
  questions, pairings, connections, settings, notes, help, the tray
- `internal/uiid`: the IDs commander's UI contract names the window's
  parts by (commander-wui/contract/contract.json)
- `internal/card`: the dialogs, laid out as the web's (the title, the body
  top to bottom, the button bar's left and right groups in the web's
  order), and their layout read back from the widgets
- `contract`: the desktop's side of the contract: the coverage test
  (every button, field, menu, dialog, setting and key of the web's that the
  desktop can have, by its ID), the scenario driver commander-wui's
  runner calls, and the dialogs' pass (every dialog opened as a person
  opens it, its layout compared with the contract's, a frame of it
  written; `LayoutExceptions` are the deliberate differences)

# the contract
`go test ./contract/...` checks the coverage (skipped without
commander-wui beside this repository). The scenarios run from
commander-wui, headless, against a daemon on a sample home of their own:

```sh
cd ../commander-wui && contract/run -ui web,desktop [-only tabs,search] [-port 50341]
```

The dialogs' pass runs after the scenarios (not with `--only`); by hand,
against a session `contract/run -hold` made, its frames into a
folder:

```sh
CONTRACT_SESSION=<work>/session.json CONTRACT_FRAMES=<folder> go test -count=1 -run TestDialogs -v ./contract/...
```

# building
During development, against the local goframework workspace at
`~/go/src/goframework.io` (go.work), with commander beside this
repository; a release builds against the published goframework
(`GOWORK=off`):

```sh
python3 ~/go/src/goframework.io/tools/app-workspace.py .   # writes go.work (ignored by git)
go work use ../commander
GOPROXY=off go build -o bin/ .
```
