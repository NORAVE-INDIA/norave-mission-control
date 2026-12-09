package mcp

import "strings"

// Shiprocket by API (Phase 5a): the address check before dispatch, and (5a2) booking.

var markAddressRightCard = orderCard(Card{
	Name: "mark_address_right", Title: "Say a flagged address is right",
	Does: "Marks a paid or packed order's address as right after the address check asked for a look. " +
		"It stops needing one until the address changes. The check looks for no courier, no house number, a very short address or a made up phone.",
	When:    "Read get_order first: address_check lists what looked wrong. Only once the shopper confirmed it, or it is plainly right; otherwise change_order_address.",
	Returns: "the address marked right.",
	Screen:  "Orders, open the order, Delivery, It is right.",
}, orderStep{path: "address-check/fine",
	ready: func(o orderHead) string {
		if o.AddressCheck == nil || o.AddressCheck.FineAt != nil {
			return o.Number + "'s address has nothing waiting on a look."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Mark the address of " + o.Number + " as right. The check found: " + strings.Join(o.AddressCheck.Problems, " ") +
			" It stops needing a look until the address changes."
	}}, nil)
