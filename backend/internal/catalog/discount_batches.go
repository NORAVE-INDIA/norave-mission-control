package catalog

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Batches of one-off redeem codes (Phase 7, step 7e2): an offer holds the rules, and each of its codes is the offer's
// start, a dash and 8 random letters and numbers, so one code can be given to one person (a creator's followers, a
// thank you card in the box). Plan: norave-workspace/08-strategy/tech/PHASE-7-CODES-PLAN.md.

// batchLetters leaves out the letters and numbers people misread when typing a code from a card: 0 and O, 1, I and L.
const batchLetters = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// batchTail is how many random letters and numbers follow the start: 31^8 is about 850 billion, so a code cannot be
// guessed within the store's 30 wrong tries a day.
const batchTail = 8

// batchCode is one code of a batch: the start, a dash and the random tail, from the operating system's randomness.
func batchCode(start string) (string, error) {
	var b strings.Builder
	b.WriteString(start)
	b.WriteByte('-')
	letters := big.NewInt(int64(len(batchLetters)))
	for range batchTail {
		n, err := rand.Int(rand.Reader, letters)
		if err != nil {
			return "", fmt.Errorf("draw a code: %w", err)
		}
		b.WriteByte(batchLetters[n.Int64()])
	}
	return b.String(), nil
}

// makeBatch makes n codes for an offer in the transaction that made it. A code already taken (anywhere) is drawn
// again; that is so rare that a few draws more than n always end it, and running out says so instead of looping.
func makeBatch(ctx context.Context, q *dbq.Queries, offerID, start string, n int) error {
	made := 0
	for tries := 0; made < n; tries++ {
		if tries >= n+50 {
			return fmt.Errorf("make batch codes: only %d of %d after %d draws", made, n, tries)
		}
		code, err := batchCode(start)
		if err != nil {
			return err
		}
		if err := q.LockCodeText(ctx, code); err != nil {
			return err
		}
		added, err := q.AddBatchCode(ctx, dbq.AddBatchCodeParams{OfferID: offerID, Code: code})
		if err != nil {
			return fmt.Errorf("add a batch code: %w", err)
		}
		made += int(added)
	}
	return nil
}

// BatchFile is an offer's codes as a spreadsheet file, one code a line with how often it was used.
type BatchFile struct {
	Name  string
	Bytes []byte
}

// BatchCodesFile hands the codes of a batch to an owner or admin (they are money, so it needs price.change, a fresh
// code at the route, and is kept in the audit log with who took them).
func (s *Service) BatchCodesFile(ctx context.Context, actor Actor, id string) (BatchFile, error) {
	if err := canManageCodes(actor); err != nil {
		return BatchFile{}, err
	}
	if !auth.IsUUID(id) {
		return BatchFile{}, notFound("code")
	}
	offer, err := s.q.GetDiscountCode(ctx, id)
	if noRows(err) || (err == nil && offer.BatchSize == nil) {
		return BatchFile{}, notFound("batch")
	}
	if err != nil {
		return BatchFile{}, err
	}
	rows, err := s.q.BatchCodes(ctx, dbq.BatchCodesParams{OfferID: id, WithTest: s.withTest})
	if err != nil {
		return BatchFile{}, fmt.Errorf("read batch codes: %w", err)
	}
	var b bytes.Buffer
	b.WriteString("Code,Used\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%s,%d\n", r.Code, r.Uses) // codes are letters, numbers and dashes, so nothing needs quoting
	}
	if err := s.inTx(ctx, func(q *dbq.Queries) error {
		return record(ctx, q, actor, audit.ActionDiscountBatchDownloaded, audit.EntityDiscount, id, nil, map[string]any{"redeem_code": offer.Code, "codes": len(rows)})
	}); err != nil {
		return BatchFile{}, err
	}
	return BatchFile{Name: "NORAVE-codes-" + offer.Code + ".csv", Bytes: b.Bytes()}, nil
}
