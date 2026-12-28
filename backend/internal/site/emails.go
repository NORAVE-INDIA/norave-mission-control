package site

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// Customer emails (S6f): the words of every email NORAVE sends to a customer, edited here and kept in the site
// payload under "emails" ({"invoice": {"subject": "...", "body": "..."}}). Only what differs from the default
// below is stored, so a missing kind or field means the built in wording and a later change to a default still
// reaches an owner who never edited it. A sent email uses the published wording only.
//
// To add an email (login code, order confirmed, shipped): add one emailKind to emailKinds. The screen, the
// checks, the history, the preview and the test email all read the list. The sending code asks for its kind
// through Service.CustomerEmail; no sending package imports this one, the app wires a plain function.

// emailDetail is one thing the wording can fill in, written {name}.
type emailDetail struct {
	Name     string
	Label    string // what the owner sees on the chip, "Customer name"
	Sample   string // what the preview shows
	Max      int    // most letters a real value may have, 0 for the default
	Required bool   // a save that drops it is refused (the login code email cannot lose its code)
}

// emailKind is one email: its words by default and the details it can use.
type emailKind struct {
	Key     string
	Title   string // "Invoice email"
	When    string // one plain sentence: when it is sent
	Subject string
	Body    string
	Details []emailDetail
	Card    bool // the email shows its {code}, {offer} and {dates_line} on the code card, with a button to the store
}

const (
	maxEmailSubject = 120
	maxEmailBody    = 2000
	defaultMaxValue = 80
)

var emailKinds = append([]emailKind{
	{
		Key:     "invoice",
		Title:   "Invoice email",
		When:    "Sent when you email an invoice to a customer from Money, Invoices.",
		Subject: "Your {brand} invoice {invoice_number}",
		// A new line in the wording is a new line in the email, so the signature needs no special marks.
		Body: "Hello {customer_name},\n\nYour invoice {invoice_number} dated {invoice_date} for {total} is attached.\n\n{reply_line}\n\nThank you,\n{brand}",
		Details: []emailDetail{
			{Name: "customer_name", Label: "Customer name", Sample: "Harpreet Kaur"},
			{Name: "invoice_number", Label: "Invoice number", Sample: "NRV/26-27/00001"},
			{Name: "invoice_date", Label: "Invoice date", Sample: "14 Nov 2026"},
			{Name: "total", Label: "Total", Sample: "₹1,499"},
			{Name: "brand", Label: "Brand name", Sample: "NORAVÉ"},
			// Empty when the seller has no invoice email, so the sentence only appears when replies can arrive.
			{Name: "reply_line", Label: "Reply note", Sample: "If anything on it looks wrong, reply to this email.", Max: 200},
		},
	},
	{
		Key:     "code_kept",
		Title:   "Code kept for a shopper email",
		When:    "Sent when a code is kept for one shopper in Discounts, so they know it is there. Only that shopper can use it.",
		Subject: "A code kept for you at {brand}",
		// The code itself, what it takes off and its dates are on the card after the opening line (Card below).
		Body: "Hello {customer_name},\n\nWe have kept a code for you, and only you can use it.\n\nTap Use my code and it waits in your bag, ready for checkout. It is also kept in [your account](/account).\n\nWith care,\n{brand}",
		Card: true,
		Details: []emailDetail{
			customerNameDetail,
			// Not required in the wording: the card always shows it.
			{Name: "code", Label: "Code", Sample: "HARPREET10"},
			{Name: "offer", Label: "What it takes off", Sample: "10% off a bag of ₹2,000 or more", Max: 120},
			{Name: "brand", Label: "Brand name", Sample: "NORAVÉ"},
			// Empty when the code has no dates, so the sentence only appears when it has some.
			{Name: "dates_line", Label: "Dates note", Sample: "It works until 12 Jan 2027.", Max: 200},
		},
	},
}, orderEmailKinds...)

