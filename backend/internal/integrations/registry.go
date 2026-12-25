// Package integrations is the list of outside services Mission Control (and
// the store) connect to, with the settings each one needs. Keys are saved in
// the Vault, and the ones the store needs are also written as store secrets.
package integrations

import (
	"context"
	"strings"
)

// Outcome is what a connection test found, in plain words.
type Outcome struct {
	OK      bool
	Message string
	// Conclusive is false when the check could not be made (network down), so
	// nothing is recorded about the keys.
	Conclusive bool
}

// Tester checks saved settings against the outside service.
type Tester interface {
	Test(ctx context.Context, values map[string]string) (Outcome, error)
}

// Field is one setting of an integration.
type Field struct {
	Key    string
	Label  string
	Secret bool // masked everywhere, revealed never
	Store  bool // the store needs it, so saving also writes a store secret
	// Spaces lets the value hold spaces inside it, for example a sender written as NORAVÉ <invoices@norave.in>.
	// Line breaks and control characters are still refused.
	Spaces bool
	// Squash removes every space before saving, for a key shown in groups such as a Google app password
	// (abcd efgh ijkl mnop). It wins over Spaces.
	Squash bool
	// Optional may stay empty: the integration still counts as set up and works without it.
	Optional bool
	// Email is an email address, so the screen opens the email keyboard and the browser can suggest one.
	Email bool
}

// Integration is one entry of the registry.
type Integration struct {
	Key         string
	Name        string
	Description string
	// AvailableIn is the build step that switches it on, "" for a live one.
	AvailableIn string
	Fields      []Field
	Tester      Tester // nil for an integration that is not live
}

// Live reports whether the integration can be saved and tested today.
func (i Integration) Live() bool { return i.AvailableIn == "" }

// StoreUses reports whether the store reads any of the settings.
func (i Integration) StoreUses() bool {
	for _, f := range i.Fields {
		if f.Store {
			return true
		}
	}
	return false
}

