package model

import (
	"fmt"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// TrayIcon is what the tray's icon shows.
type TrayIcon int

// The icon's states.
const (
	// TrayIdle: nothing runs, nothing failed unseen.
	TrayIdle TrayIcon = iota
	// TrayBusy: jobs run (or a pairing's run).
	TrayBusy
	// TrayFailed: a job or a sync failed and the person has not looked
	// at the jobs or the syncs since.
	TrayFailed
)

// String names the state, for the icon's tooltip and tests.
func (thisRef TrayIcon) String() string {
	switch thisRef {
	case TrayBusy:
		return "busy"
	case TrayFailed:
		return "failed"
	}
	return "idle"
}

// Notice is a desktop notification the tray sends: a job or a pairing's
// run ended.
type Notice struct {
	Title, Body string
	Failed      bool
	// Job or Pairing is what ended.
	Job, Pairing string
}

// Tray follows the workspace for the tray: which jobs and pairings run,
// what ended since the last look (a Notice each) and what failed unseen.
// It sees phases change: a job or a pairing first seen ended tells
// nothing.
type Tray struct {
	phases   map[string]api.JobPhase
	statuses map[string]string
	// failedJobs and failedSyncs failed and were not seen yet.
	failedJobs  map[string]bool
	failedSyncs map[string]bool
}

// Update takes the workspace as it is now and returns what ended since the
// last Update.
func (thisRef *Tray) Update(state *api.Snapshot) []Notice {
	if state == nil {
		return nil
	}
	if thisRef.phases == nil {
		thisRef.phases, thisRef.statuses = map[string]api.JobPhase{}, map[string]string{}
		thisRef.failedJobs, thisRef.failedSyncs = map[string]bool{}, map[string]bool{}
	}
	notices := []Notice{}
	jobs := map[string]bool{}
	for _, job := range state.Jobs {
		jobs[job.ID] = true
		before, known := thisRef.phases[job.ID]
		thisRef.phases[job.ID] = job.Phase
		if !known || before == job.Phase || !Ended(job) || job.Phase == api.Cancelled {
			continue
		}
		failed := job.Phase == api.Failed || len(job.Failures) > 0
		if failed {
			thisRef.failedJobs[job.ID] = true
		}
		if job.Pairing != "" {
			continue // its pairing tells
		}
		notices = append(notices, jobNotice(state, job, failed))
	}
	for id := range thisRef.phases {
		if !jobs[id] {
			delete(thisRef.phases, id)
			delete(thisRef.failedJobs, id)
		}
	}
	pairings := map[string]bool{}
	for _, pairing := range state.Pairings {
		pairings[pairing.ID] = true
		before, known := thisRef.statuses[pairing.ID]
		thisRef.statuses[pairing.ID] = pairing.LastStatus
		if !known || before != "running" || pairing.LastStatus == "running" || pairing.LastStatus == "" {
			continue
		}
		failed := strings.HasPrefix(pairing.LastStatus, "failed")
		if failed {
			thisRef.failedSyncs[pairing.ID] = true
		}
		notices = append(notices, pairingNotice(state, pairing, failed))
	}
	for id := range thisRef.statuses {
		if !pairings[id] {
			delete(thisRef.statuses, id)
			delete(thisRef.failedSyncs, id)
		}
	}
	return notices
}

func jobNotice(state *api.Snapshot, job api.Job, failed bool) Notice {
	what, where := Describe(job, func(place api.Place) string { return DisplayOf(state, place) })
	body := what
	if where != "" {
		body += " → " + where
	}
	title := strings.TrimSuffix(Verb(job.Kind), "…") + " done"
	if failed {
		title = FailureText(job)
		if index := strings.IndexByte(title, '\n'); index >= 0 {
			body = title[index+1:] + "\n" + body
			title = title[:index]
		}
	}
	return Notice{Title: title, Body: body, Failed: failed, Job: job.ID}
}

func pairingNotice(state *api.Snapshot, pairing api.Pairing, failed bool) Notice {
	name := pairing.Name
	if name == "" {
		name = pairing.ID
	}
	body := DisplayOf(state, pairing.Source) + " → " + DisplayOf(state, pairing.Target)
	if failed {
		return Notice{Title: "Sync " + name + " failed", Body: strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(pairing.LastStatus, "failed"), ":")) + "\n" + body,
			Failed: true, Pairing: pairing.ID}
	}
	return Notice{Title: "Sync " + name + " done", Body: body, Pairing: pairing.ID}
}

// SeenJobs: the person looked at the jobs; their failures are no longer
// news.
func (thisRef *Tray) SeenJobs() { clear(thisRef.failedJobs) }

// SeenSyncs: the person looked at the pairings.
func (thisRef *Tray) SeenSyncs() { clear(thisRef.failedSyncs) }

// Icon is the icon's state for the workspace as it is now.
func (thisRef *Tray) Icon(state *api.Snapshot) TrayIcon {
	if len(thisRef.failedJobs) > 0 || len(thisRef.failedSyncs) > 0 {
		return TrayFailed
	}
	if len(Running(state)) > 0 {
		return TrayBusy
	}
	return TrayIdle
}

// Running are the jobs at work: planning, running or asking.
func Running(state *api.Snapshot) []api.Job {
	running := []api.Job{}
	if state == nil {
		return running
	}
	for _, job := range state.Jobs {
		if Active(job) {
			running = append(running, job)
		}
	}
	return running
}

// TrayTooltip is the icon's tooltip: the running jobs' progress, a line
// each, or what the icon says.
func TrayTooltip(state *api.Snapshot, icon TrayIcon, connected bool, progress func(job string) *api.JobProgress) string {
	lines := []string{"commander"}
	if !connected {
		return "commander — the daemon is not reached"
	}
	running := Running(state)
	for _, job := range running {
		line := Verb(job.Kind)
		what, _ := Describe(job, func(api.Place) string { return "" })
		if what != "" {
			line += " " + Shorten(what, 40)
		}
		shown := ShownOf(job, progress(job.ID))
		if p := progress(job.ID); p != nil {
			line += fmt.Sprintf(" %d%%", shown.Total)
			if speed := Rate(p.Rate); speed != "" {
				line += " · " + speed
			}
			if left := Duration(p.Left); left != "" {
				line += " · " + left + " left"
			}
		} else if job.Phase == api.Asking {
			line += " · waiting for an answer"
		}
		lines = append(lines, line)
	}
	if len(running) == 0 {
		switch icon {
		case TrayFailed:
			lines = append(lines, "a job failed — see Jobs…")
		default:
			lines = append(lines, "no jobs running")
		}
	}
	return strings.Join(lines, "\n")
}

// Shorten cuts text to at most n runes, with an ellipsis.
func Shorten(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n-1]) + "…"
}
