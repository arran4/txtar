package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestInputErrorsAtCLI(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "txtar.exe")
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	archive := []byte("-- previous --\nold\n")
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][]string{
		{"create", "file", "missing"},
		{"add", "archive.txtar", "file", "missing"},
		{"add", "-r", "archive.txtar", "file", "missing"},
		{"cat", "-t", "archive.txtar", "previous", "missing"},
		{"delete", "archive.txtar", "previous", "["},
		{"list", "archive.txtar", "surplus"},
		{"comment", "-c", "new comment", "archive.txtar", "surplus"},
	} {
		t.Run(tc[0]+"/"+tc[len(tc)-1], func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "archive.txtar"), archive, 0600); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			cmd := exec.Command(binary, tc...)
			cmd.Dir = dir
			cmd.Stdout = &out
			cmd.Stderr = &stderr
			err := cmd.Run()
			if e, ok := err.(*exec.ExitError); !ok || e.ExitCode() != 1 || out.Len() != 0 || stderr.Len() == 0 {
				t.Errorf("args=%v stdout=%q stderr=%q err=%v", tc, out.String(), stderr.String(), err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "archive.txtar"))
			if err != nil || !bytes.Equal(got, archive) {
				t.Fatalf("archive changed to %q: %v", got, err)
			}
		})
	}
}
