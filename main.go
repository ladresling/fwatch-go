package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "fwatch:", err)
		os.Exit(1)
	}
}

func run(args []string, out *os.File) error {
	flags := flag.NewFlagSet("fwatch", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	debounce := flags.Duration("debounce", 200*time.Millisecond, "quiet window before an event is emitted")
	interval := flags.Duration("interval", 50*time.Millisecond, "poll interval between rescans")
	ignorePath := flags.String("ignore", "", "file with one glob pattern per line")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *debounce < 0 || *interval <= 0 {
		return fmt.Errorf("debounce must be >= 0 and interval > 0")
	}
	root := flags.Arg(0)
	if root == "" {
		return fmt.Errorf("usage: fwatch [flags] <dir>")
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", root)
	}
	patterns, err := loadIgnore(*ignorePath)
	if err != nil {
		return err
	}
	prev, err := Scan(root)
	if err != nil {
		return err
	}
	deb := NewDebouncer(*debounce)
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	for {
		select {
		case <-stop:
			for _, ev := range deb.Flush(time.Now().Add(*debounce + time.Second)) {
				fmt.Fprintln(out, ev)
			}
			return nil
		case now := <-ticker.C:
			next, err := Scan(root)
			if err != nil {
				return err
			}
			events := Filter(Diff(prev, next), patterns)
			prev = next
			for _, ev := range deb.Add(events, now) {
				fmt.Fprintln(out, ev)
			}
		}
	}
}

func loadIgnore(p string) ([]string, error) {
	if p == "" {
		return nil, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseIgnore(f)
}
