package model

import (
	"fmt"
	"strings"

	api "github.com/codemodify/commander/commanderapi"
)

// What the jobs' dialogs show of a job: its verb and icon, its phase,
// which jobs the queue lists, and a running job's progress as text.

// Ended tells whether a job is over.
func Ended(job api.Job) bool {
	return job.Phase == api.Done || job.Phase == api.Failed || job.Phase == api.Cancelled
}

// Active tells whether a job is doing something or waiting on a person.
func Active(job api.Job) bool {
	return job.Phase == api.Planning || job.Phase == api.Running || job.Phase == api.Asking
}

// Verb is the progress dialog's title for a job: "Copying…".
func Verb(kind api.JobKind) string {
	verbs := map[api.JobKind]string{
		api.CopyJob: "Copying", api.MoveJob: "Moving", api.DeleteJob: "Deleting", api.MirrorJob: "Syncing",
		api.UnpackJob: "Unpacking", api.PackJob: "Packing", api.DownloadJob: "Downloading",
	}
	verb, ok := verbs[kind]
	if !ok {
		verb = "Working"
	}
	return verb + "…"
}

// VerbOf is Verb of a job: a delete to the trash "Moving to the trash…"
// (the owner, 2026-11-21, the web's jobsmodel.ts).
func VerbOf(job api.Job) string {
	if job.Kind == api.DeleteJob && job.Trash {
		return "Moving to the trash…"
	}
	return Verb(job.Kind)
}

// KindLabel is the queue's type column: "copy", "sync" for a pairing's
// run.
func KindLabel(job api.Job) string {
	if job.Pairing != "" || job.Kind == api.MirrorJob {
		return "sync"
	}
	if job.Kind == "" {
		return "job"
	}
	if job.Kind == api.DeleteJob && job.Trash {
		return "trash"
	}
	return string(job.Kind)
}

// KindIcon is the pkg/icons name of a job's kind.
func KindIcon(kind api.JobKind) string {
	switch kind {
	case api.CopyJob, api.UnpackJob:
		return "copy"
	case api.PackJob:
		return "pack"
	case api.MoveJob:
		return "cut"
	case api.DeleteJob:
		return "trash"
	case api.MirrorJob:
		return "sync"
	case api.DownloadJob:
		return "download"
	}
	return "file"
}

// PhaseLabel is a phase as the queue shows it ("asking" read "prompt" in
// the old UI).
func PhaseLabel(job api.Job) string {
	if job.Resumable && !Ended(job) {
		return "interrupted"
	}
	if job.Phase == api.Asking {
		return "prompt"
	}
	return string(job.Phase)
}

// Queued lists the jobs the queue shows: all but those done or cancelled,
// in the daemon's order.
func Queued(jobs []api.Job) []api.Job {
	shown := []api.Job{}
	for _, job := range jobs {
		if job.Phase != api.Done && job.Phase != api.Cancelled {
			shown = append(shown, job)
		}
	}
	return shown
}

// Waiting counts the jobs waiting to be started.
func Waiting(jobs []api.Job) int {
	count := 0
	for _, job := range jobs {
		if job.Phase == api.Queued {
			count++
		}
	}
	return count
}

// Describe is a job's what and where: "a.txt, b" and "/home/ana/backup",
// "a.txt" and "" for a delete, the URL for a download.
func Describe(job api.Job, display func(api.Place) string) (what, where string) {
	if job.Kind == api.DownloadJob {
		what = job.URL
	} else {
		names := make([]string, len(job.Sources))
		for index, place := range job.Sources {
			names[index] = BaseName(place.Path)
			if names[index] == "" {
				names[index] = place.Path
			}
		}
		what = strings.Join(names, ", ")
	}
	if job.Kind != api.DeleteJob && !job.Target.Equal(api.Place{}) {
		where = display(job.Target)
	}
	return what, where
}

// Messages are a job's failures and its error.
func Messages(job api.Job) []string {
	messages := append([]string{}, job.Failures...)
	if job.Error != "" {
		messages = append(messages, job.Error)
	}
	return messages
}

// Shown is what the progress dialog shows of a job.
type Shown struct {
	// File is the file being worked on, Current its percent; Total the
	// whole job's.
	File    string
	Current int
	Total   int
	// Meta: "1.0 MB / 4.0 MB · 3 / 10 files · 2.0 MB/s · 2s left";
	// Messages the failures and the error.
	Meta     string
	Messages string
}

// ShownOf makes the progress dialog's view of a job from its state and its
// last progress (nil: none yet).
func ShownOf(job api.Job, progress *api.JobProgress) Shown {
	parts := []string{}
	var file *api.FileProgress
	if progress != nil && len(progress.Current) > 0 {
		file = &progress.Current[0]
	}
	if progress != nil {
		parts = append(parts, Size(progress.BytesDone)+" / "+Size(progress.BytesTotal))
		parts = append(parts, fmt.Sprintf("%d / %d files", progress.FilesDone, progress.FilesTotal))
	} else if job.Phase == api.Planning {
		parts = append(parts, "counting…")
	} else if job.Phase == api.Queued {
		parts = append(parts, "queued")
	}
	switch {
	case job.Phase == api.Paused:
		parts = append(parts, "paused")
	case job.Phase == api.Asking:
		parts = append(parts, "waiting for an answer")
	case progress != nil:
		if speed := Rate(progress.Rate); speed != "" {
			parts = append(parts, speed)
		}
		if left := Duration(progress.Left); left != "" {
			parts = append(parts, left+" left")
		}
	}
	shown := Shown{Meta: strings.Join(parts, " · "), Messages: strings.Join(Messages(job), "\n")}
	if file != nil {
		shown.File = file.Path
		shown.Current = Percent(file.Done, file.Size)
	}
	if progress != nil {
		if progress.BytesTotal > 0 {
			shown.Total = Percent(progress.BytesDone, progress.BytesTotal)
		} else {
			shown.Total = Percent(progress.FilesDone, progress.FilesTotal)
		}
	}
	return shown
}

// FailureText is what the renderer tells when a job it watched fails, or
// ends with failures; "" when it went well.
func FailureText(job api.Job) string {
	switch {
	case job.Phase == api.Failed:
		text := string(job.Kind) + " failed"
		if job.Error != "" {
			text += ": " + job.Error
		}
		if len(job.Failures) > 0 {
			text += "\n" + strings.Join(job.Failures, "\n")
		}
		return text
	case job.Phase == api.Done && len(job.Failures) > 0:
		return fmt.Sprintf("%s finished; %d failed:\n%s", job.Kind, len(job.Failures), strings.Join(job.Failures, "\n"))
	}
	return ""
}
