// Package app wires the domain packages into the router: who must be signed
// in, which routes are public, and which permission each protected route needs.
// cmd/api and the end to end tests both use it, so the tests exercise the
// real wiring.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/amazon"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/analytics"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/board"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/dashboard"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/delivery"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/costs"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/eway"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/margin"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/partners"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/payouts"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/pnl"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/purchases"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/returns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/seller"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/vendors"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/indexnow"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/leads"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/live"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/mcp"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/news"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/people"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/reviews"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/search"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/system"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/tools"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// Params is what the wiring needs.
type Params struct {
	Config  config.Config
	Pool    *pgxpool.Pool
	Pinger  httpapi.Pinger
	Started time.Time
	Version string
	// Turnstile is the sign in bot check. Nil uses Cloudflare with the configured secret.
	Turnstile auth.Turnstile
	// Now is the clock. Nil is time.Now.
	Now func() time.Time
	// Media is the media library service. Nil means media storage is not set
	// up, and the media routes answer 503.
	Media *media.Service
	// MediaBaseURL is the public address in front of media keys for catalog image links. Empty uses the
	// configured MEDIA_PUBLIC_BASE_URL (tests set it to match their fake store).
	MediaBaseURL string
	// Testers replaces the connection test of an integration (tests use fakes).
	Testers map[string]integrations.Tester
	// AmazonLister and AmazonCreds replace the Selling Partner API reader and the saved keys (tests only).
	AmazonLister func(amazon.Credentials) amazon.Lister
	AmazonCreds  func(context.Context) (amazon.Credentials, error)
	// Shiprocket replaces the saved Shiprocket API user with a fake one for orders (tests only).
	Shiprocket orders.ShiprocketNow
	// LeadsSearcher and LeadsKey replace the Google Places client and the saved key (tests only).
	LeadsSearcher func(key string) leads.Searcher
	LeadsKey      func(context.Context) (string, error)
	// Store sends the signed calls to the store. Nil builds it from STORE_INTERNAL_URL and INTERNAL_HMAC_KEYS;
	// when those are missing the calls stay queued and the tick job sends them later. Tests pass a client that
	// points at a fake store.
	Store *outbox.Client
	// InvoiceFiles and InvoiceMailer replace where printed invoices are kept and how they are emailed (tests only).
	InvoiceFiles invoice.Files
	// PayoutsBaseURL and PayoutsKeys point Razorpay payouts at a fake Razorpay with fake keys (tests only), so tests
	// never read or write the real Razorpay keys.
	PayoutsBaseURL string
	// BillReader replaces Groq for Scan a bill (tests only).
	BillReader expenses.BillReader
	// GroqURL points the AI models card at a fake Groq (tests only): its list at GroqURL/models, its answers at
	// GroqURL/chat/completions.
	GroqURL       string
	PayoutsKeys   payouts.Keys
	InvoiceMailer func(context.Context) (invoice.Mailer, error)
	// TeamMailer replaces how invite links are emailed (tests only).
	TeamMailer func(context.Context) (team.Mailer, error)
	// AuthMailer replaces how forgot password links are emailed (tests only).
	AuthMailer func(context.Context) (auth.Mailer, error)
	// TestTurnstileKey, set only by tests, makes the Turnstile keys be saved and read
	// under this integration key instead of the real one.
	TestTurnstileKey string
	// TestRazorpayKey, set only by tests, gives the payments switch its own copy of Razorpay and its own
	// switch row, so tests never touch the real keys or move the store's real switch.
	TestRazorpayKey string
	// MCPFetch replaces how the MCP sign in fetches apps' client files (tests only), so tests never reach claude.ai.
	MCPFetch *http.Client
	// MCPUpload replaces how upload_photo sends an inline photo to storage (tests only, for the in-memory store).
	MCPUpload *http.Client
}

