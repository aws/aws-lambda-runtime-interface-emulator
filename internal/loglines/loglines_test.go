// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package loglines

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// chunkedReader returns at most max bytes per Read so that scanner split
// functions are exercised on arbitrary buffer boundaries.
type chunkedReader struct {
	data []byte
	max  int
}

func (r *chunkedReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.max
	if n > len(p) {
		n = len(p)
	}
	if n > len(r.data) {
		n = len(r.data)
	}
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

func scanLines(t *testing.T, data string, chunkSize int) []string {
	t.Helper()
	scanner := bufio.NewScanner(&chunkedReader{data: []byte(data), max: chunkSize})
	scanner.Split(Split)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	require.NoError(t, scanner.Err())
	return lines
}

func TestSplit(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "normal_newline_logs",
			input:    "line one\nline two\nline three\n",
			expected: []string{"line one", "line two", "line three"},
		},
		{
			name:     "crlf_line_endings",
			input:    "line one\r\nline two\r\n",
			expected: []string{"line one", "line two"},
		},
		{
			name:     "issue_15_bare_cr_console_log",
			input:    "line one\rline two\rline three\nline four\nline five",
			expected: []string{"line one", "line two", "line three", "line four", "line five"},
		},
		{
			name:     "issue_15_logpatch_text_prefix",
			input:    "2023-12-15T14:12:51.527Z\treq-1\tINFO\tline one\rline two\rline three\n",
			expected: []string{"2023-12-15T14:12:51.527Z\treq-1\tINFO\tline one", "line two", "line three"},
		},
		{
			name: "issue_15_pretty_printed_json_text_format",
			input: "2023-12-15T14:12:51.527Z\treq-1\tINFO\t{\r" +
				"  \"one\": \"line one\",\r" +
				"  \"two\": \"line two\",\r" +
				"  \"three\": \"line three\",\r" +
				"  \"four\": \"line four\"\r" +
				"}\n",
			expected: []string{
				"2023-12-15T14:12:51.527Z\treq-1\tINFO\t{",
				"  \"one\": \"line one\",",
				"  \"two\": \"line two\",",
				"  \"three\": \"line three\",",
				"  \"four\": \"line four\"",
				"}",
			},
		},
		{
			name:     "json_log_format_escaped_newlines_preserved",
			input:    "{\"timestamp\":\"2023-12-15T14:12:51.527Z\",\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n",
			expected: []string{"{\"timestamp\":\"2023-12-15T14:12:51.527Z\",\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}"},
		},
		{
			name:     "no_trailing_separator",
			input:    "partial line",
			expected: []string{"partial line"},
		},
		{
			name:     "empty_input",
			input:    "",
			expected: nil,
		},
		{
			name:     "leading_and_trailing_separators",
			input:    "\rline one\r\r",
			expected: []string{"", "line one", ""},
		},
	}

	for _, tt := range tests {
		for _, chunkSize := range []int{1, 2, 7, 1024} {
			t.Run(fmt.Sprintf("%s/chunk_%d", tt.name, chunkSize), func(t *testing.T) {
				assert.Equal(t, tt.expected, scanLines(t, tt.input, chunkSize))
			})
		}
	}
}

func TestNewNormalizingWriter(t *testing.T) {
	tests := []struct {
		name     string
		writes   []string
		expected string
	}{
		{
			name:     "bare_cr_console_log",
			writes:   []string{"line one\rline two\rline three\nline four\nline five"},
			expected: "line one\nline two\nline three\nline four\nline five",
		},
		{
			name:     "crlf_normalized_to_single_newline",
			writes:   []string{"line one\r\nline two\r\n"},
			expected: "line one\nline two\n",
		},
		{
			name:     "normal_newline_logs_unchanged",
			writes:   []string{"line one\nline two\n"},
			expected: "line one\nline two\n",
		},
		{
			name:     "json_log_format_unchanged",
			writes:   []string{"{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n"},
			expected: "{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n",
		},
		{
			name:     "crlf_split_across_writes",
			writes:   []string{"line one\r", "\nline two\r", "\nline three"},
			expected: "line one\nline two\nline three",
		},
		{
			name:     "consecutive_cr_across_writes",
			writes:   []string{"a\r", "\r", "b"},
			expected: "a\n\nb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			w := NewNormalizingWriter(&out)
			for _, chunk := range tt.writes {
				n, err := w.Write([]byte(chunk))
				require.NoError(t, err)
				assert.Equal(t, len(chunk), n)
			}
			assert.Equal(t, tt.expected, out.String())
			assert.NotContains(t, out.String(), "\r")
		})
	}
}

func TestNewNormalizingWriter_UnderlyingError(t *testing.T) {
	w := NewNormalizingWriter(errWriter{})
	n, err := w.Write([]byte("hello\r"))
	assert.Error(t, err)
	assert.Zero(t, n)
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}
