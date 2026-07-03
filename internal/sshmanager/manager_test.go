package sshmanager

import (
	"bytes"
	"io"
	"testing"
)

func TestProgressReaderReportsCumulativeBytes(t *testing.T) {
	source := bytes.NewBufferString("remote-transfer")
	var updates []int64
	reader := &progressReader{source: source, progress: func(loaded int64) {
		updates = append(updates, loaded)
	}}
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "remote-transfer" {
		t.Fatalf("unexpected read: %q, %v", data, err)
	}
	if len(updates) == 0 || updates[len(updates)-1] != int64(len(data)) {
		t.Fatalf("progress did not reach total bytes: %#v", updates)
	}
}
