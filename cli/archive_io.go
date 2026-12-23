package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"txtar"
)

func readArchive(readFile func(string) ([]byte, error), path string) (*txtar.Archive, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	return txtar.Parse(data), nil
}

func writeOutput(out io.Writer, data []byte) error {
	n, err := out.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return err
}

// replaceArchive writes a complete replacement beside the destination. If
// writing or closing fails, the original remains intact.
func replaceArchive(path string, data []byte) error {
	mode := os.FileMode(0644)
	existing := false
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("archive destination %s is not a regular file", path)
		}
		mode = info.Mode().Perm()
		existing = true
	} else if !os.IsNotExist(err) {
		return err
	}

	dir, err := os.MkdirTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	f, err := os.OpenFile(filepath.Join(dir, "archive"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := writeOutput(f, data); err != nil {
		return err
	}
	if existing {
		if err := f.Chmod(mode); err != nil {
			return err
		}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
