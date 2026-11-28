package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/card"
	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
	paint2d "goframework.io/graphics-paint2d"
)

// The dialogs' pass: every dialog of the desktop's opened as a person
// opens it, as commander-wui's shots of the web's dialogs were (its
// contract/readme; the fixture's home in the left pane, its docs in the
// right), each one's layout read from its widgets and compared with the
// contract's (CheckLayout), a frame of it written. TestScenarios runs it
// after the scenarios (a dialog laid out otherwise is missing from the
// coverage, as "layout:<dialog>"); by hand, against a session
// `contract/run -hold` made:
//
//	CONTRACT_SESSION=<work>/session.json CONTRACT_FRAMES=<folder> go test -count=1 -run TestDialogs -v ./contract/...
//
// The frames go into CONTRACT_FRAMES, else <work>/desktop-dialogs: <shot>.png
// (the dialog and 12 pixels round it) and <shot>.json (its layout read).
// (Not opened here: upload, which opens only while places dropped on an
// SSH host's terminal upload, is checked in internal/features'
// dialogs_test.go, opened from the code.)

// shot is a dialog opened, checked, its frame written.
type shot struct {
	name, dialog, prompt string
	wrong                []string
	err                  error
}

func TestDialogs(t *testing.T) {
	file := os.Getenv("CONTRACT_SESSION")
	if file == "" {
		t.Skip("CONTRACT_SESSION names no session (commander-wui's contract/run -hold makes one)")
	}
	t.Setenv(platform.EnvTray, "fake")
	t.Setenv(platform.EnvNotify, "fake")
	t.Setenv(style.AnimationsEnv, "0")
	var s session
	if err := readJSON(file, &s); err != nil {
		t.Fatal(err)
	}
	contract, err := Load(File())
	if err != nil {
		t.Fatal(err)
	}
	d := &driver{t: t, session: s, contract: contract, shots: filepath.Join(s.Work, "desktop-shots")}
	shots := d.dialogPass(framesFolder(s))
	d.stop()
	for _, one := range shots {
		switch {
		case one.err != nil:
			t.Errorf("%s (%s): %v", one.name, one.dialog, one.err)
		case len(one.wrong) > 0:
			t.Errorf("%s (%s) is not laid out as the web's:\n  %s", one.name, one.dialog, strings.Join(one.wrong, "\n  "))
		default:
			t.Logf("%s (%s): as the web's", one.name, one.dialog)
		}
	}
}

// framesFolder is where the pass writes its frames.
func framesFolder(s session) string {
	if folder := os.Getenv("CONTRACT_FRAMES"); folder != "" {
		return folder
	}
	return filepath.Join(s.Work, "desktop-dialogs")
}

// layoutCoverage is the pass's outcome as coverage: "layout:<dialog>" had
// when every shot of it is laid out as the web's; missing when one is not,
// or when the pass opens none of it and LayoutElsewhere does not say where
// it is checked; waiting, of the missing, those of a dialog the desktop
// waits for (Waiting's "dialog:<dialog>"), by the gap's number.
func layoutCoverage(contract *Contract, shots []shot) (has, missing []string, waiting map[string]int) {
	waiting = map[string]int{}
	bad := map[string]bool{}
	seen := map[string]bool{}
	for _, one := range shots {
		seen[one.dialog] = true
		if one.err != nil || len(one.wrong) > 0 {
			bad[one.dialog] = true
		}
	}
	for _, dialog := range contract.Dialogs {
		if len(dialog.UIs) > 0 && !slices.Contains(dialog.UIs, UI) {
			continue
		}
		switch {
		case bad[dialog.ID] || (!seen[dialog.ID] && LayoutElsewhere[dialog.ID] == ""):
			missing = append(missing, "layout:"+dialog.ID)
			if gap, waits := Waiting["dialog:"+dialog.ID]; waits {
				waiting["layout:"+dialog.ID] = gap
			}
		default:
			has = append(has, "layout:"+dialog.ID)
		}
	}
	sort.Strings(has)
	sort.Strings(missing)
	return has, missing, waiting
}

