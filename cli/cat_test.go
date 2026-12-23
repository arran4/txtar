package cli

import (
	"bytes"
	"strings"
	"testing"
	"txtar"
)

func TestCat(t *testing.T) {

	tests := []struct {
		name    string
		archive []txtar.File // using slice for deterministic order
		txt     bool
		files   []string
		wantOut string
		wantErr string
	}{
		{
			name: "cat archive (txt=false)",
			archive: []txtar.File{
				{Name: "file1", Data: []byte("content1\n")},
			},
			txt:     false,
			wantOut: "-- file1 --\ncontent1\n", // Rough expectation, will refine if needed
		},
		{
			name: "cat all files (txt=true, no args)",
			archive: []txtar.File{
				{Name: "file1", Data: []byte("content1\n")},
				{Name: "file2", Data: []byte("content2\n")},
			},
			txt:     true,
			files:   []string{},
			wantOut: "content1\ncontent2\n",
		},
		{
			name: "cat specific file",
			archive: []txtar.File{
				{Name: "file1", Data: []byte("content1\n")},
				{Name: "file2", Data: []byte("content2\n")},
			},
			txt:     true,
			files:   []string{"file1"},
			wantOut: "content1\n",
		},
		{
			name: "cat with pattern",
			archive: []txtar.File{
				{Name: "foo.txt", Data: []byte("foo\n")},
				{Name: "bar.txt", Data: []byte("bar\n")},
				{Name: "baz.go", Data: []byte("baz\n")},
			},
			txt:     true,
			files:   []string{"*.txt"},
			wantOut: "foo\nbar\n",
		},
		{
			name: "file not found",
			archive: []txtar.File{
				{Name: "file1", Data: []byte("content1\n")},
			},
			txt:     true,
			files:   []string{"missing"},
			wantOut: "",
			wantErr: "File missing not found in archive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawArchive := txtar.Format(&txtar.Archive{Files: tt.archive})
			var output bytes.Buffer
			err := catArchive(bytes.NewReader(rawArchive), &output, tt.txt, tt.files)
			stdout := output.String()

			// For txt=false, compare with raw archive content
			if !tt.txt {
				if stdout != string(rawArchive) {
					t.Errorf("got stdout %q, want %q", stdout, string(rawArchive))
				}
			} else {
				if stdout != tt.wantOut {
					t.Errorf("got stdout %q, want %q", stdout, tt.wantOut)
				}
			}

			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			} else if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("got error %v, want %q", err, tt.wantErr)
			}
		})
	}
}
