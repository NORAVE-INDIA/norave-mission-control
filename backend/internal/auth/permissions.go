package auth

import "slices"

// Permission is one thing a role may do. Anything not listed is denied.
type Permission string

// Permissions that exist so far. Later steps add theirs here.
const (
	PermDashboardView Permission = "dashboard.view"
	PermSystemView    Permission = "system.view"
	PermTeamView      Permission = "team.view"
	PermTeamManage    Permission = "team.manage"
	PermAuditView     Permission = "audit.view"
	PermMediaView     Permission = "media.view"
	PermMediaManage   Permission = "media.manage"

	PermVaultView          Permission = "vault.view"
	PermVaultManage        Permission = "vault.manage"
	PermVaultReveal        Permission = "vault.reveal"
	PermIntegrationsView   Permission = "integrations.view"
	PermIntegrationsManage Permission = "integrations.manage"

	PermCatalogView   Permission = "catalog.view"
	PermCatalogManage Permission = "catalog.manage"
	PermStockAdjust   Permission = "stock.adjust"
	PermPriceChange   Permission = "price.change"
	// PermBarcodesAssign gives a barcode to a size that has none (S17a). Changing one once set is owners and admins only.
	PermBarcodesAssign Permission = "barcodes.assign"
	// PermBarcodesReplace changes or retires a size's barcode once set, with a fresh confirmation (Phase 1). Owners and admins.
	PermBarcodesReplace Permission = "barcodes.replace"

	// PermAIManage changes how AI services treat the store: the training crawler switch now, the AI bots later
	// (Phase 2). Owners and admins.
	PermAIManage Permission = "ai.manage"
	// PermStoreDesign moves the store design switch (Phase 19a): today's store, the new store for the team or for
	// everyone. Owners and admins.
	PermStoreDesign Permission = "store.design"

	PermContentView    Permission = "content.view"
	PermContentEdit    Permission = "content.edit"
	PermPublishRun     Permission = "publish.run"
	PermPublishRestore Permission = "publish.restore"
	PermOutboxManage   Permission = "outbox.manage"
	// PermStoreMode opens or closes the store through a connected app (MCP set_store_mode). Owners only (owner, 9 Dec 2026).
	PermStoreMode Permission = "store.mode"

	PermAmazonView  Permission = "amazon.view"
	PermAmazonCheck Permission = "amazon.check"

	PermLeadsView   Permission = "leads.view"
	PermLeadsManage Permission = "leads.manage"
	// Seller details on invoices: owners change them, admins and finance see them.
	PermSellerView   Permission = "seller.view"
	PermSellerManage Permission = "seller.manage"
	// GST invoices: owners, admins and finance see and issue them; only owners and finance cancel one.
	PermInvoicesView   Permission = "invoices.view"
	PermInvoicesIssue  Permission = "invoices.issue"
	PermInvoicesCancel Permission = "invoices.cancel"

	// Visits to the store: everyone sees them; owners and admins mark team devices.
	PermAnalyticsView   Permission = "analytics.view"
	PermAnalyticsManage Permission = "analytics.manage"

	// People who joined a Notify me list: owners, admins and operations look; owners and admins download a list,
	// mark it as told and remove a person.
	PermPeopleView   Permission = "people.view"
	PermPeopleManage Permission = "people.manage"

	// Pre-order batches: everyone sees them; owners and admins plan, open, extend, call off and receive one.
	PermBatchesView   Permission = "batches.view"
	PermBatchesManage Permission = "batches.manage"

	// Orders and payments (S9a): everyone sees the orders list; owners, admins, finance and operations also see the
	// address and phone; owners and admins cancel and refund and move the payments switch between the simulator
	// and Razorpay's test mode; only owners turn on real payments.
	PermOrdersView        Permission = "orders.view"
	PermOrdersViewContact Permission = "orders.view_contact"
	PermOrdersRefund      Permission = "orders.refund"
	PermPaymentsSwitch    Permission = "payments.switch"
	PermPaymentsLive      Permission = "payments.live"

	// Delivery settings (S9c): everyone who sees orders sees them; owners and admins change them.
	PermDeliveryManage Permission = "delivery.manage"
	// Pack, dispatch and delivered (S10a1-1): owners, admins and operations.
	PermOrdersFulfil Permission = "orders.fulfil"
	// Money on the dashboard (S9a-4): owners, admins and finance see amounts; everyone else sees counts.
	PermMoneyView Permission = "money.view"
	// Download orders as a spreadsheet for the CA (S9a-4e): owners, admins and finance, with a fresh 2FA code.
	PermOrdersExport Permission = "orders.export"
	// Complaints, Help with this order (S10a1-3): owners, admins, operations and finance read them; owners, admins and
	// operations reply, note and close. Editors and viewers see only the count on the dashboard.
	PermSupportView  Permission = "support.view"
	PermSupportReply Permission = "support.reply"
	// Expenses (Phase 9): owners, admins and finance, and every partner whatever their role (it is their money;
	// partnerPermissions). Partners (who they are, their shares): the owner only, with a fresh 2FA code.
	PermExpensesView   Permission = "expenses.view"
	PermExpensesManage Permission = "expenses.manage"
	PermPartnersManage Permission = "partners.manage"
	// Vendors (Phase 11a): seen by money roles, operations (they deal with makers) and every partner (to pick on an
	// expense); added and changed by owners, admins and finance.
	PermVendorsView   Permission = "vendors.view"
	PermVendorsManage Permission = "vendors.manage"
	// Purchase costs (Phase 11b): what a piece of each size and a whole batch cost to buy. Owners, admins and finance
	// only; partners with another role do not see them.
	PermCostsView   Permission = "costs.view"
	PermCostsManage Permission = "costs.manage"
	// Purchase orders (Phase 12a): owners, admins, finance and operations (who deal with the makers) see them;
	// owners, admins and finance make, order and cancel. Their amounts also need costs.view.
	PermPurchasesView   Permission = "purchases.view"
	PermPurchasesManage Permission = "purchases.manage"
	// The team board (Phase 12e): every role reads it; every role except viewer adds and moves cards (their own;
	// owners and admins any, checked in the service).
	PermBoardView Permission = "board.view"
	PermBoardUse  Permission = "board.use"
	// Campaigns (Phase 15b): owners, admins, editors, operations and viewers see them; owners, admins and editors
	// make and change them. Finance does not see them.
	PermCampaignsView Permission = "campaigns.view"
	PermCampaignsEdit Permission = "campaigns.edit"
	// Sending a campaign's emails to shoppers (15d): send now or at a time, call back and stop. Owners and admins.
	PermCampaignsSend Permission = "campaigns.send"
	// Reviews (Phase 8b): every role reads them (catalog.view); owners, admins and editors approve, hide and reply.
	PermReviewsManage Permission = "reviews.manage"
)

