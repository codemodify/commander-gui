package features

import (
	"testing"
	"time"

	"github.com/codemodify/commander-gui/internal/features/model"
	api "github.com/codemodify/commander/commanderapi"
	widgets "goframework.io/desktop-ui-widgets"
)

// The web's buttons the dialogs and menus here were missing, or had
// otherwise (commander-gui's parity with commander-wui): the download
// dialog's group per scheme (FTP's dimmed, HTTP(s)'s Download button
// starting the download), the help's two links, an SSH host's row opening
// its files with its play button ("int") opening a terminal there, Run
// all's tip.
func TestLiveParityButtons(t *testing.T) {
	l := newLive(t)
	f := l.features

	// the download dialog: the active pane shows a folder
	f.download.show()
	l.pump(50 * time.Millisecond)
	d := f.download
	if d.dialog == nil || !d.dialog.open {
		t.Fatal("the download dialog did not open")
	}
	if d.ftpURL.Enabled() || d.ftpStart.Enabled() || d.ftp.Text != ftpOff {
		t.Errorf("the FTP group is not dimmed with its reason: field %v, button %v, tip %q", d.ftpURL.Enabled(), d.ftpStart.Enabled(), d.ftp.Text)
	}
	for _, button := range []*widgets.IconButton{d.ftpStart, d.start} {
		if button.Icon != icon("download") || button.Tooltip() != "Download" {
			t.Errorf("a Download button has icon %v, tip %q", button.Icon, button.Tooltip())
		}
	}
	if !d.start.Enabled() {
		t.Error("the HTTP(s) Download button is off")
	}
	l.shot("parity-download")
	d.start.OnClick()
	if d.status.Text != "URL required" {
		t.Errorf("Download with no URL: %q", d.status.Text)
	}
	d.url.SetText("ftp://host/file")
	d.start.OnClick()
	if d.status.Text != "an http:// or https:// URL" {
		t.Errorf("Download with an FTP URL: %q", d.status.Text)
	}
	d.dialog.close()

	// the help's links (not opened here: that would start a browser)
	f.help.show()
	l.pump(50 * time.Millisecond)
	if h := f.help; h.site.URI != model.Site || h.poweredBy.URI != model.PoweredBy || h.site.OnOpen == nil || h.poweredBy.OnOpen == nil {
		t.Errorf("the help's links: %q %q", h.site.URI, h.poweredBy.URI)
	}
	l.shot("parity-help")
	f.help.dialog.close()

	// an SSH host: the row its files (SFTP when there is SFTP), the play
	// button a terminal tab there
	var opened []string
	was := f.a.Hooks.OpenTerminal
	f.a.Hooks.OpenTerminal = func(pane string, folder *api.Place, host string) { opened = append(opened, pane+" "+host) }
	defer func() { f.a.Hooks.OpenTerminal = was }()
	hosts := []api.Host{{Alias: "box", User: "ana", HostName: "box.lan"}}
	for _, sftp := range []bool{true, false} {
		row := f.connections.hostItems(api.LeftPane, hosts, sftp)[0]
		if row.Text != "box" || row.Subtitle != "ana@box.lan" || len(row.Submenu) != 0 {
			t.Errorf("the host's row: %q %q, %d in a submenu", row.Text, row.Subtitle, len(row.Submenu))
		}
		if (row.OnClick != nil) != sftp {
			t.Errorf("sftp %v: the row opens the files %v", sftp, row.OnClick != nil)
		}
		if row.Action == nil || row.Action.Icon != icon("play") || row.Action.Tip != "Open in internal terminal (new tab)" {
			t.Fatalf("the host's play button: %+v", row.Action)
		}
		row.Action.OnClick()
	}
	if len(opened) != 2 || opened[0] != "left box" {
		t.Errorf("the play buttons opened %v", opened)
	}

	// Run all's tip
	f.jobs.showQueue()
	l.pump(50 * time.Millisecond)
	if f.jobs.runAll.Tip != "Run all queued (Alt+R)" || f.jobs.runAll.Icon != icon("play") {
		t.Errorf("Run all: tip %q", f.jobs.runAll.Tip)
	}
	f.jobs.queue.close()
}
