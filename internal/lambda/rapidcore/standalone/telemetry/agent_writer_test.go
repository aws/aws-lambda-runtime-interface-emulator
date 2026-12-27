// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxAgentWriter_NormalizesCarriageReturns(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "issue_15_bare_cr_console_log",
			input:    "line one\rline two\rline three\nline four\nline five",
			expected: []string{"line one", "line two", "line three", "line four", "line five"},
		},
		{
			name: "issue_15_pretty_printed_json_text_format",
			input: "{\r" +
				"  \"one\": \"line one\",\r" +
				"  \"two\": \"line two\",\r" +
				"}\n",
			expected: []string{"{", "  \"one\": \"line one\",", "  \"two\": \"line two\",", "}"},
		},
		{
			name:     "json_log_format_escaped_newlines_preserved",
			input:    "{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n",
			expected: []string{"{\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}"},
		},
		{
			name:     "crlf_and_normal_newlines_regression",
			input:    "line one\r\nline two\nline three\n",
			expected: []string{"line one", "line two", "line three"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &StandaloneEventsAPI{}
			w := NewSandboxAgentWriter(api, "function")

			n, err := w.Write([]byte(tt.input))
			require.NoError(t, err)
			assert.Equal(t, len(tt.input), n)

			var got []string
			for _, e := range api.EventLog().Events {
				got = append(got, e.LogMessage)
			}
			assert.Equal(t, tt.expected, got)
		})
	}
}
