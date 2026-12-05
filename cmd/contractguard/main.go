package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/mindcapp/contractguard/internal/openapi"
)

const usage = "Usage: contractguard diff <old-openapi> <new-openapi>"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if len(args) != 3 || args[0] != "diff" {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	findings, err := openapi.CompareFiles(ctx, args[1], args[2])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if len(findings) == 0 {
		fmt.Fprintln(stdout, "No breaking changes detected by supported checks.")
		return 0
	}
	for _, finding := range findings {
		fmt.Fprintf(stdout, "%s %s", finding.Method, finding.Path)
		if finding.StatusCode != "" {
			fmt.Fprintf(stdout, " (HTTP %s)", finding.StatusCode)
		}
		fmt.Fprintf(stdout, " [%s]", finding.Code)
		if finding.Subject != "" {
			fmt.Fprintf(stdout, " %s", finding.Subject)
		}
		fmt.Fprintln(stdout)
	}
	return 1
}
