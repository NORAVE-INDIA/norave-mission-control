// Package audit records who did what. Every write in Mission Control adds a
// row here inside the same transaction as the change, and the Audit log page
// reads them back.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/user"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// Actions recorded by sign in, sessions and team management.
const (
	ActionSignedIn                 = "auth.signed_in"
	ActionSignInFailed             = "auth.sign_in_failed"
	ActionSignedOut                = "auth.signed_out"
	ActionLocked                   = "auth.locked"
	ActionAddressLocked            = "auth.address_locked"
	ActionUnlocked                 = "auth.unlocked"
	ActionEnrolled                 = "auth.enrolled"
	ActionStepUp                   = "auth.step_up"
	ActionCodesRenewed             = "auth.recovery_codes_renewed"
	ActionTwoFactorReset           = "auth.2fa_reset"
	ActionLoginCodeOff             = "auth.login_code_off"
	ActionLoginCodeOn              = "auth.login_code_on"
	ActionPasskeyAdded             = "auth.passkey_added"   //nolint:gosec // an action name, not a secret
	ActionPasskeyRemoved           = "auth.passkey_removed" //nolint:gosec // an action name, not a secret
	ActionPasswordResetAsked       = "auth.password_reset_asked"
	ActionPasswordReset            = "auth.password_reset"
	ActionPasswordResetSent        = "team.password_reset_sent"
	ActionPasswordSet              = "team.password_set"
	ActionOrderCancelled           = "orders.cancelled_refunded"
	ActionOrderPacked              = "order.packed"
	ActionOrdersPackedTogether     = "orders.packed_together"
	ActionShiprocketFile           = "orders.shiprocket_file"
	ActionOrdersDispatchedTogether = "orders.dispatched_together"
	ActionHandoverPrinted          = "orders.handover_printed"
	ActionParcelRecorded           = "order.parcel_recorded"
	ActionAddressFine              = "order.address_fine"
	ActionOrderBooked              = "order.booked"
	ActionPickupAsked              = "order.pickup_asked"
	ActionBookingCancelled         = "order.booking_cancelled"
	ActionOrdersBookedTogether     = "orders.booked_together"
	ActionBoxPhotoAdded            = "order.box_photo_added"
	ActionParcelCameBack           = "order.came_back"
	ActionParcelSentAgain          = "order.sent_again"
	ActionParcelMarkWithdrawn      = "order.came_back_withdrawn"
	ActionOrderReturned            = "order.returned"
	ActionReturnRefunded           = "order.returned_refunded"
	ActionOrderShipped             = "order.shipped"
	ActionOrderDelivered           = "order.delivered"
	ActionTrackingCorrected        = "order.tracking_corrected"
	ActionPackedCancelled          = "order.packed_cancelled"
	ActionOrderHeld                = "order.held"
	ActionOrderReleased            = "order.released"
	ActionOrderNoted               = "order.noted"
	ActionAddressChanged           = "order.address_changed"
	ActionOrderAlertsChanged       = "account.order_alerts_changed"
	// ActionPinsChanged is a person pinning or unpinning pages in their own menu (Pinned pages).
	ActionPinsChanged       = "account.pins_changed"
	ActionVisitingCardSaved = "visiting_card.defaults_saved"
	ActionOrdersExported    = "orders.exported"
	ActionCancelRequestKept = "order.cancel_request_kept"
	ActionReturnApproved    = "order.return_approved"
	ActionReturnRefused     = "order.return_refused"
	// Phase 8b: a review approved (with or without its photos, or shown again), hidden for a reason, or its reply
	// written, changed or removed.
	ActionReviewApproved = "review.approved"
	ActionReviewHidden   = "review.hidden"
	ActionReviewReplied  = "review.replied"
	// 5b3: a return pickup booked (with Shiprocket, or typed when booked by hand) and asked for again.
	ActionReturnPickupBooked = "order.return_pickup_booked"
	ActionReturnPickupAsked  = "order.return_pickup_asked"
	// 5b4: a returned piece checked in, fine (back in stock) or not.
	ActionReturnPieceChecked = "order.return_piece_checked"
	// 5b5: a return settled, its pieces refunded, sent in another size or sent back.
	ActionReturnSettled    = "order.return_settled"
	ActionPasswordChanged  = "auth.password_changed"
	ActionSessionRevoked   = "session.revoked"
	ActionAvatarChanged    = "account.avatar_changed"
	ActionAvatarRemoved    = "account.avatar_removed"
	ActionInvited          = "team.invited"
	ActionInviteRenewed    = "team.invite_renewed"
	ActionInviteEmailed    = "team.invite_emailed"
	ActionRoleChanged      = "team.role_changed"
	ActionDisabled         = "team.disabled"
	ActionEnabled          = "team.enabled"
	ActionDeleted          = "team.deleted"
	ActionMediaUploaded    = "media.uploaded"
	ActionMediaUpdated     = "media.updated"
	ActionMediaDeleted     = "media.deleted"
	ActionMediaRestored    = "media.restored"
	ActionVaultCreated     = "vault.created"
	ActionVaultUpdated     = "vault.updated"
	ActionVaultDeleted     = "vault.deleted"
	ActionVaultRevealed    = "vault.revealed"
	ActionIntegrationSaved = "integration.saved"
	ActionAIBotChanged     = "ai_bot.changed"
	// ActionAIModelChanged is the model an AI job uses being chosen or put back to its default (Phase D, Da).
	ActionAIModelChanged    = "ai_model.changed"
	ActionIntegrationTested = "integration.tested"
	// ActionPaymentsSwitched is the payments switch moving between the simulator, Razorpay test and live.
	ActionPaymentsSwitched = "payments.switched"
	// ActionMediaUploadDiscarded is an unfinished upload its owner removed.
	ActionMediaUploadDiscarded = "media.upload_discarded"
)