// TestLayoutCoverageWaiting: a dialog's layout the pass does not check
// is missing, and waiting when the dialog waits on a goframework gap
// (Waiting's "dialog:<dialog>"), by the same gap; a dialog laid out as the
// web's is had.
func TestLayoutCoverageWaiting(t *testing.T) {
	Waiting["dialog:waiting"] = 999
	defer delete(Waiting, "dialog:waiting")
	contract := &Contract{Dialogs: []Thing{{ID: "waiting"}, {ID: "confirm"}, {ID: "notOpened"}}}
	has, missing, waiting := layoutCoverage(contract, []shot{{name: "confirm", dialog: "confirm"}})
	if fmt.Sprint(has) != "[layout:confirm]" || fmt.Sprint(missing) != "[layout:notOpened layout:waiting]" {
		t.Errorf("has %v, missing %v", has, missing)
	}
	if fmt.Sprint(waiting) != "map[layout:waiting:999]" {
		t.Errorf("waiting %v", waiting)
	}
}

// dialogPass opens every dialog in turn (a fresh home and window where a
// shot changes the home), checks it and writes its frame into folder.
func (thisRef *driver) dialogPass(folder string) []shot {
	_ = os.MkdirAll(folder, 0o755)
	var shots []shot
	// a slow HTTP file: a download that takes a while (the progress
	// dialog, a running row in the Ops Q)
	slowURL, stopSlow := thisRef.slowFile()
	defer stopSlow()
	ftpAddress, stopFTP := thisRef.passwordFTP()
	defer stopFTP()
	// the FTP source (the connection editor's, the question's), for the
	// pass alone: the next reset starts the daemon without it
	ftpErr := thisRef.addPlugin("ftp")
	defer thisRef.removePlugin("ftp")

	steps := func(list ...map[string]any) error {
		for _, step := range list {
			if err := thisRef.step(step); err != nil {
				text, _ := json.Marshal(step)
				return fmt.Errorf("%s: %w", text, err)
			}
		}
		return nil
	}
	fresh := func() error {
		thisRef.stop()
		if err := runReset(thisRef.session); err != nil {
			return err
		}
		if err := thisRef.start(); err != nil {
			return err
		}
		// the home on the left, its docs on the right, the left active
		return steps(map[string]any{"go": "", "pane": "left"}, map[string]any{"go": "docs", "pane": "right"}, map[string]any{"activate": "left"})
	}
	// take shows a dialog: open does what a person does, then the dialog
	// is the top one; its frame is written and its layout checked.
	take := func(name, dialog, prompt string, open func() error) {
		one := shot{name: name, dialog: dialog, prompt: prompt}
		defer func() { shots = append(shots, one) }()
		if open != nil {
			if one.err = open(); one.err != nil {
				_ = thisRef.window.WritePNG(filepath.Join(folder, name+".failed.png"))
				return
			}
		}
		if one.err = thisRef.until("the dialog "+dialog, 8*time.Second, func() bool {
			open := thisRef.dialogs()
			return len(open) > 0 && open[len(open)-1] == dialog
		}, func() string { return fmt.Sprintf("dialogs %q", thisRef.dialogs()) }); one.err != nil {
			_ = thisRef.window.WritePNG(filepath.Join(folder, name+".failed.png"))
			return
		}
		thisRef.pump(400 * time.Millisecond)
		overlays := thisRef.window.Overlays()
		overlay := overlays[len(overlays)-1]
		got := card.Read(overlay)
		one.wrong = thisRef.contract.CheckLayout(dialog, prompt, got)
		data, _ := json.MarshalIndent(got, "", "\t")
		_ = os.WriteFile(filepath.Join(folder, name+".json"), append(data, '\n'), 0o644)
		if err := thisRef.frame(overlay, filepath.Join(folder, name+".png")); err != nil && one.err == nil {
			one.err = err
		}
	}
	// shut closes the dialogs open.
	shut := func() {
		for range 6 {
			if len(thisRef.window.Overlays()) == 0 {
				return
			}
			_ = thisRef.press("Escape")
		}
		for _, overlay := range thisRef.window.Overlays() {
			widget.DismissOverlay(overlay)
		}
		thisRef.pump(100 * time.Millisecond)
	}
	failAll := func(err error, rest ...[3]string) {
		for _, one := range rest {
			shots = append(shots, shot{name: one[0], dialog: one[1], prompt: one[2], err: err})
		}
	}
	click := func(id string) map[string]any { return map[string]any{"click": id} }
	press := func(chord string) map[string]any { return map[string]any{"press": chord} }
	cursor := func(name string) map[string]any { return map[string]any{"cursor": name, "pane": "left"} }

	if err := fresh(); err != nil {
		failAll(err, [3]string{"help", "help", ""})
		return shots
	}
	take("help", "help", "", func() error { return steps(click("header.help")) })
	shut()
	take("settings", "settings", "", func() error { return steps(click("header.settings")) })
	take("settings-plugins", "settings", "", func() error {
		// the body scrolled to its end, the plugins listed
		return thisRef.until("the plugins listed", 8*time.Second, func() bool {
			top := thisRef.window.Overlays()
			widget.Walk(top[len(top)-1], func(c widget.Component) {
				if scroll, ok := c.(*widgets.ScrollView); ok {
					scroll.ScrollTo(scroll.MaxOffset())
				}
			})
			return !strings.Contains(texts(top[len(top)-1]), "Loading")
		}, nil)
	})
	shut()
	take("notes", "notes", "", func() error { return steps(click("header.notes")) })
	shut()
	take("download", "download", "", func() error { return steps(click("header.download")) })
	shut()
	take("properties", "properties", "", func() error {
		if err := steps(cursor("hello.txt"), press("F1")); err != nil {
			return err
		}
		return thisRef.until("the properties", 5*time.Second, func() bool {
			top := thisRef.window.Overlays()
			return len(top) > 0 && strings.Contains(texts(top[len(top)-1]), "Permissions")
		}, nil)
	})
	shut()
	take("input-mkdir", "input", "input.newFolder", func() error { return steps(press("F7")) })
	shut()
	take("input-cdInto", "input", "input.cdInto", func() error {
		if err := steps(press("Ctrl+G")); err != nil {
			return err
		}
		if err := thisRef.until("the go menu", 3*time.Second, func() bool { return thisRef.menuItem("go.cdInto") != nil }, thisRef.menuText); err != nil {
			return err
		}
		return steps(press("C"))
	})
	shut()
	take("input-tabTitle", "input", "input.tabTitle", func() error {
		return steps(press("Ctrl+Shift+F10"), map[string]any{"pick": "tab.rename"})
	})
	shut()
	take("input-addProgram", "input", "input.addProgram", func() error { return steps(click("header.settings"), click("settings.editorAdd")) })
	shut()
	take("input-addGroup", "input", "input.addGroup", func() error { return steps(click("header.settings"), click("settings.addGroup")) })
	shut()
	take("input-rename", "input", "input.rename", func() error { return steps(cursor("hello.txt"), press("F2")) })
	shut()
	take("opConfirm-copy", "opConfirm", "opConfirm.transfer", func() error { return steps(cursor("hello.txt"), press("F5")) })
	shut()
	take("opConfirm-move", "opConfirm", "opConfirm.transfer", func() error { return steps(cursor("hello.txt"), press("F6")) })
	shut()
	take("opConfirm-delete", "opConfirm", "opConfirm.trash", func() error { return steps(cursor("hello.txt"), press("F8")) })
	shut()
	take("confirm-delete", "confirm", "confirm.trash", func() error {
		return steps(cursor("hello.txt"), press("Shift+F10"), map[string]any{"pick": "row.delete"})
	})
	shut()
	take("drop", "drop", "drop.entries", func() error { return thisRef.dragRow("left", "hello.txt", "right") })
	shut()
	take("overwrite", "overwrite", "overwrite.conflict", func() error {
		if err := os.WriteFile(filepath.Join(thisRef.session.Home, "docs", "hello.txt"), []byte("another hello.txt, already in docs\n..\n"), 0o644); err != nil {
			return err
		}
		return steps(cursor("hello.txt"), press("F5"), map[string]any{"expectDialog": "opConfirm"}, click("opConfirm.ok"))
	})
	take("overwrite-rename", "overwrite", "overwrite.conflict", func() error { return steps(click("overwrite.rename")) })
	_ = steps(click("overwrite.cancel"))
	shut()
	take("info", "info", "info.downloadReadOnly", func() error {
		return steps(cursor("archive.zip"), press("Enter"), map[string]any{"expectPlace": "archive.zip!/", "pane": "left"}, click("header.download"))
	})
	shut()
	_ = steps(press("Backspace"))

	take("syncJobs-empty", "syncJobs", "", func() error { return steps(map[string]any{"activate": "left"}, press("F10")) })
	take("syncJob", "syncJob", "", func() error { return steps(click("syncJobs.new")) })
	take("syncJobs", "syncJobs", "", func() error {
		return steps(map[string]any{"fill": "syncJob.name", "text": "docs backup"}, click("syncJob.save"))
	})
	take("confirm-removeSync", "confirm", "confirm.removeSync", func() error { return steps(click("syncJobs.remove")) })
	shut()
	take("opsQueue-empty", "opsQueue", "", func() error { return steps(press("F9")) })
	shut()
	// the trash dialog is not taken here: it lists every trash the user has
	// on the host (goframework R372); internal/features' TestDialogsAreTheWebs
	// holds its layout over a fake Files, the VM gate its use
	take("opProgress", "opProgress", "opProgress.job", func() error {
		if err := steps(cursor("photos"), press("F5"), map[string]any{"expectDialog": "opConfirm"}, click("opConfirm.queue")); err != nil {
			return err
		}
		if err := steps(click("header.download"), map[string]any{"fill": "download.httpUrl", "text": slowURL}, click("download.httpGo")); err != nil {
			return err
		}
		thisRef.pump(1500 * time.Millisecond)
		return nil
	})
	take("opsQueue", "opsQueue", "", func() error {
		if err := steps(click("opProgress.background")); err != nil {
			return err
		}
		return steps(press("F9"))
	})
	shut()
	take("connectionEditor", "connectionEditor", "", func() error {
		if ftpErr != nil {
			return ftpErr
		}
		if err := steps(press("Ctrl+N")); err != nil {
			return err
		}
		if err := thisRef.hoverRow("FTP"); err != nil {
			return err
		}
		return thisRef.pick("connectionSource.newConnection", "", 3*time.Second)
	})
	take("question", "question", "question.secret", func() error {
		// a connection whose location names a user and no password: its
		// source asks for the password as it opens
		var fields []*widgets.TextField
		top := thisRef.window.Overlays()
		widget.Walk(top[len(top)-1], func(c widget.Component) {
			if field, ok := c.(*widgets.TextField); ok && field.Visible() {
				fields = append(fields, field)
			}
		})
		if len(fields) < 2 {
			return errors.New("the connection's form has no location")
		}
		thisRef.window.FocusOn(fields[1])
		fields[1].SetText("")
		if err := thisRef.typeText("ftp://someone@" + ftpAddress + "/"); err != nil {
			return err
		}
		return steps(click("connectionEditor.save"))
	})
	shut()
	// the quick viewer's: its search dialog, forward and backward, and its
	// go-to prompts, from its ☰ over a text
	viewerMenu := func(row string) func() error {
		return func() error {
			return steps(map[string]any{"activate": "left"}, cursor("hello.txt"), map[string]any{"expectViewer": true, "text": "hello world"},
				click("quickViewer.menu"), map[string]any{"pick": row})
		}
	}
	_ = steps(map[string]any{"activate": "left"}, cursor("hello.txt"), press("Ctrl+Q"))
	take("viewerSearch-forward", "viewerSearch", "viewerSearch.forward", viewerMenu("viewer.search"))
	shut()
	take("viewerSearch-backward", "viewerSearch", "viewerSearch.backward", viewerMenu("viewer.searchBackward"))
	shut()
	take("input-goToLine", "input", "input.goToLine", viewerMenu("viewer.line"))
	shut()
	take("input-goToOffset", "input", "input.goToOffset", viewerMenu("viewer.offset"))
	shut()
	take("input-goToPercent", "input", "input.goToPercent", viewerMenu("viewer.percent"))
	shut()
	_ = steps(press("Escape"))
	take("quit", "quit", "", func() error { return steps(press("F12")) })
	shut()
	return shots
}

