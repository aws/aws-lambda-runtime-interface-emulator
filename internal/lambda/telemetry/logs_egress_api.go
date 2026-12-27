// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"io"
	"os"

	"github.com/aws/aws-lambda-runtime-interface-emulator/internal/loglines"
)

// StdLogsEgressAPI is the interface that wraps the basic methods required to setup
// logs channels for Runtime's stdout/stderr and Extension's stdout/stderr.
//
// Implementation should return a Writer implementor for stdout and another for
// stderr on success and an error on failure.
type StdLogsEgressAPI interface {
	GetExtensionSockets() (io.Writer, io.Writer, error)
	GetRuntimeSockets() (io.Writer, io.Writer, error)
}

// NoOpLogsEgressAPI forwards runtime and extension stdout/stderr to os.Stdout,
// normalizing bare '\r' separators emitted by runtimes such as Node.js so that
// multi-line console output becomes distinct lines instead of control characters
// that overwrite previous terminal output.
type NoOpLogsEgressAPI struct {
	// w overrides os.Stdout when set (used in tests).
	w io.Writer
}

func (s *NoOpLogsEgressAPI) output() io.Writer {
	if s.w != nil {
		return s.w
	}
	return os.Stdout
}

func (s *NoOpLogsEgressAPI) GetExtensionSockets() (io.Writer, io.Writer, error) {
	// os.Stderr can not be used for the stderrWriter because stderr is for internal logging (not customer visible).
	return loglines.NewNormalizingWriter(s.output()), loglines.NewNormalizingWriter(s.output()), nil
}

func (s *NoOpLogsEgressAPI) GetRuntimeSockets() (io.Writer, io.Writer, error) {
	// os.Stderr can not be used for the stderrWriter because stderr is for internal logging (not customer visible).
	return loglines.NewNormalizingWriter(s.output()), loglines.NewNormalizingWriter(s.output()), nil
}

var _ StdLogsEgressAPI = (*NoOpLogsEgressAPI)(nil)