// Field returns the setting with this key.
func (i Integration) Field(key string) (Field, bool) {
	for _, f := range i.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// ItemKey is the integration_key of the Vault row that holds a setting.
func (i Integration) ItemKey(f Field) string { return i.Key + "." + f.Key }

// ItemName is the Vault row name of a setting, for example "Cloudflare Turnstile secret key".
func (i Integration) ItemName(f Field) string { return i.Name + " " + strings.ToLower(f.Label) }

// StoreName is the vault.store_secrets name of a setting the store needs.
func (i Integration) StoreName(f Field) string { return i.Key + "_" + f.Key }

// Category is the Vault category every integration row sits in.
const Category = "Integrations"

// TurnstileKey is the registry key of the real Turnstile integration.
const TurnstileKey = "turnstile"

// TurnstileLike is a copy of the Turnstile integration under another key, with its own
// Vault rows and store secrets. Tests register one so they never write the real keys.
func TurnstileLike(key string) Integration {
	in, _ := Find(TurnstileKey)
	in.Key, in.Name = key, "Test "+in.Name
	return in
}

// Registry is the ordered list of integrations. Those with an AvailableIn step
// answer NOT_YET_AVAILABLE until their own step switches them on.
func Registry() []Integration {
	return []Integration{
		{
			Key: "turnstile", Name: "Cloudflare Turnstile",
			Description: "The security check on the sign in page that keeps bots out.",
			Fields: []Field{
				{Key: "site_key", Label: "Site key", Store: true},
				{Key: "secret_key", Label: "Secret key", Secret: true, Store: true},
			},
			Tester: TurnstileTester{},
		},
		{
			Key: GoogleSignInKey, Name: "Google sign in",
			Description: "Lets shoppers sign in to the store with their Google account. Made in the Google Cloud console as an OAuth client of the Web application kind.",
			Fields: []Field{
				{Key: "client_id", Label: "Client ID", Store: true},
				{Key: "client_secret", Label: "Client secret", Secret: true, Store: true},
			},
			Tester: GoogleSignInTester{},
		},
		{
			Key: RazorpayKey, Name: "Razorpay",
			Description: "Takes UPI, card and net banking payments in the store. Make the keys in the Razorpay dashboard under Account and settings, then API keys; test keys start with rzp_test_ and live keys with rzp_live_. The webhook secret is the one you type when adding the store's webhook address in Razorpay.",
			Fields: []Field{
				{Key: "key_id", Label: "Key ID", Store: true},
				{Key: "key_secret", Label: "Key secret", Secret: true, Store: true},
				{Key: "webhook_secret", Label: "Webhook secret", Secret: true, Store: true},
			},
			Tester: RazorpayTester{},
		},
		{
			Key: ShiprocketKey, Name: "Shiprocket",
			Description: "Follows every parcel, so the store shows shoppers where their order is on NORAVÉ's own page. Make an API user in Shiprocket under Settings, API (an email that is not your own sign in) and save its email and password here. The webhook token is any long secret you choose: type the same one in Shiprocket under Settings, API, Webhooks, with the store's address ending in /hooks/v1/parcels.",
			Fields: []Field{
				{Key: "email", Label: "API user email", Store: true, Email: true},
				{Key: "password", Label: "API user password", Secret: true, Store: true},
				{Key: "webhook_token", Label: "Webhook token", Secret: true, Store: true, Optional: true},
			},
			Tester: ShiprocketTester{},
		},
		{
			Key: ResendKey, Name: "Resend",
			Description: "Emails invoices to customers now, order and sign in emails later. Send from needs a domain verified in Resend; until then emails only reach the Resend account's own address.",
			Fields: []Field{
				{Key: "api_key", Label: "API key", Secret: true, Store: true},
				{Key: "from", Label: "Send from", Store: true, Spaces: true},
			},
			Tester: ResendTester{},
		},
		{
			Key: GmailKey, Name: "Gmail",
			Description: "Emails invites and invoices, and the store's sign in codes for shoppers, from a Gmail address to anyone, with no domain needed. Use an app password from the Google account (Security, then App passwords), not the normal password. Google allows about 500 emails a day. When Gmail is set up it is used instead of Resend.",
			Fields: []Field{
				{Key: "address", Label: "Gmail address", Store: true, Email: true},
				{Key: "app_password", Label: "App password", Secret: true, Squash: true, Store: true},
			},
			Tester: GmailTester{},
		},
		{
			Key: AmazonKey, Name: "Amazon Selling Partner API",
			Description: "Reads your Amazon.in listings every 6 hours so the Amazon page can compare them with the store. Read only: it never changes a listing.",
			Fields: []Field{
				{Key: "client_id", Label: "LWA client ID"},
				{Key: "client_secret", Label: "LWA client secret", Secret: true},
				{Key: "refresh_token", Label: "Refresh token", Secret: true},
				{Key: "seller_id", Label: "Merchant token"},
			},
			Tester: AmazonTester{},
		},
		{
			Key: GroqKey, Name: "Groq",
			Description: "Writes search titles and descriptions from a product's own facts with the AI button, and turns a shopper's spoken search on the store into words. Free tier. For writing, only product and brand facts are sent, never a shopper's details or a price; for voice search, only the few seconds the shopper speaks, which the store never keeps.",
			Fields: []Field{
				// Store: the store reads it as groq_api_key for voice search (owner, 10 Dec 2026).
				{Key: "api_key", Label: "API key", Secret: true, Store: true},
			},
			Tester: GroqTester{},
		},
		{
			Key: GooglePlacesKey, Name: "Google Places",
			Description: "Finds shops and makers by search on the Leads page, with their phone, website and map link. Google bills each search, so set a monthly cap in Google Cloud.",
			Fields: []Field{
				{Key: "api_key", Label: "API key (Places API New)", Secret: true},
			},
			Tester: GooglePlacesTester{},
		},
		{
			Key: GoogleSearchKey, Name: "Google Search Console",
			Description: "Reads once a day what people type into Google before they see the store, for the Google search page. Read only. In Google Cloud, switch on the Search Console API, make a service account and download its key as JSON. In Search Console, add the account's email under Settings, Users and permissions, as a restricted user. Then paste everything in the downloaded file here.",
			Fields: []Field{
				{Key: "service_account_key", Label: "Service account key", Secret: true, Spaces: true},
			},
			Tester: GoogleSearchTester{},
		},
	}
}

// AmazonKey is the registry key of the Amazon connection.
const AmazonKey = "amazon"

// GooglePlacesKey is the registry key of the Google Places connection.
const GooglePlacesKey = "google_places"

// GoogleSearchKey is the registry key of the Search Console connection.
const GoogleSearchKey = "google_search"

// GoogleSearchItem is the Vault row of its one setting.
const GoogleSearchItem = GoogleSearchKey + ".service_account_key"

// Find returns the integration with this key.
func Find(key string) (Integration, bool) {
	for _, i := range Registry() {
		if i.Key == key {
			return i, true
		}
	}
	return Integration{}, false
}