// Actions recorded by catalog editing.
const (
	ActionProductCreated       = "product.created"
	ActionProductUpdated       = "product.updated"
	ActionProductImagesUpdated = "product.images_updated"
	// ActionProductLookbookUpdated covers the switch and the looks of the runway lookbook.
	ActionProductLookbookUpdated = "product.lookbook_updated"
	ActionProductDeleted         = "product.deleted"
	ActionProductRestored        = "product.restored"
	ActionProductDuplicated      = "product.duplicated"
	ActionVariantGenerated       = "variant.generated"
	ActionVariantUpdated         = "variant.updated"
	ActionVariantOrderUpdated    = "variant.order_updated"
	ActionPriceSet               = "price.set"
	ActionPriceSaleEnded         = "price.sale_ended"
	ActionPriceCancelled         = "price.cancelled"
	ActionStockAdjusted          = "stock.adjusted"
	ActionCollectionCreated      = "collection.created"
	ActionCollectionUpdated      = "collection.updated"
	ActionCollectionDeleted      = "collection.deleted"
	ActionCollectionRestored     = "collection.restored"
	ActionCollectionReordered    = "collection.reordered"
	ActionCollectionProducts     = "collection.products_updated"
	ActionSubBrandCreated        = "subbrand.created"
	ActionSubBrandUpdated        = "subbrand.updated"
	ActionSubBrandDeleted        = "subbrand.deleted"
	// The trending rail on the home page.
	ActionTrendingStarred         = "trending.starred"
	ActionTrendingUnstarred       = "trending.unstarred"
	ActionTrendingReordered       = "trending.reordered"
	ActionTrendingRailSaved       = "trending.rail_saved"
	ActionTrendingPicturesSaved   = "trending.pictures_saved"
	ActionClothingRailAdded       = "clothing_rail.added"
	ActionClothingRailRemoved     = "clothing_rail.removed"
	ActionClothingRailReordered   = "clothing_rail.reordered"
	ActionClothingRailModelSaved  = "clothing_rail.model_saved"
	ActionClothingRailShowChanged = "clothing_rail.show_changed"
	// Looks: a photo tagged with products by pins.
	ActionLookCreated   = "look.created"
	ActionLookUpdated   = "look.updated"
	ActionLookReordered = "look.reordered"
	ActionLookPins      = "look.pins_updated"
	ActionLookShots     = "look.shots_updated"
	ActionLookDeleted   = "look.deleted"
	// Size charts (Phase 4): live when saved, shared by many products.
	ActionSizeChartCreated = "size_chart.created"
	ActionSizeChartUpdated = "size_chart.updated"
	ActionSizeChartDeleted = "size_chart.deleted"
	// Redeem codes (Phase 7): live when saved, never deleted, only switched off.
	ActionDiscountCodeCreated  = "discount_code.created"
	ActionDiscountCodeUpdated  = "discount_code.updated"
	ActionDiscountCodeSwitched = "discount_code.switched"
	// ActionDiscountCodeEmailed is the shopper a code was kept for told of it by email, their address masked.
	ActionDiscountCodeEmailed = "discount_code.emailed"
	// ActionDiscountBatchDownloaded is a batch's codes downloaded (7e2): they are money, so who took them is kept.
	ActionDiscountBatchDownloaded = "discount_code.batch_downloaded"
	// Share links (Phase 17a): made, saved and switched; never deleted, and their key is never written here.
	ActionShareLinkCreated  = "share_link.created"
	ActionShareLinkSaved    = "share_link.saved"
	ActionShareLinkSwitched = "share_link.switched"
	// Campaigns (Phase 15b): made, changed and deleted; the image prompt written by the bot or by hand.
	ActionCampaignCreated       = "campaign.created"
	ActionCampaignUpdated       = "campaign.updated"
	ActionCampaignDeleted       = "campaign.deleted"
	ActionCampaignPromptWritten = "campaign.prompt_written"
	ActionCampaignPromptEdited  = "campaign.prompt_edited"
	ActionCampaignPeopleAdded   = "campaign.people_added"
	ActionCampaignPeopleRemoved = "campaign.people_removed"
	// A campaign's emails (15d): a draft saved or deleted, sent now or at a time, called back, stopped, a test sent to
	// oneself, and the people downloaded for WhatsApp. Counts only, never an address.
	ActionCampaignEmailSaved      = "campaign.email_saved"
	ActionCampaignEmailDeleted    = "campaign.email_deleted"
	ActionCampaignEmailScheduled  = "campaign.email_scheduled"
	ActionCampaignEmailCalledBack = "campaign.email_called_back"
	ActionCampaignEmailStopped    = "campaign.email_stopped"
	ActionCampaignEmailTestSent   = "campaign.email_test_sent"
	ActionCampaignPeopleExported  = "campaign.people_exported"
	// The campaign calendar (15e): a member made (or made again) or turned off their private calendar link.
	ActionCampaignCalendarLinkMade    = "campaign.calendar_link_made"
	ActionCampaignCalendarLinkRemoved = "campaign.calendar_link_removed"
	// Journeys (15f): switched on or off, their words and wait saved.
	ActionCampaignJourneySwitched = "campaign.journey_switched"
	ActionCampaignJourneySaved    = "campaign.journey_saved"
)

