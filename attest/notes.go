package main

import (
	"strings"
	"time"
)

const pushAttempts = 5

// pushNotes publishes the local notes ref. It first fetches the remote notes
// into a side ref and merges them with -s ours (two notes on one tree are both
// valid), then pushes, and repeats when another clone pushed in between.
func (a *app) pushNotes(remote, ref string) error {
	if _, err := a.gitLine("rev-parse", "--verify", "--quiet", ref); err != nil {
		return fail(exitError, "no local %s to push", ref)
	}
	var last error
	for attempt := 1; attempt <= pushAttempts; attempt++ {
		if attempt > 1 {
			a.logf("notes push rejected (attempt %d); fetching and merging again", attempt-1)
			time.Sleep(time.Duration(attempt*attempt) * 50 * time.Millisecond)
		}
		if last = a.mergeRemoteNotes(remote, ref); last != nil {
			continue
		}
		_, last = a.gitEnv([]string{"ATTEST_INNER_PUSH=1"}, nil, "push", "--no-verify", "--quiet", remote, ref+":"+ref)
		if last == nil {
			a.logf("pushed %s to %s", ref, remote)
			return nil
		}
	}
	return fail(exitError, "could not push %s: %v", ref, last)
}

func (a *app) mergeRemoteNotes(remote, ref string) error {
	side := ref + "-remote"
	_, _ = a.git(nil, "update-ref", "-d", side)
	_, err := a.gitEnv([]string{"LC_ALL=C"}, nil, "fetch", "--quiet", "--no-tags", remote, "+"+ref+":"+side)
	if err != nil {
		if strings.Contains(err.Error(), "couldn't find remote ref") {
			return nil
		}
		return err
	}
	if _, err := a.gitLine("rev-parse", "--verify", "--quiet", ref); err != nil {
		_, err = a.git(nil, "update-ref", ref, side)
		return err
	}
	_, err = a.git(nil, "notes", "--ref="+ref, "merge", "--quiet", "-s", "ours", side)
	return err
}

// notesPublished reports whether the remote notes ref already holds every
// local note, so a push with nothing new costs one ls-remote.
func (a *app) notesPublished(remote, ref string) bool {
	local, err := a.gitLine("rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return true
	}
	out, err := a.gitLine("ls-remote", remote, ref)
	if err != nil || out == "" {
		return false
	}
	theirs, _, _ := strings.Cut(out, "\t")
	if theirs == local {
		return true
	}
	_, err = a.git(nil, "merge-base", "--is-ancestor", local, theirs)
	return err == nil
}