// The order emails (13b-2d) are sent by the store, which fills the details in and keeps these same words as its
// default (store internal/checkout/order_emails.json; TestOrderEmailDefaultsMatchTheStore keeps the two equal).
// The first paragraph of the body is the email's title.
var (
	orderNumberDetail  = emailDetail{Name: "order_number", Label: "Order number", Sample: "NRV-1042"}
	customerNameDetail = emailDetail{Name: "customer_name", Label: "Customer name", Sample: "Harpreet Kaur"}
	ticketNumberDetail = emailDetail{Name: "ticket_number", Label: "Ticket number", Sample: "T-1001"}
	returnNumberDetail = emailDetail{Name: "return_number", Label: "Request number", Sample: "R-1001"}
	refuseReasonDetail = emailDetail{Name: "reason", Label: "Why it was not accepted", Sample: "The photos show the piece has been worn, so it cannot be exchanged."}
	// The return pickup (5b3): who collects it, when, and its tracking number.
	pickupCourierDetail  = emailDetail{Name: "courier", Label: "Courier", Sample: "Delhivery"}
	pickupWhenDetail     = emailDetail{Name: "pickup_when", Label: "When it is collected", Sample: "on Friday, 11 Dec"}
	pickupTrackingDetail = emailDetail{Name: "pickup_tracking", Label: "Pickup tracking number", Sample: "1490811234567"}
)