// ActionBarcodeGiven is a size getting its barcode: typed, scanned or made in-house (S17a).
const ActionBarcodeGiven = "barcode.given"

// ActionBarcodeReplaced is a size's code replaced by a new one, and ActionBarcodeRetired one taken away, each with a
// fresh confirmation and a reason (Phase 1).
const (
	ActionBarcodeReplaced = "barcode.replaced"
	ActionBarcodeRetired  = "barcode.retired"
)

// ActionLabelsPrinted is a print of one size's barcode stickers, with how many (S17c).
const ActionLabelsPrinted = "labels.printed"

// Actions recorded by publishing.
const (
	ActionProductPublished         = "product.published"
	ActionProductUnpublished       = "product.unpublished"
	ActionProductArchived          = "product.archived"
	ActionProductUnarchived        = "product.unarchived"
	ActionProductVersionRestored   = "product.restored"
	ActionProductChangesDiscarded  = "product.changes_discarded"
	ActionCollectionPublished      = "collection.published"
	ActionCollectionUnpublished    = "collection.unpublished"
	ActionCollectionArchived       = "collection.archived"
	ActionCollectionUnarchived     = "collection.unarchived"
	ActionCollectionVersionRestore = "collection.restored"
	ActionCollectionDiscarded      = "collection.changes_discarded"
	ActionSiteDraftSaved           = "site.draft_saved"
	ActionSiteDraftDiscarded       = "site.draft_discarded"
	ActionSitePublished            = "site.published"
	ActionSiteRestored             = "site.restored"
	ActionSitePreviewLinkCreated   = "site.preview_link_created"
	ActionSiteEmailTestSent        = "site.email_test_sent"
	ActionPriceApplied             = "price.applied"
	ActionOutboxRetried            = "outbox.retried"
	ActionOutboxDismissed          = "outbox.dismissed"
	ActionGSTReturnDownloaded      = "gst_return.downloaded"
	ActionAmazonChecked            = "amazon.checked"
	ActionVariantAmazonSKU         = "variant.amazon_sku_set"
	// Leads: shops and makers for sourcing.
	ActionLeadsSaved  = "leads.saved"
	ActionLeadUpdated = "lead.updated"
	ActionLeadDeleted = "lead.deleted"
	ActionLeadsExport = "leads.exported"
	// Seller details on invoices.
	ActionSellerSaved = "seller.saved"
	// ActionPartnersSet is the owner choosing the partners and their shares (Phase 9a).
	ActionPartnersSet = "partners.set"
	// Expenses (Phase 9b): added, changed, and deleted with a reason (never removed).
	ActionExpenseAdded   = "expense.added"
	ActionExpenseEdited  = "expense.edited"
	ActionExpenseDeleted = "expense.deleted"
	// ActionExpenseCredit is an expense's input credit marked by hand (11d): seen in GSTR-2B, blocked, or the mark taken off.
	ActionExpenseCredit = "expense.credit"
	// ActionExpensesExported is a month of expenses downloaded as a file (9e3).
	ActionExpensesExported = "expenses.exported"
	// ActionPnlExported is a financial year of profit and loss downloaded as a file (13c).
	ActionPnlExported = "pnl.exported"
	// ActionEwayLimits is the e-way bill limits changed (13e); ActionOrderEway an order's e-way bill number typed.
	ActionEwayLimits = "eway.limits_saved"
	ActionOrderEway  = "order.eway_set"
	// Settling up between partners (Phase 9d).
	ActionSettlementRecorded = "settlement.recorded"
	ActionSettlementDeleted  = "settlement.deleted"
	// Vendors (Phase 11a): added (by hand or from a lead) and changed; never removed.
	ActionVendorAdded   = "vendor.added"
	ActionVendorChanged = "vendor.changed"
	// Cards on the team board (12e): added, changed, moved between To do, Doing and Done, removed.
	ActionCardAdded   = "board_card.added"
	ActionCardChanged = "board_card.changed"
	ActionCardMoved   = "board_card.moved"
	ActionCardRemoved = "board_card.removed"
	// BIS licences on a vendor (12d): added, changed and removed (a removed one stays in the record).
	ActionLicenceAdded   = "vendor_licence.added"
	ActionLicenceChanged = "vendor_licence.changed"
	ActionLicenceRemoved = "vendor_licence.removed"
	// ActionCostSet is a purchase cost set for one or more sizes of a product (Phase 11b).
	ActionCostSet = "cost.set"
	// Purchase orders (Phase 12a): made, changed while a draft, ordered from the maker, cancelled.
	ActionPurchaseAdded     = "purchase_order.added"
	ActionPurchaseChanged   = "purchase_order.changed"
	ActionPurchaseOrdered   = "purchase_order.ordered"
	ActionPurchaseCancelled = "purchase_order.cancelled"
	// Pieces received on an order (12b1), and an order closed short with a reason.
	ActionPurchaseReceived = "purchase_order.received"
	ActionPurchaseClosed   = "purchase_order.closed_short"
	// Recurring costs (Phase 11c): added, changed, paused, resumed and ended by a person, or paused by itself.
	ActionRecurringAdded   = "recurring.added"
	ActionRecurringChanged = "recurring.changed"
	ActionRecurringPaused  = "recurring.paused"
	ActionRecurringResumed = "recurring.resumed"
	ActionRecurringEnded   = "recurring.ended"
	// Razorpay payouts (Phase 10): a row that needed a look, looked at.
	ActionPayoutRowReviewed = "payout.row_reviewed"
	ActionDeliverySaved     = "delivery.saved"
	ActionSignatureAdded    = "seller.signature_added"
	// GST invoices.
	ActionInvoiceDraftSaved       = "invoice.draft_saved"
	ActionInvoiceIssued           = "invoice.issued"
	ActionInvoiceCancelled        = "invoice.cancelled"
	ActionCreditNoteIssued        = "invoice.credit_note_issued"
	ActionCreditNoteDownloaded    = "invoice.credit_note_downloaded"
	ActionInvoiceDiscarded        = "invoice.discarded"
	ActionInvoiceDownloaded       = "invoice.downloaded"
	ActionInvoicesPrintedTogether = "invoices.printed_together"
	ActionInvoiceEmailed          = "invoice.emailed"
)

