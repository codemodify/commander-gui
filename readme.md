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

# building
Until goframework v0.0.5 is published, against the workspace at
`~/go/src/goframework.io`, with commander beside this repository:

```sh
python3 ~/go/src/goframework.io/tools/app-workspace.py .   # writes go.work (ignored by git)
go work use ../commander
GOPROXY=off go build -o bin/ .
```
