package cli

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"txtar"
	"txtar/internal/clifs"
)

// Create is a subcommand `txtar create` -- Create a new archive
//
// Flags:
//
//	recursive:	-r --recursive	(default: false)	Recursive
//	trim:		-t --trim		(default: false)	Trim directory prefix
//	follow:		-f --follow		(default: false)	Follow symlinks
//	name:		--name			(default: "")		Name filter (glob pattern)
//	depth:		--depth			(default: -1)		Max depth
//	files:		...				Files/dirs to add
func Create(recursive bool, trim bool, follow bool, name string, depth int, files ...string) error {
	return createArchive(os.Stdout, filepath.WalkDir, os.ReadFile, recursive, trim, follow, name, depth, files)
}

func createArchive(out io.Writer, walk func(string, fs.WalkDirFunc) error, readFile func(string) ([]byte, error), recursive, trim, follow bool, name string, depth int, files []string) error {
	if _, err := filepath.Match(name, ""); err != nil {
		return fmt.Errorf("invalid name pattern %q: %w", name, err)
	}
	a := new(txtar.Archive)
	for _, file := range files {
		err := walk(file, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			rel, err := filepath.Rel(file, path)
			if err != nil {
				return err
			}

			// Calculate depth
			depthCount := 0
			if rel != "." {
				depthCount = strings.Count(rel, string(os.PathSeparator)) + 1
			}

			if d.IsDir() {
				if !recursive && rel != "." {
					return filepath.SkipDir
				}
				if depth >= 0 && depthCount > depth {
					return filepath.SkipDir
				}
				return nil
			}

			// Skip symlinks to avoid including files outside the intended scope
			if !follow && d.Type()&os.ModeSymlink != 0 {
				return nil
			}

			if depth >= 0 && depthCount > depth {
				return nil
			}

			// Apply filters
			if name != "" {
				matched, _ := filepath.Match(name, filepath.Base(path))
				if !matched {
					return nil
				}
			}

			data, err := readFile(path)
			if err != nil {
				return err
			}

			storeName := path
			if trim {
				if rel == "." {
					storeName = filepath.Base(path)
				} else {
					storeName = rel
				}
			}

			a.Set(storeName, data)
			return nil
		})
		if err != nil {
			return fmt.Errorf("walking path %s: %w", file, err)
		}
	}
	return writeOutput(out, txtar.Format(a))
}

// List is a subcommand `txtar list` -- List files in archive with index, offset, size, name
//
// Flags:
//
//	archive:	@1	Archive file
func List(archive string) {
	f, err := os.Open(archive)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening archive: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = f.Close() }()

	r := txtar.NewReader(f)

	// Calculate offsets
	// Start with comment
	comment, err := r.ReadComment()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading archive comment: %v\n", err)
		os.Exit(1)
	}
	offset := int64(len(txtar.FixNL(comment)))

	// Reuse buffer for reading content
	buf := make([]byte, 32*1024)

	i := 0
	for {
		header, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading archive entry: %v\n", err)
			os.Exit(1)
		}

		realSize, endsInNL, err := consumeAndCount(r, buf)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading archive content: %v\n", err)
			os.Exit(1)
		}

		size := realSize
		if realSize > 0 && !endsInNL {
			size++
		}

		fmt.Printf("%d %d %d %s\n", i, offset, size, header.Name)

		marker := fmt.Sprintf("-- %s --\n", header.Name)
		offset += int64(len(marker))
		offset += size

		i++
	}
}

func consumeAndCount(r io.Reader, buf []byte) (int64, bool, error) {
	var size int64
	var lastByte byte
	for {
		n, err := r.Read(buf)
		if n > 0 {
			size += int64(n)
			lastByte = buf[n-1]
		}
		if err == io.EOF {
			// If size > 0, check if last byte was newline
			return size, size > 0 && lastByte == '\n', nil
		}
		if err != nil {
			return size, false, err
		}
	}
}

