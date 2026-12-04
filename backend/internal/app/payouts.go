package app

import (
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/payouts"
)

// payoutsService reads Razorpay's saved live keys from Integrations on each sync. Tests point it at a fake Razorpay
// with fake keys through Params.PayoutsBaseURL and Params.PayoutsKeys.
func payoutsService(p Params) *payouts.Service {
	keys := p.PayoutsKeys
	if keys == nil {
		keys = payouts.VaultKeys(p.Pool, p.Config.VaultMasterKey)
	}
	s := payouts.NewService(p.Pool, keys, p.Now)
	s.BaseURL = p.PayoutsBaseURL
	return s
}