var orderEmailKinds = []emailKind{
	{
		Key: "order_paid", Title: "Order confirmed email",
		When:    "Sent by the store when a shopper's payment goes through. The store sets the first paragraph as the email's title.",
		Subject: "Order {order_number} confirmed",
		Body:    "Thank you.\n\nYour order is confirmed. We email you again when it leaves us, with its tracking number.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_unfilled", Title: "Could not be filled email",
		When:    "Sent by the store when the last pieces went to someone else while the shopper paid, with a full refund. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} could not be filled",
		Body:    "We are sorry.\n\nThe last pieces were taken by someone else while you paid, so we could not fill this order. We are sending your money back in full to the way you paid. Banks usually show it within 5 to 7 working days.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_cancelled", Title: "Cancelled and refunded email",
		When:    "Sent when an order is cancelled from its page and refunded in full. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} is cancelled",
		Body:    "Your order is cancelled.\n\nWe have cancelled this order and are sending your money back in full to the way you paid. Banks usually show it within 5 to 7 working days.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_came_back", Title: "Came back to us email",
		When:    "Sent when an order whose parcel came back to us is refunded in full from its page. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} came back to us",
		Body:    "Your parcel came back to us.\n\nThe courier could not deliver your order and returned it to us, so we are sending your money back in full to the way you paid. Banks usually show it within 5 to 7 working days. If you would still like the piece, reply to this email and we will help you order it again.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_lost", Title: "Lost on the way email",
		When:    "Sent when an order the courier lost is refunded in full from its page. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} was lost on the way",
		Body:    "We are sorry.\n\nThe courier lost your parcel on its way to you, so we are sending your money back in full to the way you paid. Banks usually show it within 5 to 7 working days. If you would still like the piece, reply to this email and we will help you order it again.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_cancel_requested", Title: "Cancellation requested email",
		When:    "Sent when a shopper asks to cancel an order that is not packed yet. The team accepts it, or it is accepted by itself after a day. The store sets the first paragraph as the email's title.",
		Subject: "We have your request to cancel order {order_number}",
		Body:    "We have your request.\n\nYou asked us to cancel this order. We confirm it within a day, and your money goes back in full to the way you paid. Changed your mind? Open your order and choose Keep my order.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_kept", Title: "Order goes ahead email",
		When:    "Sent when a request to cancel is withdrawn, by the shopper or by the team after speaking with them. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} goes ahead",
		Body:    "Your order goes ahead.\n\nYour order is no longer being cancelled, so we are preparing it as planned. We email you when it leaves us, with its tracking number.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
	{
		Key: "order_ticket_opened", Title: "Help request received email",
		When:    "Sent at once when a shopper asks for help with an order: the ticket number and the 48 hour promise, the acknowledgement the E-Commerce Rules ask for. The store sets the first paragraph as the email's title.",
		Subject: "We have your message about order {order_number}",
		Body:    "We have your message.\n\nYour ticket number is {ticket_number}. We reply within 48 hours, by email and on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, ticketNumberDetail},
	},
	{
		Key: "order_ticket_reply", Title: "Help reply email",
		When:    "Sent when the team replies on a ticket in Complaints. The store sets the first paragraph as the email's title.",
		Subject: "A reply about order {order_number}, ticket {ticket_number}",
		Body:    "We have replied.\n\n{reply}\n\nYou can answer on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, ticketNumberDetail, {Name: "reply", Label: "The reply", Sample: "We are sorry the belt arrived scratched. A new one leaves us tomorrow.", Max: 2000, Required: true}},
	},
	{
		Key: "order_ticket_closed", Title: "Help closed email",
		When:    "Sent when the team closes a ticket with its outcome. The store sets the first paragraph as the email's title.",
		Subject: "Ticket {ticket_number} for order {order_number} is closed",
		Body:    "Your ticket is closed.\n\n{outcome}\n\nIf you need anything more, choose Help with this order on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, ticketNumberDetail, {Name: "outcome", Label: "Outcome", Sample: "A new belt was sent and arrived on 9 Dec 2026.", Max: 500, Required: true}},
	},
	{
		Key: "order_question_opened", Title: "Question received email",
		When:    "Sent at once when someone asks a question on the contact page. It never repeats what they typed, because anyone can type anyone's email. The store sets the first paragraph as the email's title.",
		Subject: "We have your question, ticket {ticket_number}",
		Body:    "We have your question.\n\nThank you for writing to us. We reply within 48 hours, to this email.",
		Details: []emailDetail{ticketNumberDetail},
	},
	{
		Key: "order_question_reply", Title: "Question reply email",
		When:    "Sent when the team replies to a question in Complaints. An answer to it goes to the customer care email. The store sets the first paragraph as the email's title.",
		Subject: "A reply to your question, ticket {ticket_number}",
		Body:    "Our reply.\n\n{reply}\n\nTo write back, reply to this email.",
		Details: []emailDetail{customerNameDetail, ticketNumberDetail, {Name: "reply", Label: "The reply", Sample: "Yes, the belt comes in brown from February.", Max: 2000, Required: true}},
	},
	{
		Key: "order_question_closed", Title: "Question closed email",
		When:    "Sent when the team closes a question with its outcome. The store sets the first paragraph as the email's title.",
		Subject: "Your question {ticket_number} is closed",
		Body:    "Your question is closed.\n\n{outcome}\n\nIf you need anything more, reply to this email.",
		Details: []emailDetail{customerNameDetail, ticketNumberDetail, {Name: "outcome", Label: "Outcome", Sample: "We answered by email on 9 Dec 2026.", Max: 500, Required: true}},
	},
	{
		Key: "order_return_asked", Title: "Return or exchange received email",
		When:    "Sent at once when a shopper asks to return or exchange pieces of a delivered order: the request number and when the team replies. The store sets the first paragraph as the email's title.",
		Subject: "We have your request for order {order_number}",
		Body:    "We have your request.\n\nYour request number is {return_number}. Our team looks at it within 48 hours and tells you the next step, by email and on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, returnNumberDetail},
	},
	{
		Key: "order_return_refused", Title: "Return or exchange not accepted email",
		When:    "Sent when the team refuses a return or exchange in Orders, with the reason they wrote. Any size held for an exchange goes back on sale. The store sets the first paragraph as the email's title.",
		Subject: "About your request for order {order_number}",
		Body:    "We have looked at your request {return_number}.\n\n{reason}\n\nYour order stays as it is. If you would like to talk it through, choose Help with this order on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, returnNumberDetail, refuseReasonDetail},
	},
	{
		Key: "order_return_pickup", Title: "Return pickup booked email",
		When:    "Sent when the team books the pickup of an approved return or exchange in Orders, with Shiprocket or by hand: who collects it, when and its tracking number. A new pickup day later sends nothing. The store sets the first paragraph as the email's title.",
		Subject: "Your pickup for order {order_number} is booked",
		Body:    "Your pickup is booked.\n\n{courier} comes for request {return_number} {pickup_when}. Its tracking number is {pickup_tracking}.\n\nPlease keep the piece ready in its box, with its tags.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, returnNumberDetail, pickupCourierDetail, pickupWhenDetail, pickupTrackingDetail},
	},
	{
		Key: "order_return_settled", Title: "Return or exchange settled email",
		When:    "Sent when the team settles a return or exchange in Orders: what each piece became (a refund and how much, the new size and its order, or a piece sent back and why). The new size's tracking number follows in the On its way email. The store sets the first paragraph as the email's title.",
		Subject: "Your request {return_number} for order {order_number} is settled",
		Body:    "Your request is settled.\n\n{outcome}\n\nYou can follow it on your order page.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, returnNumberDetail, {Name: "outcome", Label: "What happens", Sample: "₹1,499 for Ranch Boot, 9 goes back to the way you paid, within 5 to 7 working days. Your Ranch Boot in size 10 leaves us soon as order NRV-2080. Its tracking number follows by email.", Max: 2000, Required: true}},
	},
	{
		Key: "order_shipped", Title: "On its way email",
		When:    "Sent when an order is dispatched with its tracking number. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} is on its way",
		Body:    "On its way.\n\nYour order has left us and is usually with you in a few days. Its tracking number is below.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, {Name: "tracking", Label: "Tracking number", Sample: "SR123456789"}},
	},
	{
		Key: "order_tracking", Title: "New tracking number email",
		When:    "Sent when the tracking of a parcel on its way is corrected. The store sets the first paragraph as the email's title.",
		Subject: "New tracking number for order {order_number}",
		Body:    "A new tracking number.\n\nThe tracking number of your parcel has changed. The new number is below.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, {Name: "tracking", Label: "Tracking number", Sample: "SR123456789"}},
	},
	{
		Key: "order_delivered", Title: "Delivered email",
		When:    "Sent when an order is marked delivered. The store sets the first paragraph as the email's title.",
		Subject: "Your order {order_number} is delivered",
		Body:    "Delivered.\n\nYour order arrived on {delivered_on}. We hope it becomes a favourite. If anything is not right, reply to this email and we will help.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, {Name: "delivered_on", Label: "Delivery day", Sample: "22 Nov 2026"}},
	},
	{
		Key: "order_address", Title: "New delivery address email",
		When:    "Sent when the address of an order is changed before packing. The store sets the first paragraph as the email's title.",
		Subject: "New delivery address for order {order_number}",
		Body:    "Your new address.\n\nYour order will now be delivered to {address}.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail, {Name: "address", Label: "New address", Sample: "Harpreet Kaur, 12 New Road, Noida, Uttar Pradesh 201301", Max: 300, Required: true}},
	},
	{
		Key: "order_new_date", Title: "New dispatch date email",
		When:    "Sent to each shopper who paid when their batch gets a new dispatch date. The store sets the first paragraph as the email's title.",
		Subject: "A new dispatch date for order {order_number}",
		Body:    "A new date.\n\nThe batch your piece is made in is running late, and we are sorry for the wait. Each piece below shows the day it now leaves us. If you would rather not wait, reply to this email and we will cancel your order and refund you in full.",
		Details: []emailDetail{orderNumberDetail, customerNameDetail},
	},
}

func emailKindOf(key string) (emailKind, bool) {
	for _, k := range emailKinds {
		if k.Key == key {
			return k, true
		}
	}
	return emailKind{}, false
}

// EmailTemplate is the subject and body of one email.
type EmailTemplate struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// Emails is the wording of every email by kind, as a customer would get it (stored or default).
type Emails map[string]EmailTemplate

// EmailPlaceholder is a detail as the screen needs it.
type EmailPlaceholder struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// EmailKindInfo is one email as the screen needs it, so a new kind needs no change in the frontend.
type EmailKindInfo struct {
	Key            string             `json:"key"`
	Title          string             `json:"title"`
	When           string             `json:"when"`
	DefaultSubject string             `json:"default_subject"`
	DefaultBody    string             `json:"default_body"`
	Placeholders   []EmailPlaceholder `json:"placeholders"`
}

func emailKindInfos() []EmailKindInfo {
	out := make([]EmailKindInfo, 0, len(emailKinds))
	for _, k := range emailKinds {
		info := EmailKindInfo{Key: k.Key, Title: k.Title, When: k.When, DefaultSubject: k.Subject, DefaultBody: k.Body, Placeholders: []EmailPlaceholder{}}
		for _, d := range k.Details {
			info.Placeholders = append(info.Placeholders, EmailPlaceholder{Name: d.Name, Label: d.Label, Required: d.Required})
		}
		out = append(out, info)
	}
	return out
}

func (k emailKind) detailNames() []string {
	out := make([]string, len(k.Details))
	for i, d := range k.Details {
		out[i] = d.Name
	}
	return out
}

// friendlyDetails lists what a person can fill in with the exact braces, "Customer name {customer_name}, ...".
func (k emailKind) friendlyDetails() string {
	parts := make([]string, len(k.Details))
	for i, d := range k.Details {
		parts[i] = d.Label + " {" + d.Name + "}"
	}
	return strings.Join(parts, ", ")
}

// checkEmailTemplate validates one email's words and returns them cleaned, with every refusal under the key of
// its field (emails.invoice.subject, emails.invoice.body). The letters counted are the ones a reader sees, and
// a detail counts as one.
func checkEmailTemplate(k emailKind, t EmailTemplate) (EmailTemplate, map[string]string) {
	bad := map[string]string{}
	subjectKey, bodyKey := "emails."+k.Key+".subject", "emails."+k.Key+".body"
	subject, okSubject := catalog.CleanText(t.Subject, false)
	body, okBody := catalog.CleanText(t.Body, true)
	switch {
	case !okSubject:
		bad[subjectKey] = "Keep the subject on one line, without special characters."
	case mail.HasPrivate(subject) || mail.HasBidi(subject):
		bad[subjectKey] = "Remove the special characters from the subject."
	}
	switch {
	case !okBody:
		bad[bodyKey] = "Remove the special characters."
	case mail.HasPrivate(body) || mail.HasBidi(body):
		bad[bodyKey] = "Remove the special characters."
	}
	names := k.detailNames()
	if _, done := bad[subjectKey]; !done {
		if msg := k.checkSubject(subject, names); msg != "" {
			bad[subjectKey] = msg
		}
	}
	if _, done := bad[bodyKey]; !done {
		if msg := k.checkBody(body, names); msg != "" {
			bad[bodyKey] = msg
		}
	}
	if _, done := bad[bodyKey]; !done {
		for _, d := range k.Details {
			if d.Required && !strings.Contains(subject+body, "{"+d.Name+"}") {
				bad[bodyKey] = fmt.Sprintf("This email needs {%s} (%s) in it.", d.Name, strings.ToLower(d.Label))
				break
			}
		}
	}
	return EmailTemplate{Subject: subject, Body: body}, bad
}

// unknownDetail is the first {name} in text that the email cannot fill in, in the order written.
func (k emailKind) unknownDetail(text string) string {
	known := k.detailNames()
	for _, n := range mail.FindDetails(text) {
		if !contains(known, n) {
			return n
		}
	}
	return ""
}

func (k emailKind) unknownMessage(name string) string {
	return fmt.Sprintf("{%s} is not available in this email. You can fill in: %s.", name, k.friendlyDetails())
}

func (k emailKind) checkSubject(subject string, names []string) string {
	if n := k.unknownDetail(subject); n != "" {
		return k.unknownMessage(n)
	}
	if utf8.RuneCountInString(subject) > maxEmailSubject*rawFactor {
		return fmt.Sprintf("Keep the subject to %d letters or fewer.", maxEmailSubject)
	}
	n := utf8.RuneCountInString(mail.Protect(subject, names))
	switch {
	case n == 0:
		return "Write a subject."
	case n > maxEmailSubject:
		return fmt.Sprintf("Keep the subject to %d letters or fewer. This is %d.", maxEmailSubject, n)
	}
	return ""
}

func (k emailKind) checkBody(body string, names []string) string {
	if utf8.RuneCountInString(body) > maxEmailBody*rawFactor {
		return fmt.Sprintf("Keep the email to %d letters or fewer.", maxEmailBody)
	}
	if n := k.unknownDetail(body); n != "" {
		return k.unknownMessage(n)
	}
	protected := mail.Protect(body, names)
	if mail.DetailInAddress(protected) {
		return "A link address cannot hold a detail like {customer_name}. Use it in the words of the link instead."
	}
	if strings.TrimSpace(protected) == "" {
		return "Write the email."
	}
	return markdownField(protected, mdText, "email", maxEmailBody)
}

// checkEmails validates the kinds a save carries. The answer holds one entry per kind sent: nil means "back to
// the default" (a kind equal to its default, or with both fields empty), else only the fields that differ.
func checkEmails(in map[string]EmailTemplate) (map[string]any, map[string]string) {
	patch := map[string]any{}
	bad := map[string]string{}
	keys := make([]string, 0, len(in))
	for key := range in {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		k, ok := emailKindOf(key)
		if !ok {
			bad["emails."+key] = "That email does not exist."
			continue
		}
		t := in[key]
		if strings.TrimSpace(t.Subject) == "" && strings.TrimSpace(t.Body) == "" {
			patch[key] = nil
			continue
		}
		clean, more := checkEmailTemplate(k, t)
		merge(bad, more)
		if len(more) > 0 {
			continue
		}
		stored := map[string]any{}
		if clean.Subject != k.Subject {
			stored["subject"] = clean.Subject
		}
		if clean.Body != k.Body {
			stored["body"] = clean.Body
		}
		if len(stored) == 0 {
			patch[key] = nil
			continue
		}
		patch[key] = stored
	}
	return patch, bad
}

// mergeEmails is the draft's emails with a save's kinds put in: a kind not in the save is kept as it is, a nil
// one is removed. The map it reads is not changed.
func mergeEmails(base any, patch map[string]any) map[string]any {
	out := map[string]any{}
	if m, ok := base.(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

// emailsOf reads the wording of every email in a payload: what is stored, else the default. A payload without
// the part, with a part of the wrong shape or with a kind no longer in the list shows the defaults.
func emailsOf(payload map[string]any) Emails {
	raw, _ := payload["emails"].(map[string]any)
	out := Emails{}
	for _, k := range emailKinds {
		t := EmailTemplate{Subject: k.Subject, Body: k.Body}
		if m, ok := raw[k.Key].(map[string]any); ok {
			if s := str(m["subject"]); s != "" {
				t.Subject = s
			}
			if s := str(m["body"]); s != "" {
				t.Body = s
			}
		}
		out[k.Key] = t
	}
	return out
}

// emailKeys are the flat keys of the history, one subject and one body per kind, from the list.
func emailKeys() []string {
	var out []string
	for _, k := range emailKinds {
		out = append(out, "emails_"+k.Key+"_subject", "emails_"+k.Key+"_body")
	}
	return out
}

// emailsFlat adds the wording a customer would get, for the history and the diff.
func emailsFlat(e Emails, out map[string]any) {
	for _, k := range emailKinds {
		out["emails_"+k.Key+"_subject"] = e[k.Key].Subject
		out["emails_"+k.Key+"_body"] = e[k.Key].Body
	}
}

// emailFields are the lines of the version history for the emails.
func emailFields() []publish.Field {
	var out []publish.Field
	for _, k := range emailKinds {
		out = append(out,
			publish.Field{Key: "emails_" + k.Key + "_subject", Label: k.Title + " subject", Kind: publish.KindText},
			publish.Field{Key: "emails_" + k.Key + "_body", Label: k.Title + " body", Kind: publish.KindText})
	}
	return out
}
