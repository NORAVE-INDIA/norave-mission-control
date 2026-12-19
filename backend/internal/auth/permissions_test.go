package auth

import "testing"

func TestPermissionMatrix(t *testing.T) {
	all := []Permission{PermDashboardView, PermSystemView, PermTeamView, PermTeamManage, PermAuditView, PermMediaView, PermMediaManage,
		PermVaultView, PermVaultManage, PermVaultReveal, PermIntegrationsView, PermIntegrationsManage,
		PermCatalogView, PermCatalogManage, PermStockAdjust, PermPriceChange, PermBarcodesAssign, PermBarcodesReplace,
		PermContentView, PermContentEdit, PermPublishRun, PermPublishRestore, PermOutboxManage, PermAIManage, PermStoreDesign}
	want := map[string]map[Permission]bool{
		"owner": {PermDashboardView: true, PermSystemView: true, PermTeamView: true, PermTeamManage: true, PermAuditView: true,
			PermMediaView: true, PermMediaManage: true, PermVaultView: true, PermVaultManage: true, PermVaultReveal: true,
			PermIntegrationsView: true, PermIntegrationsManage: true,
			PermCatalogView: true, PermCatalogManage: true, PermStockAdjust: true, PermPriceChange: true, PermBarcodesAssign: true, PermBarcodesReplace: true,
			PermContentView: true, PermContentEdit: true, PermPublishRun: true, PermPublishRestore: true, PermOutboxManage: true, PermAIManage: true, PermStoreDesign: true},
		// Admins see the Integrations screen but never the Vault and cannot save keys.
		"admin": {PermDashboardView: true, PermSystemView: true, PermTeamView: true, PermTeamManage: true, PermAuditView: true,
			PermMediaView: true, PermMediaManage: true, PermIntegrationsView: true,
			PermCatalogView: true, PermCatalogManage: true, PermStockAdjust: true, PermPriceChange: true, PermBarcodesAssign: true, PermBarcodesReplace: true,
			PermContentView: true, PermContentEdit: true, PermPublishRun: true, PermPublishRestore: true, PermOutboxManage: true, PermAIManage: true, PermStoreDesign: true},
		// Only owners and admins change how AI services treat the store (Phase 2) and move the store design (Phase 19a).
		// Editors edit the catalog but never prices or stock, operations adjust stock but cannot edit products.
		// Editors publish but never restore a version, operations, finance and viewer only look.
		// Editors and operations give a barcode to a size with none (S17a); finance and viewer only read barcodes. Only owners
		// and admins change or retire one once set (Phase 1).
		"editor": {PermDashboardView: true, PermSystemView: true, PermMediaView: true, PermMediaManage: true, PermCatalogView: true, PermCatalogManage: true,
			PermContentView: true, PermContentEdit: true, PermPublishRun: true, PermBarcodesAssign: true},
		"operations": {PermDashboardView: true, PermSystemView: true, PermMediaView: true, PermCatalogView: true, PermStockAdjust: true, PermContentView: true, PermBarcodesAssign: true},
		"finance":    {PermDashboardView: true, PermSystemView: true, PermMediaView: true, PermCatalogView: true, PermContentView: true},
		"viewer":     {PermDashboardView: true, PermSystemView: true, PermMediaView: true, PermCatalogView: true, PermContentView: true},
	}
	for role, perms := range want {
		for _, p := range all {
			if got := Can(role, p); got != perms[p] {
				t.Errorf("Can(%s, %s) = %v, want %v", role, p, got, perms[p])
			}
		}
	}
}

func TestPermissionsDefaultDeny(t *testing.T) {
	for _, role := range []string{"", "root", "OWNER", "superadmin", "owner "} {
		for _, p := range []Permission{PermDashboardView, PermTeamManage, PermMediaView, PermMediaManage, Permission("made.up")} {
			if Can(role, p) {
				t.Errorf("unknown role %q must be denied %s", role, p)
			}
		}
	}
	if Can("owner", Permission("made.up")) {
		t.Error("an unknown permission must be denied even to an owner")
	}
	if got := PermissionsFor("nobody"); len(got) != 0 {
		t.Errorf("unknown role must have no permissions, got %v", got)
	}
	if got := PermissionsFor("viewer"); len(got) != 11 || got[0] != "dashboard.view" || got[2] != "media.view" || got[3] != "catalog.view" || got[4] != "content.view" || got[5] != "amazon.view" || got[6] != "analytics.view" || got[7] != "batches.view" || got[8] != "orders.view" || got[9] != "board.view" || got[10] != "campaigns.view" {
		t.Errorf("viewer permissions = %v", got)
	}
}