// runReset runs the session's reset: a fresh home and state, the daemon
// up again.
func runReset(s session) error {
	reset := exec.Command(s.Reset[0], s.Reset[1:]...)
	reset.Stdout, reset.Stderr = os.Stderr, os.Stderr
	return reset.Run()
}

// frame writes the dialog an overlay shows, and 12 pixels round it.
func (thisRef *driver) frame(overlay widget.Component, path string) error {
	var panel widget.Component
	widget.Walk(overlay, func(c widget.Component) {
		if found, ok := c.(*widgets.Panel); ok && found.Window && panel == nil {
			panel = found
		}
	})
	if panel == nil {
		return errors.New("the dialog has no card")
	}
	image := thisRef.window.Capture()
	if image == nil {
		return errors.New("no frame")
	}
	box := widget.DeviceBounds(panel)
	x0, y0 := max(0, int(box.Min.X)-12), max(0, int(box.Min.Y)-12)
	x1, y1 := min(image.Width, int(box.Max.X)+12), min(image.Height, int(box.Max.Y)+12)
	return image.SubImage(x0, y0, x1, y1).WritePNGFile(path)
}

// dragRow drags a row of a pane onto another pane's list.
func (thisRef *driver) dragRow(from, name, to string) error {
	row := slices.Index(thisRef.rows(from), name)
	if row < 0 {
		return fmt.Errorf("no row %s in the %s pane", name, from)
	}
	source, target := thisRef.table(from), thisRef.table(to)
	source.EnsureVisible(row)
	thisRef.pump(50 * time.Millisecond)
	box := source.RowBounds(row)
	origin := widget.DeviceOrigin(source)
	start := paint2d.Pt(origin.X+box.Min.X+dp(source, 60), origin.Y+(box.Min.Y+box.Max.Y)/2)
	bounds := widget.DeviceBounds(target)
	end := paint2d.Pt((bounds.Min.X+bounds.Max.X)/2, bounds.Max.Y-dp(target, 40))
	thisRef.pump(700 * time.Millisecond) // no double click with a click before
	w := thisRef.window
	w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: start})
	w.Inject(platform.Event{Kind: platform.EventMouseDown, Pos: start, Button: platform.ButtonLeft})
	thisRef.pump(20 * time.Millisecond)
	for i := 1; i <= 12; i++ {
		at := paint2d.Pt(start.X+(end.X-start.X)*float32(i)/12, start.Y+(end.Y-start.Y)*float32(i)/12)
		w.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at, Button: platform.ButtonLeft})
		if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
			surface.SimulateDragOver(at)
		}
		thisRef.pump(10 * time.Millisecond)
	}
	// offscreen, the "desktop" carries the drag: it is moved and dropped
	// as a compositor would
	if surface, ok := w.Surface().(*platform.Offscreen); ok && surface.Dragging() {
		surface.SimulateDragOver(end)
		thisRef.pump(20 * time.Millisecond)
		surface.SimulateDragDrop(end)
	} else {
		w.Inject(platform.Event{Kind: platform.EventMouseUp, Pos: end, Button: platform.ButtonLeft})
	}
	thisRef.pump(150 * time.Millisecond)
	return nil
}

