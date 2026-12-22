package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
)

// endInTime makes certain, for one test, that a limit of a nanosecond has
// passed when the reading of a file begins: startFile gets the context once
// it is done. Else a timer ends it, later than the limit where the clock
// moves in steps (Windows) or the machine is busy, and a small file is read
// before that.
func endInTime(t *testing.T) {
	old := withTimeout
	withTimeout = func(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
		ctx, cancel := old(ctx, limit)
		if limit <= time.Nanosecond {
			<-ctx.Done()
		}
		return ctx, cancel
	}
	t.Cleanup(func() { withTimeout = old })
}

// -timeout: a file that takes longer fails with a line that names it and
// the limit, and writes nothing; the next is read; 0 is no limit.
func TestTimeout(t *testing.T) {
	endInTime(t)
	a, b := filepath.Join(fixtures, "english.pdf"), filepath.Join(fixtures, "multilingual.pdf")
	command := func(args ...string) (string, string, int) {
		var out, errs bytes.Buffer
		code := run(context.Background(), args, &out, &errs)
		return out.String(), errs.String(), code
	}
	for _, format := range []string{"json", "markdown", "html", "text"} {
		out, errs, code := command("-quiet", "-timeout", "1ns", "-format", format, a, b)
		want := ""
		for _, path := range []string{a, b} {
			want += "gofastpdf: " + path + ": not read within 1ns, the longest one file may take (-timeout)\n"
		}
		if out != "" || errs != want || code != 1 {
			t.Errorf("%s: status %d\nstandard output %q\nstandard error %q\nwant %q", format, code, out, errs, want)
		}
		whole, errs, code := command("-quiet", "-format", format, a, b)
		if whole == "" || errs != "" || code != 0 {
			t.Fatalf("%s with the default: status %d, %d bytes, %q", format, code, len(whole), errs)
		}
		if out, errs, code := command("-quiet", "-timeout", "0", "-format", format, a, b); out != whole || errs != "" || code != 0 {
			t.Errorf("%s with no limit: status %d, %q, not the output with the default", format, code, errs)
		}
	}
	if out, errs, code := command("-timeout", "-1s", a); code != 2 || out != "" || !strings.Contains(errs, "-timeout") {
		t.Errorf("a limit below 0: status %d, %q", code, errs)
	}
}

// The error of a file is the time limit's when the limit passed, even if
// the reading returned no error, and else the one the reading gave.
func TestStartFile(t *testing.T) {
	other := errors.New("another")
	if ctx, done := startFile(t.Context(), 0); ctx != t.Context() || done(nil) != nil || done(other) != other {
		t.Error("no limit changes the context or the error")
	}
	_, done := startFile(t.Context(), time.Hour)
	if err := done(other); err != other {
		t.Errorf("within the limit: %v", err)
	}
	_, done = startFile(t.Context(), time.Hour)
	if err := done(fmt.Errorf("a part: %w", context.DeadlineExceeded)); !errors.Is(err, gofastcore.ErrLimitExceeded) || !strings.Contains(err.Error(), "1h0m0s") {
		t.Errorf("past the limit, before the context says so: %v", err)
	}
	ctx, done := startFile(t.Context(), time.Nanosecond)
	<-ctx.Done()
	if err := done(nil); !errors.Is(err, gofastcore.ErrLimitExceeded) || !strings.Contains(err.Error(), "1ns") {
		t.Errorf("past the limit: %v", err)
	}
	stopped, stop := context.WithCancel(t.Context())
	ctx, done = startFile(stopped, time.Hour)
	stop()
	if err := done(ctx.Err()); err != context.Canceled {
		t.Errorf("interrupted: %v", err)
	}
}

// The help of a flag the go-fast commands share is the same sentence in
// each of them; a change here is a change to make in the other commands.
func TestSharedFlagHelp(t *testing.T) {
	_, help, status := command(t, "-h")
	if status != 0 {
		t.Fatalf("status %d: %s", status, help)
	}
	help = strings.Join(strings.Fields(help), " ")
	for _, want := range []string{
		"-images string pictures: meta (a block for each, with its place, size and alternative text), data (their bytes too, in JSON), files (saved to files, which Markdown, HTML and JSON link to) or none (no block for a picture; its alternative text is kept as a note) (default \"meta\")",
		"-images-dir string the folder pictures are saved to, which stands for -images files; without it, one beside the output: report.images for -o report.md. A picture has one file, named after its content, and no file there is ever replaced",
		"-spans report bold, italic and the like, and links, as spans; with them the names of destinations are anchors (in Markdown and HTML, which write them, on unless -spans=false is given)",
		"-emphasis in Markdown and HTML, write what is bold, italic, struck out, code, superscript or subscript as such, and in Markdown escape the characters of the text that would be read as markup within a line; -emphasis=false leaves both out and keeps the links (default true)",
		"-timeout duration the longest one file may take, with the files embedded in it; one that takes longer fails, and the next is read (0: no limit) (default 30s)",
		"-max-decoded-bytes int decompressed bytes read from a file and the files embedded in it (0: the default, 1 GiB and 8 times the size of the file; -1: no limit)",
		"-max-text-bytes int bytes of text a document and the files embedded in it may hold (0: the default, 256 MiB and 8 times the size of the file; -1: no limit)",
		"-quiet say nothing about files that were read; failures are still reported",
		"-version print the version and exit",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("the help has no %q", want)
		}
	}
}
