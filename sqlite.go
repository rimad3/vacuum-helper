package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type Runner func(context.Context, string, ...string) ([]byte, error)

type VacuumOptions struct {
	DBPath  string
	Pages   int
	SQLite3 string
}

type PageStats struct {
	PageCount  int64 `json:"page_count"`
	FreeList   int64 `json:"freelist_count"`
	AutoVacuum int   `json:"auto_vacuum"`
}

type VacuumResult struct {
	Before         PageStats `json:"before"`
	After          PageStats `json:"after"`
	RequestedPages int       `json:"requested_pages"`
	ReclaimedPages int64     `json:"reclaimed_pages"`
}

const statsSQL = "PRAGMA page_count; PRAGMA freelist_count; PRAGMA auto_vacuum;"

func RunVacuum(ctx context.Context, run Runner, opts VacuumOptions) (VacuumResult, error) {
	if strings.TrimSpace(opts.DBPath) == "" {
		return VacuumResult{}, errors.New("database path is required")
	}
	if opts.Pages <= 0 {
		return VacuumResult{}, errors.New("pages must be greater than zero")
	}
	if run == nil {
		return VacuumResult{}, errors.New("runner is nil")
	}
	sqlite3 := opts.SQLite3
	if sqlite3 == "" {
		sqlite3 = "sqlite3"
	}

	before, err := queryStats(ctx, run, sqlite3, opts.DBPath)
	if err != nil {
		return VacuumResult{}, err
	}
	if before.AutoVacuum != 2 {
		return VacuumResult{}, fmt.Errorf("auto_vacuum is %d; set PRAGMA auto_vacuum=INCREMENTAL and VACUUM first", before.AutoVacuum)
	}

	vacuumSQL := fmt.Sprintf("PRAGMA incremental_vacuum(%d);", opts.Pages)
	if _, err := run(ctx, sqlite3, "-batch", "-noheader", opts.DBPath, vacuumSQL); err != nil {
		return VacuumResult{}, fmt.Errorf("incremental vacuum: %w", err)
	}

	after, err := queryStats(ctx, run, sqlite3, opts.DBPath)
	if err != nil {
		return VacuumResult{}, err
	}
	result := VacuumResult{Before: before, After: after, RequestedPages: opts.Pages}
	if before.FreeList > after.FreeList {
		result.ReclaimedPages = before.FreeList - after.FreeList
	}
	return result, nil
}

func queryStats(ctx context.Context, run Runner, sqlite3, dbPath string) (PageStats, error) {
	out, err := run(ctx, sqlite3, "-batch", "-noheader", dbPath, statsSQL)
	if err != nil {
		return PageStats{}, fmt.Errorf("read page stats: %w", err)
	}
	return parseStats(out)
}

func parseStats(out []byte) (PageStats, error) {
	lines := make([]string, 0, 3)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) < 3 {
		return PageStats{}, fmt.Errorf("expected 3 stat rows, got %d", len(lines))
	}
	values := make([]int64, 3)
	for i := 0; i < 3; i++ {
		field := strings.Fields(lines[i])[0]
		n, err := strconv.ParseInt(field, 10, 64)
		if err != nil {
			return PageStats{}, fmt.Errorf("parse stat %d: %w", i, err)
		}
		values[i] = n
	}
	return PageStats{PageCount: values[0], FreeList: values[1], AutoVacuum: int(values[2])}, nil
}

func execRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
