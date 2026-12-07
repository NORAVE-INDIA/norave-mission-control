// Package leads is the list of shops and makers worth a call or a visit, found through Google Places
// or brought in from a CSV, with where each one stands. Nothing here touches the store.
package leads

import "time"

// Actor is the person behind a change.
type Actor struct{ ID, Name string }

// Kinds of lead and the follow up states, in the order the screen shows them.
var (
	Kinds    = []string{"supplier", "shop", "other"}
	Statuses = []string{"new", "contacted", "replied", "visiting", "partner", "not_interested"}
)

// Lead is one saved business.
type Lead struct {
	ID            string    `json:"id"`
	Kind          string    `json:"kind"`
	Name          string    `json:"name"`
	Category      string    `json:"category"`
	Phone         string    `json:"phone"`
	Website       string    `json:"website"`
	Address       string    `json:"address"`
	City          string    `json:"city"`
	MapsURL       string    `json:"maps_url"`
	PlaceID       string    `json:"place_id"`
	Rating        *float64  `json:"rating"`
	Reviews       *int      `json:"reviews"`
	Source        string    `json:"source"`
	Status        string    `json:"status"`
	Notes         string    `json:"notes"`
	NextFollowUp  string    `json:"next_follow_up"` // YYYY-MM-DD or ""
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Place is one business as Google Places or a CSV describes it, before it is saved. SavedID is set when
// the same place is already in the list.
type Place struct {
	PlaceID  string   `json:"place_id"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Phone    string   `json:"phone"`
	Website  string   `json:"website"`
	Address  string   `json:"address"`
	City     string   `json:"city"`
	MapsURL  string   `json:"maps_url"`
	Rating   *float64 `json:"rating"`
	Reviews  *int     `json:"reviews"`
	SavedID  string   `json:"saved_id,omitempty"`
}

// SearchResult is one page of Google results.
type SearchResult struct {
	Places    []Place `json:"places"`
	NextToken string  `json:"next_token"`
}

// SaveResult says how many places were added and how many were already there.
type SaveResult struct {
	Saved   int      `json:"saved"`
	Skipped int      `json:"skipped"`
	IDs     []string `json:"ids"`
}

// Patch is what the editor changes on a saved lead.
type Patch struct {
	Kind         string `json:"kind" validate:"required,oneof=supplier shop other"`
	Status       string `json:"status" validate:"required,oneof=new contacted replied visiting partner not_interested"`
	Notes        string `json:"notes" validate:"max=2000"`
	NextFollowUp string `json:"next_follow_up" validate:"omitempty,datetime=2006-01-02"`
	// AddNote, when given, is added under the saved notes instead of Notes replacing them (the MCP's add_note).
	AddNote string `json:"add_note" validate:"max=2000"`
}

// Summary is the count of leads in each state.
type Summary struct {
	Connected bool           `json:"connected"`
	Scraper   bool           `json:"scraper"` // the Google Maps scraper is installed on this computer
	Total     int            `json:"total"`
	ByStatus  map[string]int `json:"by_status"`
}
