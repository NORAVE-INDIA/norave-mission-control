package main

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

type fakeOrphans struct {
	lines, reservations int64
	lineIDs, resIDs     []pgtype.UUID
	err                 error
}

func (f fakeOrphans) CountOrphanOrderLines(context.Context) (int64, error) { return f.lines, f.err }
func (f fakeOrphans) SampleOrphanOrderLines(context.Context) ([]pgtype.UUID, error) {
	return f.lineIDs, nil
}
func (f fakeOrphans) CountOrphanReservations(context.Context) (int64, error) {
	return f.reservations, nil
}
func (f fakeOrphans) SampleOrphanReservations(context.Context) ([]pgtype.UUID, error) {
	return f.resIDs, nil
}

func TestOrphanCheck(t *testing.T) {
	id := pgtype.UUID{Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}, Valid: true}
	boom := errors.New("boom")
	tests := []struct {
		name    string
		in      fakeOrphans
		wantErr bool
	}{
		{"clean", fakeOrphans{}, false},
		{"orphan lines", fakeOrphans{lines: 1, lineIDs: []pgtype.UUID{id}}, true},
		{"orphan reservations", fakeOrphans{reservations: 2, resIDs: []pgtype.UUID{id}}, true},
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