// Add is a subcommand `txtar add` -- Add files to archive
//
// Flags:
//
//	recursive:	-r --recursive	(default: false)	Recursive
//	follow:		-f --follow		(default: false)	Follow symlinks
//	archive:	@1	Archive file
//	files:		...	Files to add
func Add(recursive bool, follow bool, archive string, files ...string) error {
	return addToArchive(os.ReadFile, filepath.WalkDir, os.Stat, replaceArchive, recursive, follow, archive, files)
}

func addToArchive(readFile func(string) ([]byte, error), walk func(string, fs.WalkDirFunc) error, stat func(string) (fs.FileInfo, error), writeFile func(string, []byte) error, recursive, follow bool, archive string, files []string) error {
	a, err := readArchive(readFile, archive)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("reading archive: %w", err)
		}
		a = new(txtar.Archive)
	}

	for _, file := range files {
		if recursive {
			err := walk(file, func(path string, info fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if info.IsDir() || (!follow && info.Type()&os.ModeSymlink != 0) {
					return nil
				}
				data, err := readFile(path)
				if err != nil {
					return err
				}
				a.Set(path, data)
				return nil
			})
			if err != nil {
				return fmt.Errorf("walking path %s: %w", file, err)
			}
		} else {
			info, err := stat(file)
			if err != nil {
				return fmt.Errorf("stating file %s: %w", file, err)
			}
			if info.IsDir() {
				return fmt.Errorf("%s is a directory (use -r)", file)
			}
			data, err := readFile(file)
			if err != nil {
				return fmt.Errorf("reading file %s: %w", file, err)
			}
			a.Set(file, data)
		}
	}
	return writeFile(archive, txtar.Format(a))
}

// Append is a subcommand `txtar append` -- Alias for add
//
// Flags:
//
//	recursive:	-r --recursive	(default: false)	Recursive
//	follow:		-f --follow		(default: false)	Follow symlinks
//	archive:	@1	Archive file
//	files:		...	Files to append
func Append(recursive bool, follow bool, archive string, files ...string) error {
	return Add(recursive, follow, archive, files...)
}

// Delete is a subcommand `txtar delete` -- Delete files from archive
//
// Flags:
//
//	archive:	@1	Archive file
//	files:		...	Files to delete (names or glob patterns)
func Delete(archive string, files ...string) error {
	return deleteFromArchive(os.ReadFile, replaceArchive, archive, files)
}

func deleteFromArchive(readFile func(string) ([]byte, error), writeFile func(string, []byte) error, archive string, files []string) error {
	a, err := readArchive(readFile, archive)
	if err != nil {
		return fmt.Errorf("reading archive: %w", err)
	}
	var toDelete []string
	for _, pattern := range files {
		if strings.ContainsAny(pattern, "*?[]") {
			if _, err := filepath.Match(pattern, ""); err != nil {
				return fmt.Errorf("invalid member pattern %q: %w", pattern, err)
			}
			for _, f := range a.Files {
				if matched, _ := filepath.Match(pattern, f.Name); matched {
					toDelete = append(toDelete, f.Name)
				}
			}
		} else {
			toDelete = append(toDelete, pattern)
		}
	}
	for _, name := range toDelete {
		a.Delete(name)
	}
	return writeFile(archive, txtar.Format(a))
}