// Actions recorded by pre-order batches (S8c).
const (
	ActionBatchCreated    = "batch.created"
	ActionBatchUpdated    = "batch.updated"
	ActionBatchOpened     = "batch.opened"
	ActionBatchClosed     = "batch.closed"
	ActionBatchWentAhead  = "batch.went_ahead"
	ActionBatchExtended   = "batch.extended"
	ActionBatchCalledOff  = "batch.called_off"
	ActionBatchArrived    = "batch.arrived"
	ActionBatchDispatched = "batch.dispatched"
)

// Actions recorded by the team device link of the visit counter.
const (
	ActionTeamLinkMade   = "analytics.team_link_made"
	ActionTeamKeyCreated = "analytics.team_key_created"
	ActionTeamKeyChanged = "analytics.team_key_changed"
)

// UnknownVisitor labels a failed sign in where nobody was identified.
const UnknownVisitor = "unknown visitor"

// Entity names used in the log.
const (
	EntitySession     = "session"
	EntityStaffUser   = "staff_user"
	EntityMedia       = "media_asset"
	EntityVaultItem   = "vault_item"
	EntityIntegration = "integration"
	EntityProduct     = "product"
	EntityVariant     = "variant"
	EntityPrice       = "price"
	EntityCollection  = "collection"
	EntitySubBrand    = "sub_brand"
	EntitySite        = "site"
	EntityOutbox      = "outbox"
	EntityGSTReturn   = "gst_return"
	EntityAmazonCheck = "amazon_check"
	EntityLead        = "lead"
	EntityTrending    = "trending"
	EntityLook        = "look"
	EntitySeller      = "seller"
	EntityPartners    = "partners"
	EntityExpense     = "expense"
	EntityRecurring   = "recurring_cost"
	EntitySettlement  = "settlement"
	EntityVendor      = "vendor"
	EntityPurchase    = "purchase_order"
	EntityBoardCard   = "board_card"
	EntityRazorpayRow = "razorpay_row"
	EntityDelivery    = "delivery"
	EntityInvoice     = "invoice"
	EntityAnalytics   = "analytics"
	EntityBatch       = "batch"
	EntityAIBot       = "ai_bot"
	EntityAIModel     = "ai_model"
	EntitySizeChart   = "size_chart"
	EntityDiscount    = "discount_code"
	EntityShareLink   = "share_link"
	EntityCampaign    = "campaign"
	EntityJourney     = "journey"
)

