package notifications

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	notificationdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/notification"
	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage"
)

type availableCaptureChannel struct {
	delivered []string
}

func (c *availableCaptureChannel) Send(_ context.Context, cp *notificationdomain.ContactPoint, _ *notificationdomain.Message) error {
	c.delivered = append(c.delivered, cp.ID+":"+cp.Config["to"])
	return nil
}

func (c *availableCaptureChannel) Available() bool { return true }

func TestOnCallScheduleCurrentShift(t *testing.T) {
	now := time.Now()
	schedule := &notificationdomain.OnCallSchedule{
		OrgID: "org-1", Name: "primary", Enabled: true,
		Shifts: []notificationdomain.OnCallShift{
			{UserID: "u1", UserEmail: "u1@example.com", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)},
			{UserID: "u2", UserEmail: "u2@example.com", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)},
		},
	}
	if err := schedule.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	shift := schedule.CurrentShift(now)
	if shift == nil || shift.UserID != "u1" {
		t.Fatalf("current shift = %+v, want u1", shift)
	}
	if next := schedule.CurrentShift(now.Add(90 * time.Minute)); next == nil || next.UserID != "u2" {
		t.Fatalf("next shift = %+v, want u2", next)
	}
}

func TestEscalationRunnerStartDueAndCancel(t *testing.T) {
	db, err := storage.Open(storage.DefaultConfig(filepath.Join(t.TempDir(), "oncall.db")))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	onCallRepo := storage.NewOnCallScheduleRepository(db.DB())
	policyRepo := storage.NewEscalationPolicyRepository(db.DB())
	runRepo := storage.NewEscalationRunRepository(db.DB())
	onCall := NewOnCallService(onCallRepo)

	now := time.Now()
	if err := onCallRepo.Save(ctx, &notificationdomain.OnCallSchedule{
		ID: "sched-1", OrgID: "org-1", Name: "primary", Enabled: true,
		Shifts: []notificationdomain.OnCallShift{
			{UserID: "u1", UserEmail: "oncall@example.com", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)},
		},
	}); err != nil {
		t.Fatalf("Save schedule: %v", err)
	}
	if err := policyRepo.Save(ctx, &notificationdomain.EscalationPolicy{
		ID: "esc-1", OrgID: "org-1", Name: "primary", Enabled: true,
		Steps: []notificationdomain.EscalationStep{
			{DelaySeconds: 0, ContactPointIDs: []string{"cp-1"}},
			{DelaySeconds: 60, ScheduleID: "sched-1"},
		},
	}); err != nil {
		t.Fatalf("Save policy: %v", err)
	}

	channel := &availableCaptureChannel{}
	dispatcher := NewDispatcher(&stubPointRepo{points: []*notificationdomain.ContactPoint{
		{ID: "cp-1", OrgID: "org-1", Channel: notificationdomain.ChannelTypeWebhook, Enabled: true},
	}}, nil, map[notificationdomain.ChannelType]notificationdomain.Channel{
		notificationdomain.ChannelTypeWebhook: channel,
		notificationdomain.ChannelTypeEmail:   channel,
	}, nil)

	runner := NewEscalationRunner(policyRepo, runRepo, onCall, dispatcher)
	msg := &notificationdomain.Message{Subject: "firing: CPU", Event: "firing"}
	if err := runner.Start(ctx, "org-1", "rule-1", "", "esc-1", msg, now); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(channel.delivered) != 1 || channel.delivered[0] != "cp-1:" {
		t.Fatalf("step 0 delivered = %v, want cp-1", channel.delivered)
	}

	if err := runner.RunDue(ctx, now.Add(30*time.Second)); err != nil {
		t.Fatalf("RunDue early: %v", err)
	}
	if len(channel.delivered) != 1 {
		t.Fatalf("step 1 ran early: %v", channel.delivered)
	}

	if err := runner.RunDue(ctx, now.Add(61*time.Second)); err != nil {
		t.Fatalf("RunDue: %v", err)
	}
	if len(channel.delivered) != 2 || channel.delivered[1] != "on-call-email:oncall@example.com" {
		t.Fatalf("step 1 delivered = %v, want the on-call email", channel.delivered)
	}

	// A second firing starts another chain; resolving cancels its pending step.
	if err := runner.Start(ctx, "org-1", "rule-1", "", "esc-1", msg, now); err != nil {
		t.Fatalf("Start again: %v", err)
	}
	if err := runner.Cancel(ctx, "org-1", "rule-1", ""); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if err := runner.RunDue(ctx, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("RunDue after cancel: %v", err)
	}
	if len(channel.delivered) != 3 {
		t.Fatalf("cancelled escalation delivered %v, want only the immediate step", channel.delivered)
	}
}
