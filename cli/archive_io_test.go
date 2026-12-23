package cli

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"txtar"
)

func TestArchiveInputErrorsPreserveOutput(t *testing.T) {
	input := fstest.MapFS{
		"file":          {Data: []byte("value\n")},
		"archive.txtar": {Data: []byte("description\n-- previous --\nold\n")},
	}
	readFile := func(path string) ([]byte, error) { return fs.ReadFile(input, path) }
	walk := func(path string, fn fs.WalkDirFunc) error { return fs.WalkDir(input, path, fn) }
	stat := func(path string) (fs.FileInfo, error) { return fs.Stat(input, path) }

	var output bytes.Buffer
	if err := createArchive(&output, walk, readFile, false, false, false, "", -1, []string{"file", "missing"}); err == nil || output.Len() != 0 {
		t.Fatalf("create must reject missing input before writing: output=%q err=%v", output.String(), err)
	}
	if err := createArchive(&output, walk, readFile, false, false, false, "[", -1, []string{"file"}); !errors.Is(err, filepath.ErrBadPattern) || output.Len() != 0 {
		t.Fatalf("create must reject invalid glob: output=%q err=%v", output.String(), err)
	}

	writes := 0
	save := func(_ string, _ []byte) error { writes++; return nil }
	for _, recursive := range []bool{false, true} {
		err := addToArchive(readFile, walk, stat, save, recursive, false, "archive.txtar", []string{"file", "missing"})
		if err == nil || writes != 0 {
			t.Fatalf("add recursive=%v must reject missing input before writing: writes=%d err=%v", recursive, writes, err)
		}
	}
	if err := deleteFromArchive(readFile, save, "archive.txtar", []string{"previous", "["}); !errors.Is(err, filepath.ErrBadPattern) || writes != 0 {
		t.Fatalf("delete must reject invalid glob: writes=%d err=%v", writes, err)
	}

	saveFailure := errors.New("write failed")
	if err := addToArchive(readFile, walk, stat, func(_ string, data []byte) error {
		a := txtar.Parse(data)
		if len(a.Files) != 2 || a.Files[1].Name != "file" {
			t.Fatalf("incorrect proposed archive: %q", data)
		}
		return saveFailure
	}, false, false, "archive.txtar", []string{"file"}); !errors.Is(err, saveFailure) {
		t.Fatalf("add must propagate save failure: %v", err)
	}
}

func TestCatSelectionPreflightAndRawTail(t *testing.T) {
	for _, tc := range []struct {
		name     string
		patterns []string
		want     string
		wantErr  bool
	}{
		{"missing later member", []string{"first", "missing"}, "", true},
		{"malformed later pattern", []string{"first", "["}, "", true},
		{"raw final bytes", []string{"last", "first", "last"}, "tailone\ntail", false},
		{"empty member", []string{"empty"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := catArchive(strings.NewReader("-- first --\none\n-- empty --\n-- last --\ntail"), &out, true, tc.patterns)
			if (err != nil) != tc.wantErr || out.String() != tc.want {
				t.Fatalf("output=%q err=%v", out.String(), err)
			}
		})
	}
}

type shortOutput struct{}

func (shortOutput) Write([]byte) (int, error) { return 0, nil }

func TestOutputFailure(t *testing.T) {
	input := fstest.MapFS{"file": {Data: []byte("data\n")}}
	err := createArchive(shortOutput{}, func(path string, fn fs.WalkDirFunc) error { return fs.WalkDir(input, path, fn) }, func(path string) ([]byte, error) { return fs.ReadFile(input, path) }, false, false, false, "", -1, []string{"file"})
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
}

func TestReplaceArchivePreservesModeAndRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txtar")
	if err := os.WriteFile(path, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceArchive(path, []byte("new\n")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "new\n" {
		t.Fatalf("archive=%q err=%v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 && os.PathSeparator != '\\' {
		t.Fatalf("mode: %v %v", info, err)
	}
	if err := replaceArchive(dir, []byte("invalid\n")); err == nil {
		t.Fatal("accepted directory destination")
	}
	got, err = os.ReadFile(path)
	if err != nil || string(got) != "new\n" {
		t.Fatalf("archive changed after rejected update=%q err=%v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files left: %v %v", entries, err)
	}
}
