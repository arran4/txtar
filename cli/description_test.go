package cli

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

type MockFS struct {
	Files map[string][]byte
	Out   bytes.Buffer
	Err   bytes.Buffer
}

func (m *MockFS) MkdirAll(path string, perm os.FileMode) error {
	return nil
}

func (m *MockFS) WriteFile(name string, data []byte, perm os.FileMode) error {
	if m.Files == nil {
		m.Files = make(map[string][]byte)
	}
	m.Files[name] = data
	return nil
}

func (m *MockFS) Stdout() io.Writer {
	return &m.Out
}

func (m *MockFS) Stderr() io.Writer {
	return &m.Err
}

func TestPreambleCommands(t *testing.T) {
	const tail = "--  padded.txt  --\r\ncontent without final newline"
	const initial = "line 1\nline 2\nline 3\n"
	ptr := func(s string) *string { return &s }
	for _, tc := range []struct {
		name            string
		comment, file   *string
		description     bool
		replace, append bool
		edit            *string
		text            []string
		want            string
		wantErr         bool
		view            bool
	}{
		{name: "comment view", view: true, want: initial},
		{name: "comment replace", comment: ptr("new"), want: "new\n"},
		{name: "comment clear", comment: ptr(""), want: ""},
		{name: "comment file", file: ptr("input"), want: "from file\n"},
		{name: "comment stdin", file: ptr("-"), want: "from stdin\n"},
		{name: "comment missing file", file: ptr("missing"), wantErr: true, want: initial},
		{name: "comment conflict", file: ptr("input"), comment: ptr(""), wantErr: true, want: initial},
		{name: "description view", description: true, view: true, want: initial},
		{name: "description replace", description: true, replace: true, text: []string{"two", "words"}, want: "two words\n"},
		{name: "description clear", description: true, replace: true, want: ""},
		{name: "description append", description: true, append: true, text: []string{"line 4"}, want: initial + "line 4\n"},
		{name: "description empty append", description: true, append: true, want: initial},
		{name: "description edit", description: true, edit: ptr("2-2"), text: []string{"changed"}, want: "line 1\nchanged\nline 3\n"},
		{name: "description edit multiple", description: true, edit: ptr("1-2"), text: []string{"changed"}, want: "changed\nline 3\n"},
		{name: "description delete lines", description: true, edit: ptr("1-2"), want: "line 3\n"},
		{name: "description invalid range", description: true, edit: ptr("2bad-2"), wantErr: true, want: initial},
		{name: "description empty range", description: true, edit: ptr(""), wantErr: true, want: initial},
		{name: "description out of range", description: true, edit: ptr("2-99"), wantErr: true, want: initial},
		{name: "description conflicting modes", description: true, replace: true, append: true, text: []string{"changed"}, wantErr: true, want: initial},
		{name: "description text without mode", description: true, text: []string{"ignored"}, wantErr: true, want: initial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{"archive": {Data: []byte(initial + tail)}, "input": {Data: []byte("from file")}}
			readFile := func(path string) ([]byte, error) { return fs.ReadFile(fsys, path) }
			writes := 0
			writeFile := func(path string, data []byte) error {
				writes++
				fsys[path] = &fstest.MapFile{Data: bytes.Clone(data)}
				return nil
			}
			var out bytes.Buffer
			var err error
			if tc.description {
				err = describeArchive(readFile, writeFile, &out, tc.replace, tc.append, tc.edit, "archive", tc.text)
			} else {
				err = commentArchive(readFile, writeFile, strings.NewReader("from stdin"), &out, tc.comment, tc.file, "archive")
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v", err)
			}
			if tc.view {
				if out.String() != tc.want || writes != 0 {
					t.Fatalf("view=%q writes=%d", out.String(), writes)
				}
			} else {
				if tc.wantErr && writes != 0 {
					t.Fatal("failed edit attempted write")
				}
				if string(fsys["archive"].Data) != tc.want+tail {
					t.Fatalf("archive=%q", fsys["archive"].Data)
				}
			}
		})
	}
}
