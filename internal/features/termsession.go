package features

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	api "github.com/codemodify/commander/commanderapi"
)

// link is the connection to the daemon as goroutines see it: whether it is
// up, and a generation counted up at each connection, with a channel
// closed at every change.
type link struct {
	lock       sync.Mutex
	connected  bool
	generation int
	changed    chan struct{}
}

func newLink() *link { return &link{changed: make(chan struct{})} }

// set is the connection coming or going.
func (thisRef *link) set(connected bool) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if connected && !thisRef.connected {
		thisRef.generation++
	}
	thisRef.connected = connected
	close(thisRef.changed)
	thisRef.changed = make(chan struct{})
}

// state is the connection now, and the channel closed at its next change.
func (thisRef *link) state() (connected bool, generation int, changed <-chan struct{}) {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	return thisRef.connected, thisRef.generation, thisRef.changed
}

// termSession is a terminal tab's terminal as desktop-ui-terminal's
// session: its output is Terminals.Output, opened again when the
// connection comes back (the backlog the daemon sends first repaints a
// view reset for it), what is typed goes to Terminals.Write, the size to
// Terminals.Resize. It ends (io.EOF) when the tab says the terminal exited,
// and Wait tells the code then; Close ends it from this side. It is a
// terminal.ReplayReader: each stream's backlog, whose length the stream's
// header tells, is read with replay true, so the view draws it without
// answering its old requests (R202).
type termSession struct {
	terminals api.Terminals
	id        string
	link      *link
	// banner tells the view's banner what to say ("" hides it), from any
	// goroutine.
	banner func(string)
	// reset resets the view (terminal.View.Reset, on the UI goroutine)
	// before a reconnection's backlog, calling done once it has.
	reset func(done func())

	ctx    context.Context
	cancel context.CancelFunc

	lock             sync.Mutex
	stream           io.ReadCloser
	opened           bool
	openedGeneration int
	columns, rows    int

	exited   chan struct{}
	exitOnce sync.Once
	code     int

	backlog int64 // the reader's own: the stream's backlog left to read
}

func newTermSession(terminals api.Terminals, id string, connection *link, banner func(string), reset func(done func())) *termSession {
	ctx, cancel := context.WithCancel(context.Background())
	return &termSession{terminals: terminals, id: id, link: connection, banner: banner, reset: reset, ctx: ctx, cancel: cancel,
		exited: make(chan struct{})}
}

// exit is the tab telling the terminal exited with code.
func (thisRef *termSession) exit(code int) {
	thisRef.exitOnce.Do(func() {
		thisRef.code = code
		close(thisRef.exited)
	})
}

// ended tells whether the terminal exited or the session was closed.
func (thisRef *termSession) ended() bool {
	select {
	case <-thisRef.exited:
		return true
	case <-thisRef.ctx.Done():
		return true
	default:
		return false
	}
}

// Read reads the terminal's output, across reconnections.
func (thisRef *termSession) Read(p []byte) (int, error) {
	n, _, err := thisRef.ReadReplay(p)
	return n, err
}

// ReadReplay reads the terminal's output, across reconnections, and
// tells whether what it read is a stream's backlog (replay): exactly the
// length its header told, read apart from what follows.
func (thisRef *termSession) ReadReplay(p []byte) (int, bool, error) {
	for {
		thisRef.lock.Lock()
		stream := thisRef.stream
		thisRef.lock.Unlock()
		if stream != nil {
			replay := thisRef.backlog > 0
			if replay && int64(len(p)) > thisRef.backlog {
				p = p[:thisRef.backlog]
			}
			n, err := stream.Read(p)
			if replay {
				thisRef.backlog -= int64(n)
			}
			if n > 0 {
				return n, replay, nil
			}
			if err != nil {
				stream.Close()
				thisRef.lock.Lock()
				if thisRef.stream == stream {
					thisRef.stream = nil
				}
				thisRef.lock.Unlock()
			}
			continue
		}
		if thisRef.ended() {
			return 0, false, io.EOF
		}
		connected, generation, changed := thisRef.link.state()
		if !connected {
			thisRef.banner("connection lost — reconnecting…")
			thisRef.wait(changed, 0)
			continue
		}
		thisRef.lock.Lock()
		again := thisRef.opened && thisRef.openedGeneration == generation
		thisRef.lock.Unlock()
		if again {
			// the stream ended on this connection: the terminal exited
			// (its tab tells soon), or the connection is going
			thisRef.wait(changed, 0)
			continue
		}
		opened, err := thisRef.terminals.Output(thisRef.ctx, thisRef.id)
		if err != nil {
			thisRef.wait(changed, 500*time.Millisecond)
			continue
		}
		// The stream tells its backlog's length first (R194): that much is
		// read with replay true, its old requests left unanswered (R202).
		backlog, err := api.ReadOutputHeader(opened)
		if err != nil {
			opened.Close()
			if errors.Is(err, api.ErrOutputHeader) {
				thisRef.banner("commanderd is older than this commander-gui: update it")
			}
			thisRef.wait(changed, 500*time.Millisecond)
			continue
		}
		thisRef.lock.Lock()
		again = thisRef.opened
		thisRef.lock.Unlock()
		if again && !thisRef.startOver() {
			opened.Close()
			continue
		}
		thisRef.lock.Lock()
		thisRef.opened, thisRef.openedGeneration = true, generation
		thisRef.stream = opened
		thisRef.backlog = backlog
		columns, rows := thisRef.columns, thisRef.rows
		thisRef.lock.Unlock()
		thisRef.banner("")
		if columns > 0 && rows > 0 {
			go thisRef.sendSize(columns, rows)
		}
	}
}

