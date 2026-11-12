// Package team manages who may use Mission Control: the member list, invites,
// role changes and disabling. Every change is audited in the same transaction.
package team

import (
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// MinOwners is how many owners (active or invited) must always remain.
const MinOwners = 2

// Actor is whoever makes a change: a signed in person, or the command line.
type Actor struct {
	ID     string // empty for the command line
	Name   string // the audit label
	Role   string
	System bool // the command line, which may do what an owner may
}

func (a Actor) isOwner() bool { return a.System || a.Role == auth.RoleOwner }

// Target is the member a change is aimed at.
type Target struct {
	ID     string
	Role   string
	Status string
}

func forbidden(message string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: message}
}

func validation(field, message string) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.",
		Fields: map[string]string{field: message},
	}
}

// checkInviteRole says whether actor may invite someone into role. Only an
// owner makes another owner.
func checkInviteRole(actor Actor, role string) error {
	if !auth.ValidRole(role) {
		return validation("role", "Choose one of the six roles.")
	}
	if role == auth.RoleOwner && !actor.isOwner() {
		return forbidden("Only an owner can invite another owner.")
	}
	return nil
}

// checkChange applies the team rules to a role or status change.
// remainingOwners counts the other owners that are active or invited, not
// counting the target. It returns nil when the change is allowed.
func checkChange(actor Actor, target Target, newRole, newStatus *string, remainingOwners int) error {
	if newRole == nil && newStatus == nil {
		return validation("role", "Choose a role or a status to change.")
	}
	if newRole != nil && !auth.ValidRole(*newRole) {
		return validation("role", "Choose one of the six roles.")
	}
	if newStatus != nil && *newStatus != "active" && *newStatus != "disabled" {
		return validation("status", "Choose active or disabled.")
	}

	changesRole := newRole != nil && *newRole != target.Role
	disables := newStatus != nil && *newStatus == "disabled" && target.Status != "disabled"
	if !changesRole && !disables && newStatus == nil {
		return nil // asking for what is already so
	}

	if !actor.System && actor.ID != "" && actor.ID == target.ID && (changesRole || disables) {
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "NOT_ON_YOURSELF", Message: "You cannot change your own role or disable yourself. Ask another owner."}
	}

	touchesOwner := target.Role == auth.RoleOwner || (changesRole && *newRole == auth.RoleOwner)
	if touchesOwner && (changesRole || newStatus != nil) && !actor.isOwner() {
		return forbidden("Only an owner can change an owner.")
	}

	losesOwner := target.Role == auth.RoleOwner && (target.Status == "active" || target.Status == "invited") &&
		((changesRole && *newRole != auth.RoleOwner) || disables)
	if losesOwner && remainingOwners < MinOwners {
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "OWNERS_REQUIRED", Message: "Mission Control needs at least two owners."}
	}
	return nil
}

// inviteURL is the link a new member opens.
func inviteURL(baseURL, token string) string { return baseURL + "/invite/" + token }
