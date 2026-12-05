package openapi

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompareFiles(t *testing.T) {
	before := filepath.Join("testdata", "before.yaml")
	after := filepath.Join("testdata", "after.json")
	got, err := CompareFiles(context.Background(), before, after)
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{
		{Code: "operation-removed", Method: "GET", Path: "/legacy"},
		{Code: "required-parameter", Method: "GET", Path: "/orders", Subject: "query limit"},
		{Code: "required-parameter", Method: "GET", Path: "/orders", Subject: "query region"},
		{Code: "response-status-removed", StatusCode: "206", Method: "GET", Path: "/orders"},
		{Code: "required-request-body", Method: "POST", Path: "/orders"},
		{Code: "required-request-field", Method: "POST", Path: "/orders", Subject: "quantity"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %+v, want %+v", got, want)
	}
}

func TestCompareFilesIdentical(t *testing.T) {
	for _, filename := range []string{"before.yaml", "after.json"} {
		t.Run(filename, func(t *testing.T) {
			path := filepath.Join("testdata", filename)
			got, err := CompareFiles(context.Background(), path, path)
			if err != nil || len(got) != 0 {
				t.Errorf("got findings %+v and error %v, want neither", got, err)
			}
		})
	}
}

func TestCompareFilesRejectsInvalidContract(t *testing.T) {
	invalid := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(invalid, []byte("openapi: 3.0.3\npaths: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join("testdata", "before.yaml")
	_, err := CompareFiles(context.Background(), valid, invalid)
	if err == nil || !strings.Contains(err.Error(), "new contract") {
		t.Errorf("error = %v, want an error identifying the new contract", err)
	}
}