// partnerPermissions is what being a partner adds to any role (Phase 9): their own money, nothing else.
var partnerPermissions = []Permission{PermExpensesView, PermExpensesManage, PermVendorsView}

// Role names, as stored in admin.staff_users.role.
const (
	RoleOwner      = "owner"
	RoleAdmin      = "admin"
	RoleEditor     = "editor"
	RoleOperations = "operations"
	RoleFinance    = "finance"
	RoleViewer     = "viewer"
)

// allPermissions lists every permission in a stable order.
var allPermissions = []Permission{
	PermDashboardView, PermSystemView, PermTeamView, PermTeamManage, PermAuditView, PermMediaView, PermMediaManage,
	PermVaultView, PermVaultManage, PermVaultReveal, PermIntegrationsView, PermIntegrationsManage,
	PermCatalogView, PermCatalogManage, PermStockAdjust, PermPriceChange, PermBarcodesAssign, PermBarcodesReplace,
	PermContentView, PermContentEdit, PermPublishRun, PermPublishRestore, PermOutboxManage, PermAIManage, PermStoreDesign,
	PermAmazonView, PermAmazonCheck, PermLeadsView, PermLeadsManage, PermSellerView, PermSellerManage,
	PermInvoicesView, PermInvoicesIssue, PermInvoicesCancel,
	PermAnalyticsView, PermAnalyticsManage, PermPeopleView, PermPeopleManage, PermBatchesView, PermBatchesManage,
	PermOrdersView, PermOrdersViewContact, PermOrdersRefund, PermPaymentsSwitch, PermPaymentsLive, PermDeliveryManage, PermOrdersFulfil, PermMoneyView,
	PermOrdersExport, PermSupportView, PermSupportReply, PermExpensesView, PermExpensesManage, PermPartnersManage,
	PermVendorsView, PermVendorsManage, PermCostsView, PermCostsManage, PermPurchasesView, PermPurchasesManage,
	PermBoardView, PermBoardUse, PermCampaignsView, PermCampaignsEdit, PermCampaignsSend, PermStoreMode, PermReviewsManage,
}

