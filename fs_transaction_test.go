package txtar_test

import (
	"bytes"
	"errors"
	"io/fs"
	"testing"
	"txtar"
)

func TestFileSystemRejectedMutationPreservesArchive(t *testing.T) {
	for _, name := range []string{"create collision", "rename collision", "create below file"} {
		t.Run(name, func(t *testing.T) {
			original := []byte("comment\n-- file --\noriginal\n-- dir/item --\nchild\n")
			a := txtar.Parse(original)
			f, err := txtar.FS(a)
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "rename collision":
				err = f.Rename("file", "dir")
			default:
				dest := "dir"
				if name == "create below file" {
					dest = "file/item"
				}
				w, e := f.Create(dest)
				if e != nil {
					t.Fatal(e)
				}
				if _, e := w.Write([]byte("new\n")); e != nil {
					t.Fatal(e)
				}
				err = w.Close()
			}
			if err == nil {
				t.Fatal("expected rejected mutation")
			}
			if !bytes.Equal(txtar.Format(a), original) {
				t.Fatalf("archive changed: %s", txtar.Format(a))
			}
			if _, err := txtar.FS(a); err != nil {
				t.Fatal(err)
			}
			for file, want := range map[string]string{"file": "original\n", "dir/item": "child\n"} {
				got, err := fs.ReadFile(f, file)
				if err != nil || string(got) != want {
					t.Fatalf("%s: got %q %v", file, got, err)
				}
			}
		})
	}
}

func TestFileSystemSameNameRenameAndWriterLifecycle(t *testing.T) {
	a := txtar.Parse([]byte("-- file --\ndata\n"))
	f, err := txtar.FS(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Rename("file", "file"); err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(f, "file")
	if err != nil || string(got) != "data\n" {
		t.Fatalf("same-name rename: %q %v", got, err)
	}
	w, err := f.Create("new")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("later")); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("write after close: %v", err)
	}
	if err := w.Close(); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("second close: %v", err)
	}
	got, err = fs.ReadFile(f, "new")
	if err != nil || string(got) != "new" {
		t.Fatalf("after close: %q %v", got, err)
	}
}
