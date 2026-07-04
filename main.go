package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

const defaultPages = 200

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "vac: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("vac", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pages := fs.Int("pages", defaultPages, "maximum pages to remove from the freelist")
	sqlite3 := fs.String("sqlite3", "sqlite3", "path to the sqlite3 shell")
	jsonOut := fs.Bool("json", false, "print a JSON report")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "usage: vac [flags] app.db\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("expected exactly one database path")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	result, err := RunVacuum(ctx, execRunner, VacuumOptions{
		DBPath:  fs.Arg(0),
		Pages:   *pages,
		SQLite3: *sqlite3,
	})
	if err != nil {
		return err
	}

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	fmt.Fprintf(stdout, "database: %s\n", fs.Arg(0))
	fmt.Fprintf(stdout, "page_count: %d -> %d\n", result.Before.PageCount, result.After.PageCount)
	fmt.Fprintf(stdout, "freelist_count: %d -> %d\n", result.Before.FreeList, result.After.FreeList)
	fmt.Fprintf(stdout, "reclaimed_pages: %d\n", result.ReclaimedPages)
	return nil
}