// Only owners open or close the store through a connected app; being a partner adds nothing.
func TestStoreModeOwnersOnly(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": false, "editor": false, "operations": false, "finance": false, "viewer": false} {
		if Allowed(role, true, PermStoreMode) != want {
			t.Errorf("%s (partner) opening or closing the store = %v, want %v", role, !want, want)
		}
	}
}

func TestValidRole(t *testing.T) {
	for _, r := range []string{"owner", "admin", "editor", "operations", "finance", "viewer"} {
		if !ValidRole(r) {
			t.Errorf("%s should be valid", r)
		}
	}
	for _, r := range []string{"", "Owner", "root"} {
		if ValidRole(r) {
			t.Errorf("%q should be invalid", r)
		}
	}
}

// Everyone can look at the Amazon check; only owners, admins and editors can run one.
func TestAmazonPermissions(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "editor": true, "operations": false, "finance": false, "viewer": false} {
		if !Can(role, PermAmazonView) {
			t.Errorf("%s must see the Amazon check", role)
		}
		if Can(role, PermAmazonCheck) != want {
			t.Errorf("%s running a check = %v, want %v", role, !want, want)
		}
	}
}

// Seller details and invoices: owners do everything; admins see and issue but never cancel or change the seller;
// finance sees, issues and cancels; everyone else is refused.
func TestInvoicePermissions(t *testing.T) {
	type row struct{ sellerView, sellerManage, view, issue, cancel bool }
	want := map[string]row{
		"owner":      {true, true, true, true, true},
		"admin":      {true, false, true, true, false},
		"finance":    {true, false, true, true, true},
		"editor":     {},
		"operations": {},
		"viewer":     {},
	}
	for role, w := range want {
		got := row{Can(role, PermSellerView), Can(role, PermSellerManage), Can(role, PermInvoicesView), Can(role, PermInvoicesIssue), Can(role, PermInvoicesCancel)}
		if got != w {
			t.Errorf("%s: got %+v, want %+v", role, got, w)
		}
	}
}

func TestAnalyticsPermissions(t *testing.T) {
	for _, role := range []string{RoleOwner, RoleAdmin, RoleEditor, RoleOperations, RoleFinance, RoleViewer} {
		if !Can(role, PermAnalyticsView) {
			t.Errorf("%s must see visits", role)
		}
		want := role == RoleOwner || role == RoleAdmin
		if Can(role, PermAnalyticsManage) != want {
			t.Errorf("%s manage = %v, want %v", role, !want, want)
		}
	}
}

func TestPeoplePermissions(t *testing.T) {
	want := map[string][2]bool{ // view, manage
		"owner": {true, true}, "admin": {true, true}, "operations": {true, false},
		"editor": {false, false}, "finance": {false, false}, "viewer": {false, false},
	}
	for role, w := range want {
		if Can(role, PermPeopleView) != w[0] || Can(role, PermPeopleManage) != w[1] {
			t.Errorf("%s: view %v manage %v", role, Can(role, PermPeopleView), Can(role, PermPeopleManage))
		}
	}
}

func TestCampaignPermissions(t *testing.T) {
	want := map[string][3]bool{ // view, edit, send
		"owner": {true, true, true}, "admin": {true, true, true}, "editor": {true, true, false},
		"operations": {true, false, false}, "finance": {false, false, false}, "viewer": {true, false, false},
	}
	for role, w := range want {
		if Can(role, PermCampaignsView) != w[0] || Can(role, PermCampaignsEdit) != w[1] || Can(role, PermCampaignsSend) != w[2] {
			t.Errorf("%s: view %v edit %v send %v", role, Can(role, PermCampaignsView), Can(role, PermCampaignsEdit), Can(role, PermCampaignsSend))
		}
	}
}

func TestReviewPermissions(t *testing.T) {
	// Reviews (Phase 8b): every role reads them; owners, admins and editors approve, hide and reply.
	want := map[string][2]bool{ // view, manage
		"owner": {true, true}, "admin": {true, true}, "editor": {true, true},
		"operations": {true, false}, "finance": {true, false}, "viewer": {true, false},
	}
	for role, w := range want {
		if Can(role, PermCatalogView) != w[0] || Can(role, PermReviewsManage) != w[1] {
			t.Errorf("%s: view %v manage %v", role, Can(role, PermCatalogView), Can(role, PermReviewsManage))
		}
	}
}