// adminPermissions is everything except the Vault, changing integration keys and turning on real payments,
// which stay with owners.
// Admins may look at the Integrations screen.
var adminPermissions = []Permission{
	PermDashboardView, PermSystemView, PermTeamView, PermTeamManage, PermAuditView, PermMediaView, PermMediaManage,
	PermIntegrationsView, PermCatalogView, PermCatalogManage, PermStockAdjust, PermPriceChange, PermBarcodesAssign, PermBarcodesReplace,
	PermContentView, PermContentEdit, PermPublishRun, PermPublishRestore, PermOutboxManage, PermAIManage, PermStoreDesign,
	PermAmazonView, PermAmazonCheck, PermLeadsView, PermLeadsManage, PermSellerView, PermInvoicesView, PermInvoicesIssue,
	PermAnalyticsView, PermAnalyticsManage, PermPeopleView, PermPeopleManage, PermBatchesView, PermBatchesManage,
	PermOrdersView, PermOrdersViewContact, PermOrdersRefund, PermPaymentsSwitch, PermDeliveryManage, PermOrdersFulfil, PermMoneyView,
	PermOrdersExport, PermSupportView, PermSupportReply, PermExpensesView, PermExpensesManage, PermVendorsView, PermVendorsManage, PermCostsView, PermCostsManage,
	PermPurchasesView, PermPurchasesManage, PermBoardView, PermBoardUse, PermCampaignsView, PermCampaignsEdit, PermCampaignsSend,
	PermReviewsManage,
}

// staffPermissions is what every role has: the dashboard, system health and a look at the media library, the
// catalog, the site and the Amazon check.
var staffPermissions = []Permission{PermDashboardView, PermSystemView, PermMediaView, PermCatalogView, PermContentView, PermAmazonView, PermAnalyticsView,
	PermBatchesView, PermOrdersView, PermBoardView}

// editorPermissions adds managing media and the catalog to the staff basics, editing and publishing the
// site and the catalog, and running the Amazon check. Editors never change prices and never restore a version.
var editorPermissions = []Permission{PermDashboardView, PermSystemView, PermMediaView, PermMediaManage, PermCatalogView, PermCatalogManage, PermBarcodesAssign,
	PermContentView, PermContentEdit, PermPublishRun, PermAmazonView, PermAmazonCheck, PermAnalyticsView, PermBatchesView, PermOrdersView,
	PermBoardView, PermBoardUse, PermCampaignsView, PermCampaignsEdit, PermReviewsManage}

// operationsPermissions adds adjusting stock and giving barcodes (they handle the pieces) to the staff basics.
// Operations cannot edit products.
var operationsPermissions = []Permission{PermDashboardView, PermSystemView, PermMediaView, PermCatalogView, PermStockAdjust, PermBarcodesAssign, PermContentView, PermAmazonView,
	PermLeadsView, PermLeadsManage, PermAnalyticsView, PermPeopleView, PermBatchesView, PermOrdersView, PermOrdersViewContact, PermOrdersFulfil,
	PermSupportView, PermSupportReply, PermVendorsView, PermPurchasesView, PermBoardView, PermBoardUse, PermCampaignsView}

var rolePermissions = map[string][]Permission{
	RoleOwner:      allPermissions,
	RoleAdmin:      adminPermissions,
	RoleEditor:     editorPermissions,
	RoleOperations: operationsPermissions,
	RoleFinance: append(staffPermissions[:len(staffPermissions):len(staffPermissions)], PermSellerView, PermInvoicesView, PermInvoicesIssue, PermInvoicesCancel,
		PermOrdersViewContact, PermMoneyView, PermOrdersExport, PermSupportView, PermExpensesView, PermExpensesManage, PermVendorsView, PermVendorsManage,
		PermCostsView, PermCostsManage, PermPurchasesView, PermPurchasesManage, PermBoardUse),
	RoleViewer: append(staffPermissions[:len(staffPermissions):len(staffPermissions)], PermCampaignsView),
}

// Can reports whether role has permission p. Unknown roles and unknown
// permissions are denied.
func Can(role string, p Permission) bool {
	for _, have := range rolePermissions[role] {
		if have == p {
			return true
		}
	}
	return false
}

// Allowed reports whether a person may do p: their role allows it, or they are a partner and p is one of the rights
// being a partner gives (Phase 9). The one check used wherever permissions are read: routes, the session body (the
// menu and the screens), news and search.
func Allowed(role string, partner bool, p Permission) bool {
	return Can(role, p) || (partner && slices.Contains(partnerPermissions, p))
}

// PermissionsOf lists what a person may do, their role's rights and, for a partner, the rights being a partner gives.
func PermissionsOf(role string, partner bool) []string {
	out := PermissionsFor(role)
	if partner {
		for _, p := range partnerPermissions {
			if !Can(role, p) {
				out = append(out, string(p))
			}
		}
	}
	return out
}

// PermissionsFor lists what a role may do, as strings for the session body.
func PermissionsFor(role string) []string {
	have := rolePermissions[role]
	out := make([]string, 0, len(have))
	for _, p := range have {
		out = append(out, string(p))
	}
	return out
}

// ValidRole reports whether role is one of the six roles.
func ValidRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}
