package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	before := filepath.Join("..", "..", "internal", "openapi", "testdata", "before.yaml")
	after := filepath.Join("..", "..", "internal", "openapi", "testdata", "after.json")
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"help", []string{"--help"}, 0, usage, ""},
		{"compatible", []string{"diff", before, before}, 0, "No breaking changes detected by supported checks.", ""},
		{"breaking", []string{"diff", before, after}, 1, "GET /legacy [operation-removed]", ""},
		{"response status", []string{"diff", before, after}, 1, "GET /orders (HTTP 206) [response-status-removed]", ""},
		{"wrong arguments", []string{"diff", before}, 2, "", usage},
		{"missing file", []string{"diff", "missing.yaml", after}, 2, "", "old contract"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(context.Background(), tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
			for _, stream := range []struct{ name, got, want string }{
				{"stdout", stdout.String(), tc.wantStdout},
				{"stderr", stderr.String(), tc.wantStderr},
			} {
				if stream.want == "" && stream.got != "" || !strings.Contains(stream.got, stream.want) {
					t.Errorf("%s = %q, want %q", stream.name, stream.got, stream.want)
				}
			}
		})
	}
}
