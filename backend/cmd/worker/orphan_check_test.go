package main

import (
	"context"
	"errors"
	"testing"
)

type fakeOrphans struct {
	lines, reservations int64
	lineIDs, resIDs     []string
	err                 error
}

func (f fakeOrphans) CountOrphanOrderLines(context.Context) (int64, error) { return f.lines, f.err }
func (f fakeOrphans) SampleOrphanOrderLines(context.Context) ([]string, error) {
	return f.lineIDs, nil
}
func (f fakeOrphans) CountOrphanReservations(context.Context) (int64, error) {
	return f.reservations, nil
}
func (f fakeOrphans) SampleOrphanReservations(context.Context) ([]string, error) {
	return f.resIDs, nil
}

func TestOrphanCheck(t *testing.T) {
	id := "01020304-0506-0708-090a-0b0c0d0e0f10"
	boom := errors.New("boom")
	tests := []struct {
		name    string
		in      fakeOrphans
		wantErr bool
	}{
		{"clean", fakeOrphans{}, false},
		{"orphan lines", fakeOrphans{lines: 1, lineIDs: []string{id}}, true},
		{"orphan reservations", fakeOrphans{reservations: 2, resIDs: []string{id}}, true},
		{"query error", fakeOrphans{err: boom}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := orphanCheck(context.Background(), tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}
