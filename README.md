# txtar

`txtar` is a Go package and CLI tool for the txtar archive format, forked from [golang.org/x/tools/txtar](https://cs.opensource.google/go/x/tools/+/master:txtar/).

This project extends the original library with significant enhancements, including:

- **Read/Write Library**: Adds support for modifying archives programmatically (`Set`, `Delete`).
- **Extended Filesystem**: Implements a full `fs.FS` interface with write capabilities (`Create`, `Remove`, `Rename`), which the original library lacks.
- **Streaming Version**: Creating a streaming version for efficient processing of large archives.
- **CLI Version**: A comprehensive command-line tool for creating, extracting, and managing archives.

## Installation

```bash
go install github.com/username/txtar/cmd/txtar@latest
```

## CLI Usage

The `txtar` CLI provides commands to manage txtar archives.

### Create

Create a new archive from files or directories. All requested paths must be readable before archive output is written. A shell redirection can still truncate its own destination; use `add` to update an existing archive.

```bash
txtar create -r directory > archive.txtar
```

Flags:
- `-r, --recursive`: Recursive (default: false)
- `-t, --trim`: Trim directory prefix (default: false)
- `--name`: Name filter (glob pattern)
- `--depth`: Max depth

### List

List files in an archive.

```bash
txtar list archive.txtar
```

### Extract

Extract files from an archive to a specified directory.

```bash
# Extract all files to current directory
txtar extract archive.txtar

# Extract specific files to a directory
txtar extract -d ./output archive.txtar file1 file2
```

Flags:
- `-d, --dir`: Output directory (default: ".")

### Add / Append

Add files to an existing archive (or create it if missing). Use `-r` for directories. A missing or unreadable requested file fails the operation without changing the original archive. Updates replace the complete regular archive file only after all inputs have been read.

```bash
txtar add archive.txtar file1 file2
```

### Delete

Delete files from an archive using names or glob patterns. Missing members are ignored; malformed patterns fail before writing.

```bash
txtar delete archive.txtar file1
```

### Cat

Extract content or display the archive. With `-t` and selected names or glob patterns, every pattern must match before any output is written. Matches retain the requested pattern order and original content bytes. A malformed pattern or missing member returns a nonzero exit status.

```bash
# Display archive content
txtar cat archive.txtar

# Extract file content
txtar cat -t archive.txtar file1
```

### Comment / Description

Both commands view or edit the archive preamble (text before its first file). Editing preserves the original member bytes.

```bash
# View the preamble
txtar comment archive.txtar
# Replace with text or file contents (including stdin)
txtar comment -c "New description" archive.txtar
txtar comment -f description.txt archive.txtar
printf '%s\n' "New description" | txtar comment -f - archive.txtar
# Clear the preamble
txtar comment --comment "" archive.txtar
# Replace, append, or edit lines using description
txtar description -r archive.txtar "New description"
txtar description -a archive.txtar "Additional information"
txtar description -e 2-3 archive.txtar "Replacement lines"
```

Line ranges are one-based and inclusive, and must be within the existing preamble. An empty replacement clears the preamble, an empty append makes no changes, and an empty line-range replacement deletes the selected lines. Select exactly one edit mode; conflicting modes, invalid ranges, and text without an edit mode fail without changing the archive.

## Library Usage

### Archive Read/Write

The `Archive` struct now supports direct modification:

```go
a := new(txtar.Archive)
a.Set("file.txt", []byte("content"))
a.Delete("file.txt")
```

### FileSystem

The library provides a filesystem implementation that supports standard `fs.FS` operations as well as write operations:

```go
fsys, err := txtar.FS(a)

// Create a new file within the archive
w, err := fsys.Create("file.txt")
if err != nil {
    log.Fatal(err)
}
w.Write([]byte("content"))
w.Close()

// Read the file using standard fs.FS
data, err := fs.ReadFile(fsys, "file.txt")
```

## Regenerate the CLI

Edit command declarations in `cli/commands.go`, then run `go generate .` from the repository root with Go 1.26 or newer. The generator version is pinned in `generate.go`. Generated command files are checked in; ordinary builds do not require the generator or its dependencies.

## License

BSD-style (see LICENSE).
