package cli

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"txtar"
)

type preambleMode int

const (
	preambleView preambleMode = iota
	preambleReplace
	preambleAppend
	preambleRange
)

type preambleEdit struct {
	mode      preambleMode
	text      string
	lineRange string
}

func changePreamble(readFile func(string) ([]byte, error), writeFile func(string, []byte) error, out io.Writer, archive string, request preambleEdit) error {
	raw, err := readFile(archive)
	if err != nil {
		return fmt.Errorf("reading archive: %w", err)
	}
	comment, err := txtar.NewReader(bytes.NewReader(raw)).ReadComment()
	if err != nil {
		return err
	}
	if request.mode == preambleView {
		return writeOutput(out, txtar.FixNL(comment))
	}

	var replacement []byte
	switch request.mode {
	case preambleReplace:
		replacement = txtar.FixNL([]byte(request.text))
	case preambleAppend:
		if request.text == "" {
			return nil
		}
		replacement = append(bytes.Clone(txtar.FixNL(comment)), txtar.FixNL([]byte(request.text))...)
	case preambleRange:
		lines := strings.Split(strings.TrimSuffix(string(comment), "\n"), "\n")
		if len(comment) == 0 {
			lines = nil
		}
		startStr, endStr, ok := strings.Cut(request.lineRange, "-")
		start, startErr := strconv.Atoi(startStr)
		end, endErr := strconv.Atoi(endStr)
		if !ok || strings.Trim(startStr, "0123456789") != "" || strings.Trim(endStr, "0123456789") != "" || startErr != nil || endErr != nil || start < 1 || end < start || end > len(lines) {
			return fmt.Errorf("edit range must be inclusive line numbers within the existing description")
		}
		newLines := append([]string(nil), lines[:start-1]...)
		if request.text != "" {
			newLines = append(newLines, request.text)
		}
		newLines = append(newLines, lines[end:]...)
		if len(newLines) > 0 {
			replacement = []byte(strings.Join(newLines, "\n") + "\n")
		}
	default:
		return fmt.Errorf("unknown preamble operation")
	}

	// An edit changes only the preamble, not any bytes belonging to members.
	parsed, err := txtar.NewReader(bytes.NewReader(replacement)).ReadComment()
	if err != nil {
		return err
	}
	if !bytes.Equal(parsed, replacement) {
		return fmt.Errorf("description must contain only preamble text")
	}
	if bytes.Equal(comment, replacement) {
		return nil
	}
	return writeFile(archive, append(bytes.Clone(replacement), raw[len(comment):]...))
}