func TestBatchPermissions(t *testing.T) {
	want := map[string][2]bool{ // view, manage
		"owner": {true, true}, "admin": {true, true}, "operations": {true, false},
		"editor": {true, false}, "finance": {true, false}, "viewer": {true, false},
	}
	for role, w := range want {
		if Can(role, PermBatchesView) != w[0] || Can(role, PermBatchesManage) != w[1] {
			t.Errorf("%s: view %v manage %v", role, Can(role, PermBatchesView), Can(role, PermBatchesManage))
		}
	}
}

// Orders and payments (S9a): everyone sees the orders list; editors and viewers never see an address or phone;
// owners and admins cancel and refund and move the payments switch between the simulator and Razorpay's test
// mode; only owners turn on real payments.
func TestOrderAndPaymentPermissions(t *testing.T) {
	perms := []Permission{PermOrdersView, PermOrdersViewContact, PermOrdersRefund, PermPaymentsSwitch, PermPaymentsLive}
	want := map[string][5]bool{
		"owner":      {true, true, true, true, true},
		"admin":      {true, true, true, true, false},
		"finance":    {true, true, false, false, false},
		"operations": {true, true, false, false, false},
		"editor":     {true, false, false, false, false},
		"viewer":     {true, false, false, false, false},
	}
	for role, w := range want {
		for i, p := range perms {
			if Can(role, p) != w[i] {
				t.Errorf("Can(%s, %s) = %v, want %v", role, p, Can(role, p), w[i])
			}
		}
	}
}

// Delivery settings (S9c): everyone who sees orders sees them; only owners and admins change them.
func TestDeliveryPermissions(t *testing.T) {
	want := map[string]bool{"owner": true, "admin": true, "finance": false, "operations": false, "editor": false, "viewer": false}
	for role, w := range want {
		if Can(role, PermDeliveryManage) != w {
			t.Errorf("Can(%s, delivery.manage) = %v, want %v", role, Can(role, PermDeliveryManage), w)
		}
	}
}

// Pack, dispatch and delivered (S10a1-1): owners, admins and operations only.
func TestFulfilPermissions(t *testing.T) {
	want := map[string]bool{"owner": true, "admin": true, "operations": true, "finance": false, "editor": false, "viewer": false}
	for role, w := range want {
		if Can(role, PermOrdersFulfil) != w {
			t.Errorf("Can(%s, orders.fulfil) = %v, want %v", role, Can(role, PermOrdersFulfil), w)
		}
	}
}

// Money on the dashboard (S9a-4): owners, admins and finance see amounts.
func TestMoneyPermissions(t *testing.T) {
	want := map[string]bool{"owner": true, "admin": true, "finance": true, "operations": false, "editor": false, "viewer": false}
	for role, w := range want {
		if Can(role, PermMoneyView) != w {
			t.Errorf("Can(%s, money.view) = %v, want %v", role, Can(role, PermMoneyView), w)
		}
	}
}

// Orders export for the CA (S9a-4e): owners, admins and finance.
func TestOrdersExportPermissions(t *testing.T) {
	want := map[string]bool{"owner": true, "admin": true, "finance": true, "operations": false, "editor": false, "viewer": false}
	for role, w := range want {
		if Can(role, PermOrdersExport) != w {
			t.Errorf("Can(%s, orders.export) = %v, want %v", role, Can(role, PermOrdersExport), w)
		}
	}
}

func TestSupportPermissions(t *testing.T) {
	view := map[string]bool{"owner": true, "admin": true, "operations": true, "finance": true, "editor": false, "viewer": false}
	reply := map[string]bool{"owner": true, "admin": true, "operations": true, "finance": false, "editor": false, "viewer": false}
	for role := range view {
		if Can(role, PermSupportView) != view[role] || Can(role, PermSupportReply) != reply[role] {
			t.Errorf("%s: support.view %v (want %v), support.reply %v (want %v)", role, Can(role, PermSupportView), view[role], Can(role, PermSupportReply), reply[role])
		}
	}
}

