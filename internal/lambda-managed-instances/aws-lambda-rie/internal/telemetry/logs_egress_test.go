// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aws/aws-lambda-runtime-interface-emulator/internal/lambda-managed-instances/aws-lambda-rie/internal/telemetry/internal"
)

func TestLogsEgress(t *testing.T) {
	tests := []struct {
		name             string
		socketType       string
		expectedCategory internal.EventCategory
	}{
		{
			name:             "extension_sockets_use_extension_category",
			socketType:       "extension",
			expectedCategory: internal.CategoryExtension,
		},
		{
			name:             "runtime_sockets_use_function_category",
			socketType:       "runtime",
			expectedCategory: internal.CategoryFunction,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			relay := newMockRelay(t)
			defer relay.AssertExpectations(t)

			egress := NewLogsEgress(relay, io.Discard)

			var stdout, stderr io.Writer
			var err error

			switch tt.socketType {
			case "extension":
				stdout, stderr, err = egress.GetExtensionSockets()
			case "runtime":
				stdout, stderr, err = egress.GetRuntimeSockets()
			}
			assert.NoError(t, err)
			require.NotNil(t, stdout)
			require.NotNil(t, stderr)

			line := []byte("test\n")

			done := make(chan struct{}, 2)

			relay.
				On("broadcast", "test", tt.expectedCategory, tt.expectedCategory).
				Twice().
				Run(func(args mock.Arguments) {
					done <- struct{}{}
				})

			n, err := stdout.Write(line)
			assert.NoError(t, err)
			assert.Len(t, line, n)
			n, err = stderr.Write(line)
			assert.NoError(t, err)
			assert.Len(t, line, n)

			for i := 0; i < 2; i++ {
				select {
				case <-done:

				case <-time.After(2 * time.Second):
					t.Fatal("timeout waiting for broadcast calls")
				}
			}
		})
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type recordingRelay struct {
	ch chan string
}

func (r *recordingRelay) broadcast(record any, _ internal.EventCategory, _ internal.EventType) {
	r.ch <- record.(string)
}

func (*recordingRelay) flush(context.Context) {}

func TestLogsEgress_NormalizesCarriageReturns(t *testing.T) {
	tests := []struct {
		name          string
		writes        []string
		expectedLines []string
	}{
		{
			name:   "issue_15_bare_cr_console_log",
			// LogPatch terminates the whole console.log message with '\n'.
			writes: []string{"line one\rline two\rline three\nline four\nline five\n"},
			expectedLines: []string{
				"line one", "line two", "line three", "line four", "line five",
			},
		},
		{
			name:   "issue_15_logpatch_text_prefix",
			writes: []string{"2023-12-15T14:12:51.527Z\treq-1\tINFO\tline one\rline two\rline three\n"},
			expectedLines: []string{
				"2023-12-15T14:12:51.527Z\treq-1\tINFO\tline one", "line two", "line three",
			},
		},
		{
			name: "issue_15_pretty_printed_json_text_format",
			writes: []string{"2023-12-15T14:12:51.527Z\treq-1\tINFO\t{\r" +
				"  \"one\": \"line one\",\r" +
				"  \"two\": \"line two\",\r" +
				"  \"three\": \"line three\",\r" +
				"  \"four\": \"line four\"\r" +
				"}\n"},
			expectedLines: []string{
				"2023-12-15T14:12:51.527Z\treq-1\tINFO\t{",
				"  \"one\": \"line one\",",
				"  \"two\": \"line two\",",
				"  \"three\": \"line three\",",
				"  \"four\": \"line four\"",
				"}",
			},
		},
		{
			name:   "json_log_format_escaped_newlines_preserved",
			writes: []string{"{\"timestamp\":\"2023-12-15T14:12:51.527Z\",\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}\n"},
			expectedLines: []string{
				"{\"timestamp\":\"2023-12-15T14:12:51.527Z\",\"level\":\"INFO\",\"message\":\"line one\\nline two\\rline three\"}",
			},
		},
		{
			name:          "crlf_and_normal_newlines_regression",
			writes:        []string{"line one\r\nline two\r\n", "line three\nline four\n"},
			expectedLines: []string{"line one", "line two", "line three", "line four"},
		},
		{
			name:          "crlf_split_across_writes",
			writes:        []string{"line one\r", "\nline two\rline three\n"},
			expectedLines: []string{"line one", "line two", "line three"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			relay := &recordingRelay{ch: make(chan string, len(tt.expectedLines)+2)}
			out := &syncBuffer{}
			egress := NewLogsEgress(relay, out)

			stdout, _, err := egress.GetRuntimeSockets()
			require.NoError(t, err)
			require.NotNil(t, stdout)

			for _, chunk := range tt.writes {
				n, err := stdout.Write([]byte(chunk))
				require.NoError(t, err)
				assert.Len(t, chunk, n)
			}

			for _, expected := range tt.expectedLines {
				select {
				case got := <-relay.ch:
					assert.Equal(t, expected, got)
				case <-time.After(2 * time.Second):
					t.Fatalf("timeout waiting for broadcast of %q", expected)
				}
			}
			select {
			case extra := <-relay.ch:
				t.Fatalf("unexpected extra broadcast: %q", extra)
			default:
			}

			assert.Equal(t, strings.Join(tt.expectedLines, "\n")+"\n", out.String())
			assert.NotContains(t, out.String(), "\r")
		})
	}
}