// hoverRow points at the row of the menus showing with the words, opening
// its submenu.
func (thisRef *driver) hoverRow(label string) error {
	return thisRef.until("the menu row "+label, 5*time.Second, func() bool {
		for _, menu := range thisRef.menus() {
			for i, row := range menu.Items {
				if words(row) == label {
					at := center(menu.ItemBounds(i), widget.DeviceOrigin(menu))
					thisRef.window.Inject(platform.Event{Kind: platform.EventMouseMove, Pos: at})
					thisRef.pump(400 * time.Millisecond)
					return true
				}
			}
		}
		return false
	}, thisRef.menuText)
}

// slowFile serves a file slowly on the session's fourth port: 25 MB at
// 64 KB each 150 ms.
func (thisRef *driver) slowFile() (string, func()) {
	port := 0
	if len(thisRef.session.Ports) > 3 {
		port = thisRef.session.Ports[3]
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "http://127.0.0.1:1/big.bin", func() {}
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const size = 64 * 1024 * 400
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(size))
		chunk := make([]byte, 64*1024)
		for sent := 0; sent < size; sent += len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
		}
	})}
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String() + "/big.bin", func() { _ = server.Close() }
}

// passwordFTP is an FTP server on the session's last port that wants a
// password of every user: a connection that names a user and no password
// asks for one as it opens.
func (thisRef *driver) passwordFTP() (string, func()) {
	port := 0
	if len(thisRef.session.Ports) > 0 {
		port = thisRef.session.Ports[len(thisRef.session.Ports)-1]
	}
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "127.0.0.1:1", func() {}
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
				_, _ = conn.Write([]byte("220 ready\r\n"))
				buffer := make([]byte, 4096)
				for {
					n, err := conn.Read(buffer)
					if err != nil {
						return
					}
					for _, line := range strings.Split(strings.TrimSpace(string(buffer[:n])), "\n") {
						command := strings.ToUpper(strings.Fields(line + " x")[0])
						reply := "502 not here\r\n"
						switch command {
						case "USER":
							reply = "331 a password, please\r\n"
						case "PASS":
							reply = "530 not this one\r\n"
						case "QUIT":
							_, _ = conn.Write([]byte("221 bye\r\n"))
							return
						}
						_, _ = conn.Write([]byte(reply))
					}
				}
			}()
		}
	}()
	return listener.Addr().String(), func() { _ = listener.Close() }
}

