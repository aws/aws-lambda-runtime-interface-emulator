// Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package telemetry

import (
	"io"
	"os"

	"github.com/aws/aws-lambda-runtime-interface-emulator/internal/loglines"
)

type StdLogsEgressAPI interface {
	GetExtensionSockets() (io.Writer, io.Writer, error)
	GetRuntimeSockets() (io.Writer, io.Writer, error)
}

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
	return loglines.NewNormalizingWriter(s.output()), loglines.NewNormalizingWriter(s.output()), nil
}

func (s *NoOpLogsEgressAPI) GetRuntimeSockets() (io.Writer, io.Writer, error) {
	return loglines.NewNormalizingWriter(s.output()), loglines.NewNormalizingWriter(s.output()), nil
}

var _ StdLogsEgressAPI = (*NoOpLogsEgressAPI)(nil)
