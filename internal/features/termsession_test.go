package features

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

// fakeTerminals is the daemon's Terminals as a test plays it: each Output
// call takes the next stream.
type fakeTerminals struct {
	api.Terminals
	lock    sync.Mutex
	streams []io.ReadCloser
	opened  int
	written []string
	sizes   []api.TerminalSize
}

func (thisRef *fakeTerminals) Output(ctx context.Context, terminal string) (io.ReadCloser, error) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if thisRef.opened >= len(thisRef.streams) {
		return nil, errors.New("no stream")
	}
	thisRef.opened++
	return thisRef.streams[thisRef.opened-1], nil
}

func (thisRef *fakeTerminals) Write(ctx context.Context, input api.TerminalInput) error {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.written = append(thisRef.written, string(input.Data))
	return nil
}

func (thisRef *fakeTerminals) Resize(ctx context.Context, size api.TerminalSize) error {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	thisRef.sizes = append(thisRef.sizes, size)
	return nil
}

// cut is a stream that ends with an error, as a connection cut does.
type cut struct{ io.Reader }

func (thisRef cut) Read(p []byte) (int, error) {
	n, err := thisRef.Reader.Read(p)
	if err == io.EOF {
		err = errors.New("connection lost")
	}
	return n, err
}

func (cut) Close() error { return nil }

// output is a stream of Terminals.Output: the backlog's length, the
// backlog, then what comes after it.
func output(backlog, after string) io.Reader {
	return io.MultiReader(bytes.NewReader(api.OutputHeader(len(backlog))), strings.NewReader(backlog+after))
}

func readSome(t *testing.T, session *termSession, want string) {
	t.Helper()
	got := ""
	deadline := time.Now().Add(5 * time.Second)
	buffer := make([]byte, 64)
	for !strings.Contains(got, want) {
		if time.Now().After(deadline) {
			t.Fatalf("read %q, want %q", got, want)
		}
		n, err := session.Read(buffer)
		if err != nil {
			t.Fatalf("read %q then %v", got, err)
		}
		got += string(buffer[:n])
	}
}

func TestTermSessionReconnects(t *testing.T) {
	terminals := &fakeTerminals{streams: []io.ReadCloser{
		cut{output("", "first screen")},
		io.NopCloser(output("backlog", "")),
	}}
	connection := newLink()
	connection.set(true)
	banners := make(chan string, 10)
	// the view is reset before the backlog is read, once a reconnection
	var resets atomic.Int32
	session := newTermSession(terminals, "t1", connection, func(text string) { banners <- text }, func(done func()) {
		resets.Add(1)
		go done()
	})
	_ = session.Resize(100, 30)
	readSome(t, session, "first screen")
	if resets.Load() != 0 {
		t.Error("the view reset at the first stream")
	}
	// the connection goes: the session waits, telling so, until it is back
	go func() {
		time.Sleep(50 * time.Millisecond)
		connection.set(false)
		time.Sleep(100 * time.Millisecond)
		connection.set(true)
	}()
	readSome(t, session, "backlog")
	if n := resets.Load(); n != 1 {
		t.Errorf("the view reset %d times for one reconnection", n)
	}
	if !strings.Contains(strings.Join(drain(banners), "|"), "reconnecting") {
		t.Error("no banner while the connection was away")
	}
	// writes go while connected, sizes are told again on the new stream
	_, _ = session.Write([]byte("ls\r"))
	terminals.lock.Lock()
	written, sizes := terminals.written, len(terminals.sizes)
	terminals.lock.Unlock()
	if len(written) != 1 || written[0] != "ls\r" {
		t.Errorf("written %q", written)
	}
	if sizes < 1 {
		t.Error("no size told")
	}
	// the terminal exits: the stream's end is the session's, with its code
	session.exit(3)
	buffer := make([]byte, 16)
	if _, err := session.Read(buffer); err != io.EOF {
		t.Errorf("read after the exit: %v", err)
	}
	if code, _ := session.Wait(); code != 3 {
		t.Errorf("code %d", code)
	}
	if n, err := session.Write([]byte("x")); n != 1 || err != nil {
		t.Errorf("a write after the exit: %d %v", n, err)
	}
}

// TestTermSessionReadsTheHeader: the backlog's length a stream of Output
// begins with (R194) is not shown as text; a stream without it (a
// commanderd older than the header) is not shown either, and the banner
// says why.
func TestTermSessionReadsTheHeader(t *testing.T) {
	terminals := &fakeTerminals{streams: []io.ReadCloser{
		io.NopCloser(strings.NewReader("$ old daemon")),
		io.NopCloser(output("$ ", "ls")),
	}}
	connection := newLink()
	connection.set(true)
	banners := make(chan string, 10)
	session := newTermSession(terminals, "t1", connection, func(text string) { banners <- text }, nil)
	defer session.Close()
	got := make([]byte, 64)
	n, err := io.ReadAtLeast(session, got, 4)
	if err != nil || string(got[:n]) != "$ ls" {
		t.Fatalf("read %q (%v), want the backlog and what follows without the header", got[:n], err)
	}
	if !strings.Contains(strings.Join(drain(banners), "|"), "older") {
		t.Error("no banner for the older daemon's stream")
	}
}

func TestTermSessionClose(t *testing.T) {
	terminals := &fakeTerminals{}
	connection := newLink()
	session := newTermSession(terminals, "t1", connection, func(string) {}, nil)
	done := make(chan error, 1)
	go func() {
		_, err := session.Read(make([]byte, 8))
		done <- err
	}()
	session.Close()
	select {
	case err := <-done:
		if err != io.EOF {
			t.Errorf("read after close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("close did not end the read")
	}
	if code, _ := session.Wait(); code != -1 {
		t.Errorf("code %d", code)
	}
}

func drain(c chan string) []string {
	found := []string{}
	for {
		select {
		case text := <-c:
			found = append(found, text)
		default:
			return found
		}
	}
}