// addPlugin puts a source among the session's, for the daemon the next
// reset starts: its short name in commanderd.json's sources, which
// commanderd starts from commander-plugins beside it by name (the owner,
// 2026-11-28); commander-plugins, built from commander beside this
// repository when the session has none.
func (thisRef *driver) addPlugin(name string) error {
	program := filepath.Join(thisRef.session.Work, "bin", "commander-plugins")
	if _, err := os.Stat(program); err != nil {
		build := exec.Command("go", "build", "-o", program, "./plugins/commander-plugins")
		build.Dir = filepath.Join(Repo(), "..", "commander")
		build.Env = append(os.Environ(), "GOPROXY=off", "GOFLAGS=")
		if out, err := build.CombinedOutput(); err != nil {
			return fmt.Errorf("building commander-plugins: %v: %s", err, out)
		}
	}
	return thisRef.editSources(func(sources []string) []string {
		if slices.Contains(sources, name) {
			return sources
		}
		thisRef.added = append(thisRef.added, name)
		return append(sources, name)
	})
}

// removePlugin takes away a source addPlugin put there.
func (thisRef *driver) removePlugin(name string) {
	if !slices.Contains(thisRef.added, name) {
		return
	}
	thisRef.added = slices.DeleteFunc(thisRef.added, func(added string) bool { return added == name })
	_ = thisRef.editSources(func(sources []string) []string {
		return slices.DeleteFunc(sources, func(source string) bool { return source == name })
	})
}

// editSources changes the sources of the session's commanderd.json (in
// the home's .config, which the reset keeps).
func (thisRef *driver) editSources(change func([]string) []string) error {
	file := filepath.Join(thisRef.session.Home, ".config", "commander", "commanderd.json")
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	settings := map[string]any{}
	if err := json.Unmarshal(data, &settings); err != nil {
		return fmt.Errorf("%s: %v", file, err)
	}
	var sources []string
	if list, ok := settings["sources"].([]any); ok {
		for _, one := range list {
			if text, ok := one.(string); ok {
				sources = append(sources, text)
			}
		}
	}
	settings["sources"] = change(sources)
	data, err = json.MarshalIndent(settings, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}
