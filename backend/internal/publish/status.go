// Package publish holds the plain rules shared by products, collections and the site: the status machine, the
// table of fields with their plain labels, the diff between two versions and the size limit of a snapshot.
// It imports no other NORAVE package, so any feature can use it.
package publish

// Status values of a product or collection, as stored.
const (
	Draft    = "draft"
	Active   = "active"
	Archived = "archived"
)

// Actions that move a product or collection between states.
const (
	ActPublish   = "publish"
	ActUnpublish = "unpublish"
	ActArchive   = "archive"
	ActUnarchive = "unarchive"
)

// transitions is the one status machine: from state, action, to state. Everything not listed is refused.
// Publishing an active product again is how a working copy goes live, so it stays active.
var transitions = []struct{ from, act, to string }{
	{Draft, ActPublish, Active},
	{Active, ActPublish, Active},
	{Active, ActUnpublish, Draft},
	{Draft, ActArchive, Archived},
	{Active, ActArchive, Archived},
	{Archived, ActUnarchive, Draft},
}

// Next returns the state an action leads to, and whether the action is allowed from the state.
func Next(from, act string) (string, bool) {
	for _, t := range transitions {
		if t.from == from && t.act == act {
			return t.to, true
		}
	}
	return "", false
}

// States lists the three stored states, for tests and filters.
func States() []string { return []string{Draft, Active, Archived} }

// Actions lists the four actions, for tests.
func Actions() []string { return []string{ActPublish, ActUnpublish, ActArchive, ActUnarchive} }
