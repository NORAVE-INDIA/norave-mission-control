package site

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The store design switch (Phase 19a): which store shoppers and the team see. Today's store for everyone, the new
// store only on team devices (Mission Control's Do not count link), or the new store for everyone. The store reads
// the payload key "design" (store backend internal/site, proxy.ts) and treats anything else as today's store. Only
// owners and admins move it (store.design); a version restore never moves it, like the store mode.

const (
	designCurrent  = "current"
	designTeam     = "team"
	designEveryone = "everyone"
)

// designNames are the switch's positions as people read them in the history and the diff.
var designNames = map[string]string{
	designCurrent:  "Current store",
	designTeam:     "New store for the team",
	designEveryone: "New store for everyone",
}

const designRefused = "Only owners and admins change the store design."

// checkDesign validates the position a person picked. Empty means today's store.
func checkDesign(in string) (any, map[string]string) {
	if in == "" {
		in = designCurrent
	}
	if _, ok := designNames[in]; !ok {
		return in, map[string]string{"design": "Pick one of the three store designs."}
	}
	return in, map[string]string{}
}

// designOf reads the switch of a payload; anything this build does not know is today's store, as the store reads it.
func designOf(payload map[string]any) string {
	d := str(payload["design"])
	if _, ok := designNames[d]; !ok {
		return designCurrent
	}
	return d
}

// designFlat adds the switch by name for the history and the diff.
func designFlat(d string, out map[string]any) {
	out["design"] = designNames[d]
}

// designReadiness reminds whoever publishes that the new store is on.
func designReadiness(d string) []Item {
	switch d {
	case designTeam:
		return []Item{{"NEW_STORE_TEAM", "Team devices see the new store; shoppers still see today's.", "design", levelWarning}}
	case designEveryone:
		return []Item{{"NEW_STORE_EVERYONE", "Everyone sees the new store.", "design", levelWarning}}
	}
	return nil
}

// designAllowed refuses a save that moves the switch by someone without store.design. Sending it unchanged, or not at
// all, is fine, so editors keep saving the rest of the site.
func designAllowed(actor Actor, base, parts map[string]any) error {
	next, sent := parts["design"]
	if !sent || next == designOf(base) || auth.Can(actor.Role, auth.PermStoreDesign) {
		return nil
	}
	return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: designRefused, Fields: map[string]string{"design": designRefused}}
}