// Cat is a subcommand `txtar cat` -- Extract or display archive content
//
// Flags:
//
//	archive:	@1				Archive file
//	txt:		-t --txt		(default: false)	Extract/cat content of files inside archive
//	files:		...				Files to extract (names in archive)
func Cat(archive string, txt bool, files ...string) error {
	f, err := os.Open(archive)
	if err != nil {
		return fmt.Errorf("reading archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	return catArchive(f, os.Stdout, txt, files)
}

func catArchive(in io.Reader, out io.Writer, txt bool, files []string) error {
	if !txt {
		_, err := io.Copy(out, in)
		return err
	}
	r := txtar.NewReader(in)
	if len(files) == 0 {
		for _, err := range r.All() {
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, r); err != nil {
				return err
			}
		}
		return nil
	}
	for _, pattern := range files {
		if _, err := filepath.Match(pattern, ""); err != nil {
			return fmt.Errorf("invalid member pattern %q: %w", pattern, err)
		}
	}
	// Validate each selection before emitting content. Preserve the user's
	// pattern order (including repeated matches) and raw member bytes.
	selected := make([][][]byte, len(files))
	for entry, err := range r.All() {
		if err != nil {
			return err
		}
		var matches []int
		for i, pattern := range files {
			if matched, _ := filepath.Match(pattern, entry.Name); matched {
				matches = append(matches, i)
			}
		}
		if len(matches) == 0 {
			continue
		}
		data, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		for _, i := range matches {
			selected[i] = append(selected[i], data)
		}
	}
	for i, entries := range selected {
		if len(entries) == 0 {
			return fmt.Errorf("File %s not found in archive", files[i])
		}
	}
	for _, entries := range selected {
		for _, data := range entries {
			if err := writeOutput(out, data); err != nil {
				return err
			}
		}
	}
	return nil
}

// Comment is a subcommand `txtar comment` -- Show or set archive comment
//
// Flags:
//
//	comment:	-c --comment	(default: "")	Set comment to text
//	file:		-f --file		(default: "")	Set comment from file (use - for stdin)
//	archive:	@1				Archive file
func Comment(comment string, file string, archive string) {
	a, err := txtar.ParseFile(archive)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing archive: %v\n", err)
		os.Exit(1)
	}

	if comment == "" && file == "" {
		fmt.Print(string(a.Comment))
		return
	}

	if comment != "" && file != "" {
		fmt.Fprintf(os.Stderr, "Error: cannot specify both --comment and --file\n")
		os.Exit(1)
	}

	var text string
	if comment != "" {
		text = comment
	} else if file == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
			os.Exit(1)
		}
		text = string(data)
	} else {
		data, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading file %s: %v\n", file, err)
			os.Exit(1)
		}
		text = string(data)
	}

	a.SetComment(text)
	if err := os.WriteFile(archive, txtar.Format(a), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing archive: %v\n", err)
		os.Exit(1)
	}
}

// Extract is a subcommand `txtar extract` -- Extract files from an archive
//
// Flags:
//
//	verbose:	-v --verbose	(default: false)	Verbose output
//	dir:		-d --dir		(default: ".")	Output directory
//	archive:	@1				Archive file
//	files:		...				Files to extract (names or glob patterns)
func Extract(verbose bool, dir string, archive string, files ...string) {
	extractWithFS(clifs.DefaultFS{}, verbose, dir, archive, files...)
}

func extractWithFS(fsys clifs.FS, verbose bool, dir string, archive string, files ...string) {
	a, err := txtar.ParseFile(archive)
	if err != nil {
		_, _ = fmt.Fprintf(fsys.Stderr(), "Error parsing archive: %v\n", err)
		os.Exit(1)
	}

	if dir != "." && dir != "" {
		if err := fsys.MkdirAll(dir, 0755); err != nil {
			if !os.IsExist(err) {
				_, _ = fmt.Fprintf(fsys.Stderr(), "Error creating output directory: %v\n", err)
				os.Exit(1)
			}
		}
	}

	for _, f := range a.Files {
		// Security: prevent path traversal
		if strings.HasPrefix(f.Name, "/") || strings.HasPrefix(f.Name, "../") || strings.Contains(f.Name, "/../") {
			_, _ = fmt.Fprintf(fsys.Stderr(), "Warning: skipping file with unsafe path: %s\n", f.Name)
			continue
		}

		// Check if we should extract this file
		extract := len(files) == 0
		if !extract {
			for _, pattern := range files {
				matched, _ := filepath.Match(pattern, f.Name)
				if matched {
					extract = true
					break
				}
			}
		}

		if extract {
			outPath := filepath.Join(dir, f.Name)
			outDir := filepath.Dir(outPath)

			if err := fsys.MkdirAll(outDir, 0755); err != nil {
				_, _ = fmt.Fprintf(fsys.Stderr(), "Error creating directory for %s: %v\n", f.Name, err)
				os.Exit(1)
			}

			if verbose {
				_, _ = fmt.Fprintf(fsys.Stdout(), "Extracting %s\n", f.Name)
			}
			if err := fsys.WriteFile(outPath, f.Data, 0644); err != nil {
				_, _ = fmt.Fprintf(fsys.Stderr(), "Error writing file %s: %v\n", f.Name, err)
				os.Exit(1)
			}
		}
	}
}

