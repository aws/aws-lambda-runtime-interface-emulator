// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

// Package loglines normalizes log line separators written by Lambda runtimes.
//
// Some runtimes (for example the Node.js runtime's LogPatch) replace embedded
// newlines in a console.log message with bare carriage returns ('\r') while
// terminating the whole message with a single '\n'. Forwarding that line
// verbatim to a terminal or a log collector leaves bare '\r' characters that
// move the cursor back to column zero and overwrite earlier output, turning
// multi-line messages into a single garbled line.
//
// Treating '\r', '\n', and '\r\n' as line separators restores the original
// multi-line message. Structured JSON logs are unaffected because valid JSON
// escapes control characters as "\\r" / "\\n" rather than embedding raw bytes.
package loglines

import (
	"io"
	"sync"
)

// Split is a bufio.SplitFunc that splits on '\n', '\r', and '\r\n', treating
// '\r\n' as a single separator. For '\n'-terminated input without bare '\r'
// it behaves identically to bufio.ScanLines.
func Split(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		switch b {
		case '\n':
			return i + 1, data[:i], nil
		case '\r':
			if i+1 < len(data) {
				if data[i+1] == '\n' {
					return i + 2, data[:i], nil
				}
				return i + 1, data[:i], nil
			}
			// A trailing '\r' may be the first byte of a '\r\n' split across
			// reads, so wait for more data unless the stream has ended.
			if atEOF {
				return i + 1, data[:i], nil
			}
			return 0, nil, nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// normalizingWriter converts bare '\r' into '\n' and collapses '\r\n' into a
// single '\n', leaving plain '\n' unchanged.
type normalizingWriter struct {
	w         io.Writer
	mu        sync.Mutex
	pendingCR bool
}

// NewNormalizingWriter returns an io.Writer that normalizes line separators in
// the bytes written to w. It is safe for concurrent writes and handles
// separators split across consecutive Write calls.
func NewNormalizingWriter(w io.Writer) io.Writer {
	return &normalizingWriter{w: w}
}

func (n *normalizingWriter) Write(p []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	if len(p) == 0 {
		return 0, nil
	}

	buf := make([]byte, 0, len(p))
	for _, b := range p {
		if n.pendingCR {
			n.pendingCR = false
			if b == '\n' {
				// The '\r' already produced a '\n'; skip the '\n' of '\r\n'.
				continue
			}
		}
		if b == '\r' {
			buf = append(buf, '\n')
			n.pendingCR = true
			continue
		}
		buf = append(buf, b)
	}

	if len(buf) == 0 {
		return len(p), nil
	}
	if _, err := n.w.Write(buf); err != nil {
		return 0, err
	}
	return len(p), nil
}
