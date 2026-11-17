package auth

import "strings"

// QAEmailSuffix ends the email of every QA test account (see cmd/qa-accounts).
// .invalid is reserved and can never be a real mailbox.
const QAEmailSuffix = "@qa.invalid"

// IsQAEmail reports whether email belongs to a QA test account.
func IsQAEmail(email string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(email)), QAEmailSuffix)
}

// qaBlocked says a QA account must be treated as if it does not exist. QA
// accounts work on a local development run only. Staging shares the database
// but sits on the public internet, so it refuses them like production (and any
// run that was not told it may allow them). Real accounts are never blocked.
func (s *Service) qaBlocked(email string) bool {
	return !s.set.AllowQA && IsQAEmail(email)
}