// EntityVisitingCard identifies the team's shared print defaults in the audit log.
const EntityVisitingCard = "visiting_card"

// Entry is one thing that happened.
type Entry struct {
	ActorID    string // staff id, empty for the command line or a visitor
	ActorLabel string // the person's full name, or command line (<os user>)
	Action     string
	Entity     string
	EntityID   string
	Before     any // nil when there is nothing to show
	After      any
}

// Recorder is the part of dbq.Queries Record writes through. Pass queries
// bound to the transaction that makes the change.
type Recorder interface {
	InsertAuditLog(ctx context.Context, arg dbq.InsertAuditLogParams) error
}

type ctxKey struct{}

// WithIP stores the caller's address on the context for Record to pick up.
func WithIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ctxKey{}, ip)
}

type viaKey struct{}

// WithVia names the app a change came through (an MCP connection such as "Claude Code"), so every audit row written
// for that call says so. The screens leave it empty.
func WithVia(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, viaKey{}, app)
}

// ViaFrom is the app a change came through, or "" for the screens.
func ViaFrom(ctx context.Context) string {
	app, _ := ctx.Value(viaKey{}).(string)
	return app
}

// ipFrom returns the address on ctx, or "" (stored as NULL) when there is none
// or it is not an IP address, so the audit insert can never fail on it.
func ipFrom(ctx context.Context) string {
	raw, _ := ctx.Value(ctxKey{}).(string)
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return ""
	}
	return addr.WithZone("").Unmap().String()
}

