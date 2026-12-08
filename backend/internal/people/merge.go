package people

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Merged is what a merge moved into the account (Phase 6b): lists moved over, lists both were on (kept once), visitor
// links, choice records, and whether the number came over (only when the account had none).
type Merged struct {
	Into        string `json:"into"`
	ListsMoved  int    `json:"lists_moved"`
	ListsJoined int    `json:"lists_joined"`
	Visitors    int    `json:"visitors"`
	Choices     int    `json:"choices"`
	PhoneMoved  bool   `json:"phone_moved"`
}

type mergeAnswer struct {
	Result      string `json:"result"`
	ListsMoved  int    `json:"lists_moved"`
	ListsJoined int    `json:"lists_joined"`
	Visitors    int    `json:"visitors"`
	Choices     int    `json:"choices"`
	PhoneMoved  bool   `json:"phone_moved"`
}

// mergeRefused turns the store function's refusal into the words the screen shows.
func mergeRefused(result string) error {
	conflict := func(code, msg string) error {
		return &httpapi.Problem{Status: http.StatusConflict, Code: code, Message: msg}
	}
	switch result {
	case "merged":
		return nil
	case "not_found":
		return notFound("PERSON_NOT_FOUND", "That person is not here.")
	case "same":
		return invalid(map[string]string{"into": "Pick another person: this is the same one."})
	case "into_no_account":
		return invalid(map[string]string{"into": "Pick a person with an account to merge into."})
	case "from_has_account":
		return conflict("HAS_ACCOUNT", "This person already has an account. Open the record without an account and merge that one into this account.")
	case "from_has_orders":
		return conflict("HAS_ORDERS", "This person has orders, so their record has to stay.")
	case "forgotten":
		return conflict("FORGOTTEN", "One of them asked to be forgotten, so they cannot be merged.")
	default:
		return fmt.Errorf("merge answered %q", result)
	}
}

// Merge moves a record without an account (a number or email left on Notify me or a signup) into an account, then
// removes it, in the store's own function, and records who did it. Needs people.manage and a fresh code (route).
func (s *Service) Merge(ctx context.Context, actor Actor, fromID, intoID string) (Merged, error) {
	if !uuidRe.MatchString(fromID) {
		return Merged{}, notFound("PERSON_NOT_FOUND", "That person is not here.")
	}
	if !uuidRe.MatchString(intoID) {
		return Merged{}, invalid(map[string]string{"into": "Pick a person with an account to merge into."})
	}
	var out Merged
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		from, err := q.PeopleGet(ctx, fromID)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("PERSON_NOT_FOUND", "That person is not here.")
		} else if err != nil {
			return fmt.Errorf("read the person: %w", err)
		}
		raw, err := q.PeopleMerge(ctx, dbq.PeopleMergeParams{FromID: fromID, IntoID: intoID})
		if err != nil {
			return fmt.Errorf("merge the people: %w", err)
		}
		var a mergeAnswer
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			return fmt.Errorf("read the merge answer: %w", err)
		}
		if err := mergeRefused(a.Result); err != nil {
			return err
		}
		// Campaign links follow the person (15c); where the account kept is on that campaign already, the old link goes.
		if err := q.MoveCustomerCampaigns(ctx, dbq.MoveCustomerCampaignsParams{FromID: fromID, IntoID: intoID}); err != nil {
			return fmt.Errorf("move the campaign links: %w", err)
		}
		if err := q.RemoveCustomerFromCampaigns(ctx, &fromID); err != nil {
			return fmt.Errorf("remove the old campaign links: %w", err)
		}
		out = Merged{Into: intoID, ListsMoved: a.ListsMoved, ListsJoined: a.ListsJoined, Visitors: a.Visitors, Choices: a.Choices, PhoneMoved: a.PhoneMoved}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: ActionMerged, Entity: entityPeople,
			EntityID: intoID, Before: map[string]any{"merged": fromID, "phone": MaskPhone(from.Phone), "email": MaskEmail(from.Email)},
			After: out})
	})
	return out, err
}
