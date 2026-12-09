package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func init() {
	jobs["campaign_people_link"] = campaignPeopleLinkJob
	jobs["campaign_emails_due"] = campaignEmailsDueJob
	jobs["campaign_journeys"] = campaignJourneysJob
}

// campaignJourneysJob hands the store what each journey that is on owes (15f), and calls off reminders whose order was
// paid. One the store does not take is tried again next tick.
func campaignJourneysJob(ctx context.Context) error {
	_, pool, client, err := publishJobSetup("campaign-journeys", true)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return campaigns.RunJourneys(ctx, pool, client.Post)
}

// campaignEmailsDueJob hands the store every campaign email whose time has come, and every stop it has not heard
// about (15d), just before the store's send run. One the store does not take is tried again next tick.
func campaignEmailsDueJob(ctx context.Context) error {
	_, pool, client, err := publishJobSetup("campaign-emails-due", true)
	if err != nil {
		return err
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return campaigns.RunDue(ctx, pool, client.Post)
}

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