// CommandLineActor labels changes made from cmd/admin.
func CommandLineActor() string {
	name := "unknown"
	if u, err := user.Current(); err == nil && u.Username != "" {
		name = u.Username
	} else if env := os.Getenv("USER"); env != "" {
		name = env
	}
	return "command line (" + name + ")"
}

// Record writes one audit row. The address and request id come from ctx.
// It refuses an entry that carries something secret-looking, because the log
// must never hold passwords, hashes, codes, tokens or keys.
func Record(ctx context.Context, q Recorder, e Entry) error {
	if e.ActorLabel == "" || e.Action == "" || e.Entity == "" {
		return errors.New("audit entry needs an actor label, an action and an entity")
	}
	before, err := marshal(e.Before)
	if err != nil {
		return err
	}
	after, err := marshal(e.After)
	if err != nil {
		return err
	}
	p := dbq.InsertAuditLogParams{
		ActorLabel: cleanText(e.ActorLabel), Action: e.Action, Entity: e.Entity, EntityID: cleanText(e.EntityID),
		Before: before, After: after, Ip: ipFrom(ctx), RequestID: logging.RequestID(ctx), Via: cleanText(ViaFrom(ctx)),
	}
	if e.ActorID != "" {
		id := e.ActorID
		p.ActorID = &id
	}
	if err := q.InsertAuditLog(ctx, p); err != nil {
		return fmt.Errorf("write audit row %s: %w", e.Action, err)
	}
	return nil
}

// cleanText makes s safe for a text column: invalid UTF-8 and NUL are dropped.
func cleanText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("audit details: %w", err)
	}
	var tree any
	if err := json.Unmarshal(b, &tree); err != nil {
		return nil, fmt.Errorf("audit details: %w", err)
	}
	if key := secretKey(tree); key != "" {
		return nil, fmt.Errorf("audit details must not hold a secret (field %q)", key)
	}
	// Postgres jsonb refuses a NUL character, so none may reach the insert.
	clean, err := json.Marshal(stripNUL(tree))
	if err != nil {
		return nil, fmt.Errorf("audit details: %w", err)
	}
	return clean, nil
}

// stripNUL removes NUL characters from every string in a decoded JSON tree.
func stripNUL(v any) any {
	switch t := v.(type) {
	case string:
		return strings.ReplaceAll(t, "\x00", "")
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, child := range t {
			out[strings.ReplaceAll(k, "\x00", "")] = stripNUL(child)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = stripNUL(child)
		}
		return out
	}
	return v
}

// secretKey returns the first field name that looks like a secret, or "".
func secretKey(v any) string {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if looksSecret(k) {
				return k
			}
			if bad := secretKey(child); bad != "" {
				return bad
			}
		}
	case []any:
		for _, child := range t {
			if bad := secretKey(child); bad != "" {
				return bad
			}
		}
	}
	return ""
}

func looksSecret(key string) bool {
	k := strings.ToLower(key)
	switch k {
	case "code", "recovery_code", "otp":
		return true
	}
	for _, part := range []string{"password", "hash", "secret", "token"} {
		if strings.Contains(k, part) {
			return true
		}
	}
	return false
}
