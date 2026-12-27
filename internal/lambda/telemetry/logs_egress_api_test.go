// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoOpLogsEgressAPI_NormalizesCarriageReturns(t *testing.T) {
	tests := []struct {
		name     string
		writes   []string
		expected string
	}{
		{
			name:     "issue_15_bare_cr_console_log",
			writes:   []string{"line one\rline two\rline three\nline four\nline five"},
			expected: "line one\nline two\nline three\nline four\nline five",
		},
		{
			name: "issue_15_pretty_printed_json_text_format",
			writes: []string{"2023-12-15T14:12:51.527Z\treq-1\tINFO\t{\r" +
				"  \"one\": \"line one\",\r" +
				"  \"two\": \"line two\",\r" +
				"  \"three\": \"line three\",\r" +
				"  \"four\": \"line four\"\r" +
				"}\n"},
			expected: "2023-12-15T14:12:51.527Z\treq-1\tINFO\t{\n" +
				"  \"one\": \"line one\",\n" +
				"  \"two\": \"line two\",\n" +
				"  \"three\": \"line three\",\n" +
				"  \"four\": \"line four\"\n" +
				"}\n",
		},
		{
			name:     "json_log_format_unchanged",
			writes:   []string{"{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n"},
			expected: "{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n",
		},
		{
			name:     "crlf_and_normal_newlines_regression",
			writes:   []string{"line one\r\nline two\r\n", "line three\nline four\n"},
			expected: "line one\nline two\nline three\nline four\n",
		},
		{
			name:     "crlf_split_across_writes",
			writes:   []string{"line one\r", "\nline two"},
			expected: "line one\nline two",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			api := &NoOpLogsEgressAPI{w: &out}

			for _, socketType := range []string{"runtime", "extension"} {
				var stdout, stderr io.Writer
				var err error
				if socketType == "runtime" {
					stdout, stderr, err = api.GetRuntimeSockets()
				} else {
					stdout, stderr, err = api.GetExtensionSockets()
				}
				require.NoError(t, err)
				require.NotNil(t, stdout)
				require.NotNil(t, stderr)

				for _, chunk := range tt.writes {
					n, err := stdout.Write([]byte(chunk))
					require.NoError(t, err)
					assert.Equal(t, len(chunk), n)
				}
				assert.Equal(t, tt.expected, out.String())
				assert.NotContains(t, out.String(), "\r")
				out.Reset()
			}
		})
	}
}
