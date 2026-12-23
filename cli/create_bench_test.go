package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkCreate(b *testing.B) {
	// Setup temporary directory structure once
	tmpDir, err := os.MkdirTemp("", "bench-create")
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Generate 1000 files in nested directories
	for i := 0; i < 1000; i++ {
		dir := filepath.Join(tmpDir, fmt.Sprintf("dir%d", i%10))
		if err := os.MkdirAll(dir, 0755); err != nil {
			b.Fatal(err)
		}
		file := filepath.Join(dir, fmt.Sprintf("file%d.txt", i))
		if err := os.WriteFile(file, []byte("content"), 0644); err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Run Create on the temp directory
		// We use recursive=true, trim=false, follow=false, glob="", depth=-1
		if err := createArchive(io.Discard, filepath.WalkDir, os.ReadFile, true, false, false, "", -1, []string{tmpDir}); err != nil {
			b.Fatal(err)
		}
	}
}
