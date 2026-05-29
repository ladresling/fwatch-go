# fwatch-go

A small polling watcher for directory trees. It rescans on an interval, diffs the
result against the previous snapshot, and prints change events once a quiet
window has passed.

## What it does

- walks the tree with `filepath.WalkDir` and records size plus mtime per file
- compares snapshots and classifies each path as created, modified, or removed
- holds events in a debouncer so a burst of writes yields one line
- skips `.git` while walking and honours an optional glob ignore file

## Usage

```
go build -o fwatch .
./fwatch src/ --debounce 200ms
```

```
modified src/main.go
created src/new_file.go
removed src/old_file.go
```

## Caveats

- polling only; no inotify or kqueue backend, so short-lived files can be missed
- mtime granularity depends on the filesystem
- the debounce window is per path, not global

## Tests

```
go test ./...
```