// Wire connects sign in, the team, the audit log and the system card to deps.
// Everything under /v1 needs a session except sign in, the invite endpoints and
// the session probe.
func Wire(deps *httpapi.Deps, p Params) {
	cfg := p.Config
	// The sign in secret is read from the Vault first (both keys saved, cached 60 seconds), then the environment
	// only when no secret is saved. A saved secret that cannot be read makes sign in answer 503.
	secrets := integrations.NewTurnstileSecrets(p.Pool, cfg.VaultMasterKey, p.Now)
	if p.TestTurnstileKey != "" {
		secrets.UseIntegration(p.TestTurnstileKey)
	}
	ts := p.Turnstile
	if ts == nil {
		cf := auth.Cloudflare{Secret: cfg.TurnstileSecret, SecretFunc: secrets.Secret, IsTest: config.IsTurnstileTestSecret}
		if u, err := url.Parse(cfg.PublicBaseURL); err == nil {
			cf.Hostname = u.Hostname() // a token solved on any other site is refused
		}
		if cf.Hostname == "" && cfg.Env != config.EnvDevelopment {
			slog.Warn("Sign in robot check cannot confirm the site: PUBLIC_BASE_URL has no address", "env", cfg.Env)
		}
		// A test secret saved in the Vault cannot switch the check off in production.
		cf.RefuseTests = cfg.Env == config.EnvProduction
		ts = cf
	}
	// Nil services (keys not set up) make the Vault and Integrations routes answer 503.
	var vaultSvc *vault.Service
	var intSvc *integrations.Service
	if cfg.VaultConfigured() {
		keys := crypto.Keys{Master: cfg.VaultMasterKey, Store: cfg.StoreSecretsKey}
		vaultSvc = vault.NewService(p.Pool, keys.Master, p.Now)
		intSvc = integrations.NewService(p.Pool, keys, secrets, p.Now)
		if p.TestTurnstileKey != "" {
			intSvc.WithTurnstileLike(integrations.TurnstileLike(p.TestTurnstileKey))
		}
		if p.TestRazorpayKey != "" {
			intSvc.WithRazorpayLike(integrations.RazorpayLike(p.TestRazorpayKey))
		}
		for k, t := range p.Testers {
			intSvc.WithTester(k, t)
		}
	}
	mediaBase := p.MediaBaseURL
	if mediaBase == "" {
		mediaBase = cfg.MediaPublicBaseURL
	}
	// Profile pictures live in the media bucket, so they show only when media storage is set up.
	avatarBase := ""
	if p.Media != nil {
		avatarBase = mediaBase
	}
	authSvc := auth.NewService(p.Pool, auth.Settings{
		PublicBaseURL: cfg.PublicBaseURL, SessionSecret: cfg.SessionSecret, TOTPKey: cfg.TOTPKey, Dev: cfg.IsDev(), AllowQA: cfg.Env == config.EnvDevelopment, DevSkip2FA: cfg.DevSkip2FA, LooseSignInLimits: cfg.LooseSignInLimits,
		MediaBaseURL: avatarBase,
	}, ts, p.Now)
	store := p.Store
	if store == nil {
		store, _ = outbox.NewClient(cfg.StoreInternalURL, cfg.InternalKeys, nil, p.Now) // missing settings leave the calls queued
	}
	dispatcher := outbox.NewDispatcher(p.Pool, store).WithAfterSent(indexnow.New(p.Pool, cfg.StorePublicURL, cfg.Env == config.EnvProduction).AfterSent)
	catalogSvc := catalog.NewService(p.Pool, mediaBase, p.Now).WithOutbox(dispatcher).WithTestOrders(cfg.Env != config.EnvProduction)
	// Barcode stickers (S17c) are drawn like the invoices, with the brand as the store shows it (NORAVÉ).
	// A batch's codes as a PDF or Markdown (every download comes three ways): the printed reports' table, the brand
	// from Brand and site.
	catalogSvc.WithListPrinter(func(ctx context.Context, format string, l catalog.ListFile) ([]byte, error) {
		brand, err := site.PublishedBrand(ctx, dbq.New(p.Pool))
		if err != nil {
			return nil, err
		}
		t := invoicepdf.Table{Brand: brand, Kicker: l.Kicker, Title: l.Title, MadeAt: time.Now(), MadeBy: l.By, Rows: l.Rows, Empty: l.Empty, Note: l.Note}
		for i, h := range l.Heads {
			t.Cols = append(t.Cols, invoicepdf.TableCol{Head: h, Share: 1, Right: i < len(l.Right) && l.Right[i]})
		}
		if format == "md" {
			return invoicepdf.TableMarkdown(t), nil
		}
		return invoicepdf.RenderTable(t)
	})
	catalogSvc.WithLabelPrinter(func(ctx context.Context, labels []catalog.SizeLabel, layout catalog.LabelLayout) ([]byte, error) {
		published, err := dbq.New(p.Pool).GetPublishedSite(ctx)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("read the brand name: %w", err)
		}
		out, err := invoicepdf.RenderSizeLabels(labels, layout, site.BrandName(published.Payload))
		var lp *invoicepdf.LabelProblem
		if errors.As(err, &lp) {
			return nil, &catalog.LabelDoesNotFit{Why: "For " + lp.Product + ", " + lp.What + "."}
		}
		return out, err
	})
	if p.Media != nil {
		catalogSvc.WithModels(p.Media)
		catalogSvc.WithCutouts(p.Media.FillCutout)
	}
	siteSvc := site.NewService(p.Pool, mediaBase, p.Now).WithOutbox(dispatcher).WithPreview(cfg.InternalKeys, cfg.StorePublicURL, cfg.PublicBaseURL)
	queue := outbox.NewQueue(p.Pool, dispatcher)
	// The Amazon check reads its four keys from the Vault on each use, so saving them in Integrations is all
	// it takes to connect.
	amazonSvc := amazon.NewService(p.Pool, p.Now)
	amazonIn, _ := integrations.Find(integrations.AmazonKey)
	amazonSvc.Creds = func(ctx context.Context) (amazon.Credentials, error) {
		vals, err := integrations.Values(ctx, p.Pool, cfg.VaultMasterKey, amazonIn)
		return integrations.AmazonCredentials(vals), err
	}
	if p.AmazonLister != nil {
		amazonSvc.NewLister = p.AmazonLister
	}
	if p.AmazonCreds != nil {
		amazonSvc.Creds = p.AmazonCreds
	}
	// Leads read the Google Places key from the Vault on each search, like the Amazon check.
	leadsSvc := leads.NewService(p.Pool, p.Now)
	leadsSvc.Scraper = leads.NewScraper()
	placesIn, _ := integrations.Find(integrations.GooglePlacesKey)
	leadsSvc.Key = func(ctx context.Context) (string, error) {
		vals, err := integrations.Values(ctx, p.Pool, cfg.VaultMasterKey, placesIn)
		return vals["api_key"], err
	}
	if p.LeadsSearcher != nil {
		leadsSvc.NewSearcher = p.LeadsSearcher
	}
	if p.LeadsKey != nil {
		leadsSvc.Key = p.LeadsKey
	}
	// Invoices: printed copies go to the private bucket beside the media; email reads the Resend settings from the
	// Vault on each send, so saving the key in Integrations switches it on.
	invoiceSvc := invoice.NewService(p.Pool, p.Now)
	switch {
	case p.InvoiceFiles != nil:
		invoiceSvc.WithFiles(p.InvoiceFiles, "test-private")
	case p.Media != nil:
		invoiceSvc.WithFiles(p.Media.Private())
	}
	// Email goes through Gmail when it is set up in Integrations, otherwise Resend, read on each send.
	invoiceMailer := func(ctx context.Context) (invoice.Mailer, error) {
		if p.InvoiceMailer != nil {
			return p.InvoiceMailer(ctx)
		}
		m, err := integrations.MailerNow(ctx, p.Pool, cfg.VaultMasterKey)
		return invoice.Mailer{Sender: m.Sender, From: m.From}, err
	}
	invoiceSvc.WithMailer(invoiceMailer)
	// The words of customer emails come from the published site, and the test email in the site editor goes out
	// through the same sender (so a test never uses the real one). Plain functions, so the sending packages never
	// import the site package.
	invoiceSvc.WithTemplate(func(ctx context.Context, kind string, vals map[string]string, info invoice.TemplateInfo) (string, string, string, error) {
		return siteSvc.CustomerEmail(ctx, kind, vals, info.Brand, info.ContactEmail)
	})
	siteSvc.WithMailer(func(ctx context.Context) (site.Mailer, error) {
		m, err := invoiceMailer(ctx)
		return site.Mailer{Sender: m.Sender, From: m.From}, err
	})
	// A code kept for one shopper is emailed to them in the published wording, the way invoices go.
	catalogSvc.WithCodeMailer(func(ctx context.Context, to string, vals map[string]string) error {
		m, err := invoiceMailer(ctx)
		if err != nil {
			return err
		}
		if m.Sender == nil {
			return errors.New("email is not set up in Integrations")
		}
		subject, html, text, err := siteSvc.ShopperEmail(ctx, "code_kept", vals)
		if err != nil {
			return err
		}
		_, err = m.Sender.Send(ctx, mail.Message{From: m.From, To: to, Subject: subject, HTML: html, Text: text})
		return err
	})
	teamSvc := team.NewService(p.Pool, cfg.PublicBaseURL, cfg.IsDev(), p.Now)
	teamSvc.WithPasswordReset(authSvc.SendResetFor, authSvc.SetPasswordFor)
	if p.Media != nil {
		// A member deleted for good takes their profile picture file with them.
		teamSvc.WithAvatarDrop(p.Media.DropAvatar)
	}
	// Forgot password links go out the same way as invoices and invites.
	authSvc.WithMailer(func(ctx context.Context) (auth.Mailer, error) {
		if p.AuthMailer != nil {
			return p.AuthMailer(ctx)
		}
		m, err := integrations.MailerNow(ctx, p.Pool, cfg.VaultMasterKey)
		return auth.Mailer{Sender: m.Sender, From: m.From}, err
	})
	// Invite links are emailed the same way as invoices.
	teamSvc.WithMailer(func(ctx context.Context) (team.Mailer, error) {
		if p.TeamMailer != nil {
			return p.TeamMailer(ctx)
		}
		m, err := integrations.MailerNow(ctx, p.Pool, cfg.VaultMasterKey)
		return team.Mailer{Sender: m.Sender, From: m.From}, err
	})
	chain := auth.NewChain(authSvc, cfg.SessionSecret, cfg.PublicBaseURL)
	deps.LongTimeout = media.LongTimeout
	deps.LongRoute = func(r *http.Request) bool {
		return media.IsLongRoute(r) || orders.IsLongRoute(r) || aiwrite.IsLongRoute(r) || mcp.IsLongRoute(r)
	}

	deps.V1Chain = append([]func(http.Handler) http.Handler{audit.Middleware}, chain.Middlewares()...)
	deps.RequireAuth = auth.RequireAuth
	deps.MountPublic = func(r chi.Router) {
		auth.PublicRoutes(r, authSvc)
		integrations.PublicRoutes(r, secrets, cfg.TurnstileSiteKey)
		// A member's private campaign calendar link (15e), read by Google Calendar without a session.
		campaigns.CalendarRoutes(r, campaigns.NewService(p.Pool, mediaBase, p.Now, nil, nil).WithCalendar(cfg.PublicBaseURL))
	}
	// Live updates (S12g): after any successful change, open Mission Control screens are told to reload that part.
	liveNotes := live.New(cfg.LiveNotifyURL, cfg.LiveSecret)
	// Mission Control by MCP (Phase 18): apps sign in with OAuth and their tools call the routes below as the person.
	mcpSrv := mcp.New(mcp.Options{
		Q: dbq.New(p.Pool), Issuer: cfg.PublicBaseURL, Env: cfg.Env, Version: p.Version, Now: p.Now,
		TitleRoom: aiWriter(p.Pool, cfg).TitleRoom, Fetch: p.MCPFetch, Upload: p.MCPUpload, Notify: liveNotes.Send,
	})
	deps.Mount = func(r chi.Router) {
		r.Use(liveNotes.After)
		stepUp := auth.RequireStepUp(authSvc.Now)
		auth.ProtectedRoutes(r, authSvc)
		mcpSrv.SessionRoutes(r, stepUp)
		vault.Routes(r, vaultSvc, stepUp)
		integrations.Routes(r, intSvc, stepUp)
		team.Routes(r, teamSvc, stepUp)
		audit.Routes(r, dbq.New(p.Pool), auth.Require(auth.PermAuditView))
		media.Routes(r, p.Media)
		catalog.Routes(r, catalogSvc)
		catalog.CodeBatchRoutes(r, catalogSvc, stepUp)
		catalog.BatchRoutes(r, catalogSvc, stepUp)
		catalog.BarcodeRoutes(r, catalogSvc, stepUp)
		site.Routes(r, siteSvc)
		// Blinking Dot (S10a1-4): each person's news, test orders counted everywhere but production.
		news.Routes(r, news.NewService(p.Pool, cfg.Env != config.EnvProduction, p.Now).WithScheduler(cfg.Env != config.EnvDevelopment).WithBackups(cfg.Env == config.EnvProduction), cfg.IsDev())
		outbox.Routes(r, queue)
		amazon.Routes(r, amazonSvc)
		leads.Routes(r, leadsSvc, stepUp)
		analytics.Routes(r, analytics.NewService(p.Pool, cfg.StoreSecretsKey, cfg.StorePublicURL, p.Now).WithMedia(mediaBase), stepUp)
		seller.Routes(r, seller.NewService(p.Pool, mediaBase, nil), stepUp)
		// Partners (Phase 9a): who shares the company's costs; expenses follow in 9b.
		partners.Routes(r, partners.NewService(p.Pool, p.Now), stepUp)
		// Bills (9c) live in the private bucket beside the media; without storage, adding one says so.
		expenseSvc := expenses.NewService(p.Pool, p.Now)
		if p.Media != nil {
			expenseSvc.WithFiles(p.Media.Private())
		}
		// Scan a bill (9e2): Groq reads the photo, with the same key as the AI writing button.
		if p.BillReader != nil {
			expenseSvc.WithReader(p.BillReader)
		} else {
			expenseSvc.WithReader(billReader(p.Pool, cfg))
		}
		expenses.Routes(r, expenseSvc, stepUp)
		// Vendors (Phase 11a): who NORAVÉ buys from or pays, picked on an expense.
		// BIS licence files (12d) live beside the bills.
		vendorSvc := vendors.NewService(p.Pool).WithClock(p.Now)
		if p.Media != nil {
			vendorSvc.WithFiles(p.Media.Private())
		}
		vendors.Routes(r, vendorSvc)
		costs.Routes(r, costs.NewService(p.Pool, p.Now))
		purchases.Routes(r, purchases.NewService(p.Pool, p.Now))
		// Tools (Phase 17d): makers that keep nothing, the QR code and the visiting card.
		tools.Routes(r, cfg.StorePublicURL, cfg.StoreProductionURL, p.Pool)
		// The team board (12e): every role reads it, every role but viewer adds and moves cards.
		board.Routes(r, board.NewService(p.Pool, p.Now))
		// Razorpay payouts (Phase 10): its record of money paid into the bank, read with the saved live keys.
		payouts.Routes(r, payoutsService(p))
		// Contribution margin (13b): money and costs rights both.
		marginSvc := margin.NewService(p.Pool, cfg.Env != config.EnvProduction, p.Now)
		margin.Routes(r, marginSvc)
		// Profit and loss (13c): the same rights, the download behind a fresh 2FA code.
		pnl.Routes(r, pnl.NewService(p.Pool, marginSvc, cfg.Env != config.EnvProduction, p.Now), auth.RequireStepUp(authSvc.Now))
		// The dashboard's overview (13d): each part for the roles that may see it.
		dashboard.Routes(r, dashboard.NewService(p.Pool, marginSvc, cfg.Env != config.EnvProduction, p.Now))
		// E-way bills (13e): the two limits (read with Seller details, saved by the owner) and an order's number.
		eway.Routes(r, eway.NewService(p.Pool, p.Now))
		invoice.Routes(r, invoiceSvc)
		returns.Routes(r, returns.NewService(p.Pool, p.Now), stepUp)
		delivery.Routes(r, delivery.NewService(p.Pool))
		people.Routes(r, people.NewService(p.Pool, p.Now), stepUp)
		ordersSvc := orders.NewService(p.Pool).WithInvoices(invoiceSvc).WithOutbox(dispatcher)
		// Shiprocket (Phase 5a): the API user from Integrations, the stand-in on a local run when SHIPROCKET_BASE is set.
		switch {
		case p.Shiprocket != nil:
			ordersSvc.WithShiprocket(p.Shiprocket, false)
		case cfg.VaultConfigured():
			ordersSvc.WithShiprocket(func(ctx context.Context) (*shiprocket.Client, error) {
				return integrations.ShiprocketNow(ctx, p.Pool, cfg.VaultMasterKey, cfg.DevShiprocketBase)
			}, cfg.Env == config.EnvProduction)
		}
		// Packing photos (13b-3b) go to the private bucket beside the printed invoices.
		if p.Media != nil {
			ordersSvc.WithFiles(p.Media.Private())
		}
		if store != nil {
			ordersSvc.WithStore(store.Post)
		}
		orders.Routes(r, ordersSvc, stepUp)
		// Reviews (Phase 8b): read from the store's tables, answered through the store's signed call.
		reviewsSvc := reviews.NewService(p.Pool)
		if store != nil {
			reviewsSvc.WithStore(store.Post)
		}
		reviews.Routes(r, reviewsSvc)
		// The search bar (Phase 1): every kind the person may see, close spellings included.
		search.Routes(r, search.NewService(p.Pool))
		aiwrite.BotRoutes(r, aiwrite.Bots{DB: p.Pool})
		words := aiWriter(p.Pool, cfg)
		if p.GroqURL != "" {
			words.Groq.URL, words.Groq.SpeechURL = p.GroqURL+"/chat/completions", p.GroqURL+"/audio/transcriptions"
		}
		aiwrite.TextRoutes(r, words)
		// A photo's description written from the photo (E8c), with the model that reads bills; without media storage it
		// says so, like the media routes.
		aiwrite.AltRoutes(r, p.Media, billReader(p.Pool, cfg))
		// New discount codes (owner, 9 Dec 2026): code ideas from what a code is for, said or typed.
		aiwrite.CodeRoutes(r, words)
		// A product's facts for the AI, refused once it can no longer be changed.
		editableProduct := func(ctx context.Context, id string) (aiwrite.Facts, error) {
			pr, err := catalogSvc.GetProduct(ctx, id)
			if err != nil {
				return aiwrite.Facts{}, err
			}
			if !pr.CanEdit {
				return aiwrite.Facts{}, &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_EDITABLE", Message: "This product can no longer be changed."}
			}
			return productFacts(pr), nil
		}
		// Piece ideas (U4): Wear it with picks from a product's words, and the pieces in a look's photo.
		aiwrite.PieceRoutes(r, aiwrite.PieceIdeas{
			Words: words, Eyes: billReader(p.Pool, cfg), Pictures: p.Media, Candidates: aiwrite.DBCandidates(p.Pool),
			Product: editableProduct,
			LookPhoto: func(ctx context.Context, id string) (string, error) {
				l, err := catalogSvc.Look(ctx, id)
				return l.AssetID, err
			},
		})
		aiwrite.SpeechRoutes(r, words)
		// Campaigns (Phase 15b): the Campaign image bot reads each piece as the SEO bots do.
		campaignSvc := campaigns.NewService(p.Pool, mediaBase, p.Now, words, func(ctx context.Context, id string) (aiwrite.Facts, error) {
			pr, err := catalogSvc.GetProduct(ctx, id)
			if err != nil {
				return aiwrite.Facts{}, err
			}
			return productFacts(pr), nil
		})
		// Campaign emails (15d) are shown, tested and handed over through the store; tests go out like invoices. The
		// store mails every shopper only on production, as its MARKETING_SEND says.
		var storePost campaigns.StorePost
		if store != nil {
			storePost = store.Post
		}
		campaignSvc.WithEmails(storePost, func(ctx context.Context) (site.Mailer, error) {
			m, err := invoiceMailer(ctx)
			return site.Mailer{Sender: m.Sender, From: m.From}, err
		}, cfg.Env == config.EnvProduction)
		campaignSvc.WithCalendar(cfg.PublicBaseURL)
		campaigns.Routes(r, campaignSvc, stepUp)
		// Testing a bot reads a product or collection as it is, editable or not: nothing is saved.
		aiwrite.BotTestRoutes(r, words, func(ctx context.Context, id string) (aiwrite.Facts, error) {
			pr, err := catalogSvc.GetProduct(ctx, id)
			if err != nil {
				return aiwrite.Facts{}, err
			}
			return productFacts(pr), nil
		}, func(ctx context.Context, id string) (aiwrite.Facts, error) {
			c, err := catalogSvc.GetCollection(ctx, id)
			if err != nil {
				return aiwrite.Facts{}, err
			}
			return collectionFacts(c), nil
		})
		models := aiwrite.Models{DB: p.Pool, Key: groqKey(p.Pool, cfg), Reader: billReader(p.Pool, cfg)}
		if p.GroqURL != "" {
			models.ListURL, models.Writer.URL, models.Reader.URL = p.GroqURL+"/models", p.GroqURL+"/chat/completions", p.GroqURL+"/chat/completions"
		}
		aiwrite.ModelRoutes(r, models)
		aiwrite.Routes(r, aiWriter(p.Pool, cfg), editableProduct, func(ctx context.Context, id string) (aiwrite.Facts, error) {
			c, err := catalogSvc.GetCollection(ctx, id)
			if err != nil {
				return aiwrite.Facts{}, err
			}
			if !c.CanEdit {
				return aiwrite.Facts{}, &httpapi.Problem{Status: http.StatusConflict, Code: "NOT_EDITABLE", Message: "This collection can no longer be changed."}
			}
			return collectionFacts(c), nil
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.Require(auth.PermSystemView))
			var runs *system.Runs
			if p.Pool != nil {
				// A scheduler starts the tick on staging and production only (Cloud Scheduler).
				runs = system.NewRuns(p.Pool, cfg.Env != config.EnvDevelopment, p.Now).WithMedia(cfg.MediaConfigured()).WithBackups(cfg.Env == config.EnvProduction)
			}
			system.Routes(r, system.Info{Version: p.Version, Env: cfg.Env, Started: p.Started, DB: p.Pinger, Runs: runs})
		})
	}
	inner := chi.NewRouter()
	inner.Route("/v1", deps.Mount)
	mcpSrv.SetInner(inner)
	deps.MountRoot = mcpSrv.PublicRoutes
	if p.Pool != nil {
		logging.Go(context.Background(), "announce MCP tools", func() { mcpSrv.Announce(context.Background()) })
	}
}
