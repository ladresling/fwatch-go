package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Kind enumerates the change classes the watcher reports.
type Kind string

const (
	KindCreated  Kind = "created"
	KindModified Kind = "modified"
	KindRemoved  Kind = "removed"
)

// Event is a single debounced filesystem change.
type Event struct {
	Path string
	Kind Kind
	At   time.Time
}

func (e Event) String() string {
	return fmt.Sprintf("%s %s", e.Kind, e.Path)
}

// fileState captures the metadata used to detect a change.
type fileState struct {
	Size    int64
	ModTime time.Time
}

// Snapshot maps cleaned relative paths to their last observed state.
type Snapshot map[string]fileState

// Scan walks root and records every regular file it finds.
func Scan(root string) (Snapshot, error) {
	snap := make(Snapshot)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		snap[filepath.ToSlash(rel)] = fileState{Size: info.Size(), ModTime: info.ModTime()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return snap, nil
}

// Diff compares two snapshots and returns deterministic events.
func Diff(prev, next Snapshot) []Event {
	var events []Event
	for p, cur := range next {
		old, ok := prev[p]
		if !ok {
			events = append(events, Event{Path: p, Kind: KindCreated})
			continue
		}
		if old.Size != cur.Size || !old.ModTime.Equal(cur.ModTime) {
			events = append(events, Event{Path: p, Kind: KindModified})
		}
	}
	for p := range prev {
		if _, ok := next[p]; !ok {
			events = append(events, Event{Path: p, Kind: KindRemoved})
		}
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Path == events[j].Path {
			return events[i].Kind < events[j].Kind
		}
		return events[i].Path < events[j].Path
	})
	return events
}

// ParseIgnore reads one glob pattern per line from r.
func ParseIgnore(r io.Reader) ([]string, error) {
	var patterns []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, err := path.Match(line, "probe"); err != nil {
			return nil, fmt.Errorf("bad pattern %q: %w", line, err)
		}
		patterns = append(patterns, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return patterns, nil
}

// Ignored reports whether p matches any ignore pattern.
func Ignored(p string, patterns []string) bool {
	base := path.Base(p)
	for _, pat := range patterns {
		if ok, _ := path.Match(pat, p); ok {
			return true
		}
		if ok, _ := path.Match(pat, base); ok {
			return true
		}
	}
	return false
}

// Filter removes ignored paths from a batch of events.
func Filter(events []Event, patterns []string) []Event {
	if len(patterns) == 0 {
		return events
	}
	out := events[:0]
	for _, ev := range events {
		if Ignored(ev.Path, patterns) {
			continue
		}
		out = append(out, ev)
	}
	return out
}
