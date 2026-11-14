package features

import (
	"io"
	"strings"
	"testing"
	"time"

	ui "goframework.io/desktop-ui"
	terminal "goframework.io/desktop-ui-terminal"
	"goframework.io/desktop-ui/platform"
)

var _ terminal.ReplayReader = (*termSession)(nil)

// TestTermSessionReplaysExactlyTheBacklog: each stream's backlog, the
// length its header tells, is read with replay true and apart from what
// follows it, on a reconnection's stream too (R202).
func TestTermSessionReplaysExactlyTheBacklog(t *testing.T) {
	terminals := &fakeTerminals{streams: []io.ReadCloser{
		cut{output("old\x1b[c", "\x1b[6n$ ")},
		io.NopCloser(output("again\x1b[c", "live")),
	}}
	connection := newLink()
	connection.set(true)
	reset := func(done func()) { done() }
	session := newTermSession(terminals, "t1", connection, func(string) {}, reset)
	defer session.Close()
	buffer := make([]byte, 64)
	read := func(want string, wantReplay bool) {
		t.Helper()
		n, replay, err := session.ReadReplay(buffer)
		if err != nil || string(buffer[:n]) != want || replay != wantReplay {
			t.Fatalf("read %q replay %v (%v), want %q replay %v", buffer[:n], replay, err, want, wantReplay)
		}
	}
	read("old\x1b[c", true)
	read("\x1b[6n$ ", false)
	connection.set(false) // the stream was cut: the connection comes back
	connection.set(true)
	read("again\x1b[c", true)
	read("live", false)
}

// TestATerminalViewAnswersOnlyAfterTheBacklog: desktop-ui-terminal's view
// on a terminal's session draws the backlog and answers none of its old
// requests; the ones after it are answered (R202).
func TestATerminalViewAnswersOnlyAfterTheBacklog(t *testing.T) {
	terminals := &fakeTerminals{streams: []io.ReadCloser{
		io.NopCloser(output("old\x1b[c\x1b]11;?\x07\x1b[?2004$p\x1b[5n", "\x1b[6n")),
	}}
	connection := newLink()
	connection.set(true)
	session := newTermSession(terminals, "t1", connection, func(string) {}, nil)
	application := ui.New(ui.Options{Headless: true})
	window, err := application.NewWindow(platform.WindowOptions{Width: 640, Height: 240, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	view := terminal.New(session)
	window.SetContent(view)
	defer func() {
		view.Close()
		window.Close()
	}()
	written := func() string {
		terminals.lock.Lock()
		defer terminals.lock.Unlock()
		return strings.Join(terminals.written, "")
	}
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(written(), "R") {
		if time.Now().After(deadline) {
			t.Fatalf("no answer to the live request; sent %q", written())
		}
		application.PumpOnce()
		time.Sleep(time.Millisecond)
	}
	for range 20 { // anything else on its way
		application.PumpOnce()
		time.Sleep(time.Millisecond)
	}
	if got := written(); got != "\x1b[1;4R" {
		t.Errorf("the terminal was sent %q, want only the live request's answer", got)
	}
	if got := view.Emulator().Text(0); got != "old" {
		t.Errorf("the backlog drawn: %q", got)
	}
}
