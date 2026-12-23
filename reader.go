package txtar

import (
	"bufio"
	"fmt"
	"io"
	"iter"
)

// Reader provides sequential access to the contents of a txtar archive.
// Reader.Read reads from the current file in the archive.
// Reader.Next advances to the next file.
// Streaming content consists of original bytes, without adding a final newline.
// Parse and ParseFile normalize missing final newlines in materialized archives.
type Reader struct {
	r                *bufio.Reader
	atStartOfLine    bool
	nextFile         File
	nextFileValid    bool
	filesStarted     bool
	pending          []byte
	commentRead      bool
	offset           int64
	nextMarkerOffset int64
	markerOffset     int64
}

// NewReader creates a new Reader reading from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{
		r:             bufio.NewReader(r),
		atStartOfLine: true,
	}
}

// Next advances to the next entry in the archive.
// It returns the File header for the next file.
// The Data field of the returned File is always nil.
//
// If there are no more files, Next returns io.EOF.
func (r *Reader) Next() (File, error) {
	r.filesStarted = true
	// If we have a pending next file (found during Read), return it.
	if r.nextFileValid {
		f := r.nextFile
		r.nextFileValid = false
		r.nextFile = File{}
		r.markerOffset = r.nextMarkerOffset
		return f, nil
	}

	// Consume remaining data of current file
	_, err := io.Copy(io.Discard, r)
	if err != nil {
		return File{}, err
	}

	// After consuming, check if we found the next file
	if r.nextFileValid {
		f := r.nextFile
		r.nextFileValid = false
		r.nextFile = File{}
		r.markerOffset = r.nextMarkerOffset
		return f, nil
	}

	return File{}, io.EOF
}

// MarkerOffset returns the physical byte offset of the marker for the most
// recent successful Next call (zero before the first Next).
func (r *Reader) MarkerOffset() int64 { return r.markerOffset }

// ReadComment reads the archive comment from the stream.
// It can only be called at the beginning of the stream, before the first call to Next.
// If the comment has already been skipped or read, it returns an error.
func (r *Reader) ReadComment() ([]byte, error) {
	if r.filesStarted || r.commentRead || r.nextFileValid {
		return nil, fmt.Errorf("comment already skipped")
	}
	r.commentRead = true
	return io.ReadAll(r)
}

// Read reads from the current file in the archive.
// It returns 0, io.EOF when the end of the file is reached.
func (r *Reader) Read(p []byte) (n int, err error) {
	if len(p) == 0 {
		return 0, nil
	}
	r.commentRead = true
	defer func() { r.offset += int64(n) }()

	if r.nextFileValid {
		return 0, io.EOF
	}

	if len(r.pending) > 0 {
		n = copy(p, r.pending)
		r.pending = r.pending[n:]
		return n, nil
	}

	if r.atStartOfLine {
		// Check for marker
		peek, _ := r.r.Peek(3)
		if string(peek) == "-- " {
			// Potential marker.
			// We need to read the whole line to verify.
			line, err := r.r.ReadSlice('\n')

			// Check if it's a marker.
			// err == nil or EOF or ErrBufferFull
			// if ErrBufferFull, it's a partial line. We assume not a marker if too long?
			// But isMarker works on partial data if it doesn't have suffix.
			// isMarker needs suffix " --".
			// If buffer is full and we don't have \n, we might not have the suffix yet.
			// If we assume standard buffer size (4096), lines longer than that starting with "-- " are not markers.

			if err == nil || err == io.EOF {
				name, _ := isMarker(line)
				if name != "" {
					r.nextMarkerOffset = r.offset
					r.offset += int64(len(line))
					r.nextFile = File{Name: name}
					r.nextFileValid = true
					r.atStartOfLine = true
					return 0, io.EOF
				}
			}

			// Not a marker.
			// Copy to pending.
			r.pending = append([]byte(nil), line...)

			switch err {
			case nil:
				r.atStartOfLine = true
			case bufio.ErrBufferFull, io.EOF:
				r.atStartOfLine = false
			}

			// If error was not EOF/BufferFull, return it?
			if err != nil && err != io.EOF && err != bufio.ErrBufferFull {
				return 0, err
			}

			n = copy(p, r.pending)
			r.pending = r.pending[n:]
			return n, nil
		}
	}

	// Normal read until newline
	line, err := r.r.ReadSlice('\n')
	if len(line) > 0 {
		n = copy(p, line)
		if n < len(line) {
			r.pending = append([]byte(nil), line[n:]...)
		}

		switch err {
		case nil:
			r.atStartOfLine = true
		case bufio.ErrBufferFull:
			r.atStartOfLine = false
			err = nil // Hide BufferFull
		case io.EOF:
			r.atStartOfLine = false
			if len(r.pending) > 0 {
				err = nil
			}
		}
	}
	return n, err
}

// All returns an iterator over the files in the archive.
// The yielded File's Data field is nil.
// The caller must read the file content from r (the Reader itself) before the next iteration.
func (r *Reader) All() iter.Seq2[File, error] {
	return func(yield func(File, error) bool) {
		for {
			f, err := r.Next()
			if err == io.EOF {
				return
			}
			if err != nil {
				yield(File{}, err)
				return
			}
			if !yield(f, nil) {
				return
			}
		}
	}
}

// AllWithData returns an iterator over the files in the archive.
// The yielded File has its Data field populated with the original file bytes.
func (r *Reader) AllWithData() iter.Seq2[File, error] {
	return func(yield func(File, error) bool) {
		for {
			f, err := r.Next()
			if err == io.EOF {
				return
			}
			if err != nil {
				yield(File{}, err)
				return
			}
			data, err := io.ReadAll(r)
			if err != nil {
				yield(File{}, err)
				return
			}
			f.Data = data
			if !yield(f, nil) {
				return
			}
		}
	}
}
