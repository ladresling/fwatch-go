package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func TestScanDetectsCreateModifyRemove(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt", "one")
	prev, err := Scan(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(prev) != 1 {
		t.Fatalf("expected 1 file, got %d", len(prev))
	}
	writeFile(t, dir, "a.txt", "one plus more bytes")
	writeFile(t, dir, "b.txt", "two")
	next, err := Scan(dir)
	if err != nil {
		t.Fatalf("rescan: %v", err)
	}
	events := Diff(prev, next)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %v", events)
	}
	if events[0].Path != "a.txt" || events[0].Kind != KindModified {
		t.Fatalf("unexpected first event: %v", events[0])
	}
	if events[1].Path != "b.txt" || events[1].Kind != KindCreated {
		t.Fatalf("unexpected second event: %v", events[1])
	}
	if err := os.Remove(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	last, err := Scan(dir)
	if err != nil {
		t.Fatalf("third scan: %v", err)
	}
	events = Diff(next, last)
	if len(events) != 1 || events[0].Kind != KindRemoved {
		t.Fatalf("expected removal, got %v", events)
	}
}

func TestDebouncerCoalescesBurst(t *testing.T) {
	start := time.Unix(0, 0)
	d := NewDebouncer(200 * time.Millisecond)
	first := d.Add([]Event{{Path: "src/main.go", Kind: KindModified}}, start)
	if len(first) != 0 {
		t.Fatalf("event released too early: %v", first)
	}
	d.Add([]Event{{Path: "src/main.go", Kind: KindModified}}, start.Add(50*time.Millisecond))
	if quiet := d.Flush(start.Add(100 * time.Millisecond)); len(quiet) != 0 {
		t.Fatalf("window not honoured: %v", quiet)
	}
	out := d.Flush(start.Add(300 * time.Millisecond))
	if len(out) != 1 || out[0].Path != "src/main.go" {
		t.Fatalf("expected single coalesced event, got %v", out)
	}
}

func TestParseIgnoreAndFilter(t *testing.T) {
	src := "# comments are skipped\n\n*.log\nbuild/\n"
	patterns, err := ParseIgnore(strings.NewReader(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(patterns) != 2 {
		t.Fatalf("expected 2 patterns, got %v", patterns)
	}
	events := []Event{
		{Path: "app.log", Kind: KindModified},
		{Path: "cmd/app/main.go", Kind: KindCreated},
	}
	kept := Filter(events, patterns)
	if len(kept) != 1 || kept[0].Path != "cmd/app/main.go" {
		t.Fatalf("filter kept %v", kept)
	}
	if _, err := ParseIgnore(strings.NewReader("[unclosed\n")); err == nil {
		t.Fatal("expected error for malformed pattern")
	}
}
