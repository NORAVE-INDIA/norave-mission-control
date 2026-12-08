package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() { jobs["campaign_people_link"] = campaignPeopleLinkJob }

// campaignPeopleLinkJob turns people a file brought onto a campaign who have since shopped with NORAVÉ into a link to
// them (15c), so a shopper forgotten on the store leaves every campaign. Safe to run twice.
func campaignPeopleLinkJob(ctx context.Context) error {
	_, pool, _, err := publishJobSetup("campaign-people-link", false)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	n, err := campaigns.LinkKnownPeople(ctx, dbq.New(pool), nil)
	if err != nil {
		return err
	}
	if n > 0 {
		slog.InfoContext(ctx, "Campaign people who now shop were linked", "rows", n)
	}
	return nil
}