// Phase 9: expenses for owners, admins and finance; partners for the owner only. Being a partner adds expenses to any
// role (it is their money) and nothing else; the menu and screens read the same rights.
func TestExpensePermissions(t *testing.T) {
	for role, want := range map[string][3]bool{
		"owner": {true, true, true}, "admin": {true, true, false}, "finance": {true, true, false},
		"editor": {false, false, false}, "operations": {false, false, false}, "viewer": {false, false, false},
	} {
		got := [3]bool{Can(role, PermExpensesView), Can(role, PermExpensesManage), Can(role, PermPartnersManage)}
		if got != want {
			t.Errorf("%s: expenses view, manage, partners = %v, want %v", role, got, want)
		}
		// As a partner every role sees and adds expenses, and never gains anything else.
		if !Allowed(role, true, PermExpensesView) || !Allowed(role, true, PermExpensesManage) {
			t.Errorf("%s partner cannot see or add expenses", role)
		}
		for _, other := range []Permission{PermPartnersManage, PermMoneyView, PermPriceChange, PermTeamManage} {
			if Allowed(role, true, other) != Can(role, other) {
				t.Errorf("being a partner changed %s's %s", role, other)
			}
		}
		perms := PermissionsOf(role, true)
		seen := map[string]int{}
		for _, p := range perms {
			seen[p]++
		}
		if seen["expenses.view"] != 1 || seen["expenses.manage"] != 1 {
			t.Errorf("%s partner's list names expenses %d and %d times, want once each", role, seen["expenses.view"], seen["expenses.manage"])
		}
	}
}

// Phase 11a: vendors are seen by money roles and operations, changed by money roles; a partner of any role sees them
// (to pick one on an expense) and never changes them.
func TestVendorPermissions(t *testing.T) {
	for role, want := range map[string][2]bool{
		"owner": {true, true}, "admin": {true, true}, "finance": {true, true},
		"operations": {true, false}, "editor": {false, false}, "viewer": {false, false},
	} {
		if got := [2]bool{Can(role, PermVendorsView), Can(role, PermVendorsManage)}; got != want {
			t.Errorf("%s: vendors view, manage = %v, want %v", role, got, want)
		}
		if !Allowed(role, true, PermVendorsView) || Allowed(role, true, PermVendorsManage) != want[1] {
			t.Errorf("%s partner: vendors view %v, manage %v", role, Allowed(role, true, PermVendorsView), Allowed(role, true, PermVendorsManage))
		}
	}
}

// Phase 11b: purchase costs are seen and set by money roles only; being a partner adds nothing. Everyone who plans a
// batch may write its cost, so a go ahead never drops a cost they cannot see.
func TestCostPermissions(t *testing.T) {
	for role, want := range map[string]bool{"owner": true, "admin": true, "finance": true, "operations": false, "editor": false, "viewer": false} {
		if Can(role, PermCostsView) != want || Can(role, PermCostsManage) != want || Allowed(role, true, PermCostsView) != want {
			t.Errorf("%s: costs view %v, manage %v, as a partner %v, want %v", role, Can(role, PermCostsView), Can(role, PermCostsManage), Allowed(role, true, PermCostsView), want)
		}
		if Can(role, PermBatchesManage) && !Can(role, PermCostsManage) {
			t.Errorf("%s plans batches but may not write their cost", role)
		}
	}
}

// Purchase orders (12a): operations see them (they deal with the makers) but only money roles make them; no partner
// right reaches them.
func TestPurchasePermissions(t *testing.T) {
	for role, want := range map[string][2]bool{"owner": {true, true}, "admin": {true, true}, "finance": {true, true},
		"operations": {true, false}, "editor": {false, false}, "viewer": {false, false}} {
		if Can(role, PermPurchasesView) != want[0] || Can(role, PermPurchasesManage) != want[1] || Allowed(role, true, PermPurchasesView) != want[0] {
			t.Errorf("%s: purchases view %v, manage %v, want %v", role, Can(role, PermPurchasesView), Can(role, PermPurchasesManage), want)
		}
		if Can(role, PermPurchasesManage) && !Can(role, PermCostsManage) {
			t.Errorf("%s makes purchase orders but may not write their prices", role)
		}
	}
}

// The team board (12e): every role reads it, every role but viewer adds and moves cards.
func TestBoardPermissions(t *testing.T) {
	for role, use := range map[string]bool{"owner": true, "admin": true, "finance": true, "operations": true, "editor": true, "viewer": false} {
		if !Can(role, PermBoardView) || Can(role, PermBoardUse) != use {
			t.Errorf("%s: board view %v, use %v, want use %v", role, Can(role, PermBoardView), Can(role, PermBoardUse), use)
		}
	}
}

// Every role that packs also sees contact details, so the papers that carry a shopper's words (a gift's card, U7) may
// be offered on orders.fulfil alone (the MCP paper_link); the route still checks both.
func TestPackersSeeContact(t *testing.T) {
	for role := range rolePermissions {
		if Can(role, PermOrdersFulfil) && !Can(role, PermOrdersViewContact) {
			t.Errorf("%s packs orders but may not see contact details", role)
		}
	}
}
