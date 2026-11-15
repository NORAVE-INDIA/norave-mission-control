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
// accounts work on a development run only: local development and staging share
// one database, so the account is present on staging, and this is what keeps
// it from ever signing in there. Real accounts are never blocked.
func (s *Service) qaBlocked(email string) bool {
	return !s.set.Dev && IsQAEmail(email)
}