// startOver resets the view before a reopened stream, which starts with
// what the terminal wrote lately; false when the session was closed first.
func (thisRef *termSession) startOver() bool {
	if thisRef.reset == nil {
		return true
	}
	done := make(chan struct{})
	var once sync.Once
	thisRef.reset(func() { once.Do(func() { close(done) }) })
	select {
	case <-done:
		return true
	case <-thisRef.ctx.Done():
		return false
	}
}

// wait waits for the connection to change, the terminal to exit, the
// session to close, or, with after, that long.
func (thisRef *termSession) wait(changed <-chan struct{}, after time.Duration) {
	var timer <-chan time.Time
	if after > 0 {
		t := time.NewTimer(after)
		defer t.Stop()
		timer = t.C
	}
	select {
	case <-changed:
	case <-thisRef.exited:
	case <-thisRef.ctx.Done():
	case <-timer:
	}
}

// Write sends what is typed; it is dropped while the daemon is away or
// once the terminal exited.
func (thisRef *termSession) Write(p []byte) (int, error) {
	if thisRef.ended() || len(p) == 0 {
		return len(p), nil
	}
	if connected, _, _ := thisRef.link.state(); !connected {
		return len(p), nil
	}
	ctx, cancel := context.WithTimeout(thisRef.ctx, 10*time.Second)
	defer cancel()
	_ = thisRef.terminals.Write(ctx, api.TerminalInput{Terminal: thisRef.id, Data: append([]byte(nil), p...)})
	return len(p), nil
}

// Resize tells the terminal its size; it is told again on each
// reconnection.
func (thisRef *termSession) Resize(columns, rows int) error {
	thisRef.lock.Lock()
	thisRef.columns, thisRef.rows = columns, rows
	thisRef.lock.Unlock()
	thisRef.sendSize(columns, rows)
	return nil
}

func (thisRef *termSession) sendSize(columns, rows int) {
	if thisRef.ended() || columns <= 0 || rows <= 0 {
		return
	}
	if connected, _, _ := thisRef.link.state(); !connected {
		return
	}
	ctx, cancel := context.WithTimeout(thisRef.ctx, 10*time.Second)
	defer cancel()
	_ = thisRef.terminals.Resize(ctx, api.TerminalSize{Terminal: thisRef.id, Columns: columns, Rows: rows})
}

// Close ends the session: its reads return. The terminal goes on in the
// daemon (closing its tab ends it).
func (thisRef *termSession) Close() error {
	thisRef.cancel()
	thisRef.lock.Lock()
	stream := thisRef.stream
	thisRef.stream = nil
	thisRef.lock.Unlock()
	if stream != nil {
		stream.Close()
	}
	return nil
}

// Wait tells how the terminal ended: its exit code, -1 when the session
// was closed first.
func (thisRef *termSession) Wait() (int, error) {
	select {
	case <-thisRef.exited:
		return thisRef.code, nil
	case <-thisRef.ctx.Done():
		select {
		case <-thisRef.exited:
			return thisRef.code, nil
		default:
			return -1, nil
		}
	}
}
