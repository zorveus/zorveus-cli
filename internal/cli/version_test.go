package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestVersionFlagWorksWithoutLoginOrProjectConfiguration(t *testing.T) {
	for _, arguments := range [][]string{
		{"--version"},
		{"--version", "--non-interactive", "--state-config", "missing.json"},
	} {
		dependencies := testDependencies(&testStore{err: errors.New("credentials must not be read")})
		var stdout, stderr bytes.Buffer
		code := Execute(context.Background(), arguments, &stdout, &stderr, dependencies)
		if code != 0 || stdout.String() != "zorveus "+buildVersion+"\n" || stderr.Len() != 0 {
			t.Fatalf("version failed: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
		}
	}
}
