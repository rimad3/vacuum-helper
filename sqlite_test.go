package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeResponse struct {
	out string
	err error
}

func sequenceRunner(t *testing.T, responses []fakeResponse, calls *[]string) Runner {
	t.Helper()
	index := 0
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		t.Helper()
		if index >= len(responses) {
			t.Fatalf("unexpected call %d", index)
		}
		if len(args) == 0 {
			t.Fatalf("missing SQL argument")
		}
		*calls = append(*calls, args[len(args)-1])
		resp := responses[index]
		index++
		return []byte(resp.out), resp.err
	}
}

func TestParseStats(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    PageStats
		wantErr bool
	}{
		{"three rows", "12\n4\n2\n", PageStats{PageCount: 12, FreeList: 4, AutoVacuum: 2}, false},
		{"extra whitespace", " 9 \n 0 \n 2 \n", PageStats{PageCount: 9, FreeList: 0, AutoVacuum: 2}, false},
		{"missing row", "12\n4\n", PageStats{}, true},
		{"bad number", "12\nx\n2\n", PageStats{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStats([]byte(tc.input))
			if (err != nil) != tc.wantErr {
				t.Fatalf("parseStats error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got != tc.want {
				t.Fatalf("parseStats = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRunVacuum(t *testing.T) {
	cases := []struct {
		name      string
		pages     int
		responses []fakeResponse
		want      VacuumResult
		wantErr   string
		wantCalls int
	}{
		{
			name:  "success",
			pages: 5,
			responses: []fakeResponse{
				{out: "10\n4\n2\n"},
				{out: ""},
				{out: "8\n1\n2\n"},
			},
			want: VacuumResult{
				Before:         PageStats{PageCount: 10, FreeList: 4, AutoVacuum: 2},
				After:          PageStats{PageCount: 8, FreeList: 1, AutoVacuum: 2},
				RequestedPages: 5,
				ReclaimedPages: 3,
			},
			wantCalls: 3,
		},
		{
			name:      "non incremental database",
			pages:     5,
			responses: []fakeResponse{{out: "10\n4\n0\n"}},
			wantErr:   "auto_vacuum",
			wantCalls: 1,
		},
		{
			name:      "stats read error",
			pages:     5,
			responses: []fakeResponse{{err: errors.New("boom")}},
			wantErr:   "read page stats",
			wantCalls: 1,
		},
		{
			name:  "vacuum error",
			pages: 5,
			responses: []fakeResponse{
				{out: "10\n4\n2\n"},
				{err: errors.New("locked")},
			},
			wantErr:   "incremental vacuum",
			wantCalls: 2,
		},
		{
			name:      "zero pages",
			pages:     0,
			wantErr:   "pages must be greater than zero",
			wantCalls: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			runner := sequenceRunner(t, tc.responses, &calls)
			got, err := RunVacuum(context.Background(), runner, VacuumOptions{DBPath: "app.db", Pages: tc.pages})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("RunVacuum error = %v, want containing %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("RunVacuum error = %v", err)
			}
			if len(calls) != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", len(calls), tc.wantCalls)
			}
			if tc.wantErr == "" && !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("RunVacuum = %+v, want %+v", got, tc.want)
			}
		})
	}
}