// Description is a subcommand `txtar description` -- Show or edit archive description
//
// Flags:
//
//	replace:	-r --replace	(default: false)	Replace description
//	appendDesc:	-a --append		(default: false)	Append to description
//	edit:		-e --edit		(default: "")		Edit specific lines (format: <start>-<end>)
//	archive:	@1									Archive file
//	text:		...									Text to use
func Description(replace bool, appendDesc bool, edit string, archive string, text ...string) {
	descriptionWithFS(clifs.DefaultFS{}, replace, appendDesc, edit, archive, text...)
}

func descriptionWithFS(fsys clifs.FS, replace bool, appendDesc bool, edit string, archive string, text ...string) {
	a, err := txtar.ParseFile(archive)
	if err != nil {
		_, _ = fmt.Fprintf(fsys.Stderr(), "Error parsing archive: %v\n", err)
		os.Exit(1)
	}

	inputText := strings.Join(text, " ")

	if !replace && !appendDesc && edit == "" {
		_, _ = fmt.Fprint(fsys.Stdout(), string(a.Comment))
		return
	}

	lines := strings.Split(string(a.Comment), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	if replace {
		a.SetComment(inputText + "\n")
	} else if appendDesc {
		newComment := string(a.Comment)
		if len(newComment) > 0 && !strings.HasSuffix(newComment, "\n") {
			newComment += "\n"
		}
		newComment += inputText + "\n"
		a.SetComment(newComment)
	} else if edit != "" {
		parts := strings.Split(edit, "-")
		if len(parts) != 2 {
			_, _ = fmt.Fprintf(fsys.Stderr(), "Invalid edit format, expected <start>-<end>\n")
			os.Exit(1)
		}

		var start, end int
		if _, err := fmt.Sscanf(parts[0], "%d", &start); err != nil {
			_, _ = fmt.Fprintf(fsys.Stderr(), "Invalid start line number\n")
			os.Exit(1)
		}
		if _, err := fmt.Sscanf(parts[1], "%d", &end); err != nil {
			_, _ = fmt.Fprintf(fsys.Stderr(), "Invalid end line number\n")
			os.Exit(1)
		}

		if start < 1 || end < start {
			_, _ = fmt.Fprintf(fsys.Stderr(), "Invalid line numbers\n")
			os.Exit(1)
		}

		if start > len(lines) {
			start = len(lines) + 1
		}
		if end > len(lines) {
			end = len(lines)
		}

		newLines := make([]string, 0)
		newLines = append(newLines, lines[:start-1]...)
		newLines = append(newLines, inputText)
		if end < len(lines) {
			newLines = append(newLines, lines[end:]...)
		}

		newComment := strings.Join(newLines, "\n")
		if len(newLines) > 0 {
			newComment += "\n"
		}
		a.SetComment(newComment)
	}

	if err := fsys.WriteFile(archive, txtar.Format(a), 0644); err != nil {
		_, _ = fmt.Fprintf(fsys.Stderr(), "Error writing archive: %v\n", err)
		os.Exit(1)
	}
}
