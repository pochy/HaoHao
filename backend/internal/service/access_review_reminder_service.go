package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	accessReviewReminderPendingHighPriority = "pending_high_priority"
	accessReviewReminderDecisionFollowup    = "decision_followup"
	accessReviewReminderAttestationDue      = "attestation_due"

	defaultAccessReviewReminderStaleDays           = int32(90)
	defaultAccessReviewReminderItemLimit           = int32(1000)
	defaultAccessReviewReminderAttestationInterval = 30 * 24 * time.Hour
)

type AccessReviewReminderRunInput struct {
	StaleDays           int32
	ItemLimit           int32
	AttestationInterval time.Duration
}

type AccessReviewReminderRunSummary struct {
	Tenants      int
	Candidates   int
	Created      int
	Sent         int
	Skipped      int
	Failed       int
	NoRecipients int
}

type AccessReviewReminderService struct {
	pool          *pgxpool.Pool
	queries       *db.Queries
	effective     *EffectivePermissionService
	notifications *NotificationService
	now           func() time.Time
}

func NewAccessReviewReminderService(pool *pgxpool.Pool, queries *db.Queries, effective *EffectivePermissionService, notifications *NotificationService) *AccessReviewReminderService {
	return &AccessReviewReminderService{
		pool:          pool,
		queries:       queries,
		effective:     effective,
		notifications: notifications,
		now:           time.Now,
	}
}

func (s *AccessReviewReminderService) RunDueAccessReviewReminders(ctx context.Context, input AccessReviewReminderRunInput) (AccessReviewReminderRunSummary, error) {
	if s == nil || s.pool == nil || s.queries == nil || s.effective == nil || s.notifications == nil {
		return AccessReviewReminderRunSummary{}, fmt.Errorf("access review reminder service is not configured")
	}
	input = normalizeAccessReviewReminderRunInput(input)
	now := s.now().UTC()
	tenants, err := s.queries.ListActiveTenantsForAccessReviewReminders(ctx)
	if err != nil {
		return AccessReviewReminderRunSummary{}, fmt.Errorf("list active tenants: %w", err)
	}
	summary := AccessReviewReminderRunSummary{Tenants: len(tenants)}
	for _, tenant := range tenants {
		recipients, err := s.queries.ListTenantAdminRecipientsForAccessReviewReminder(ctx, tenant.ID)
		if err != nil {
			return summary, fmt.Errorf("list access review recipients for tenant %s: %w", tenant.Slug, err)
		}
		if len(recipients) == 0 {
			summary.NoRecipients++
			continue
		}
		report, err := s.effective.AccessReviewReport(ctx, tenant.Slug, AccessReviewReportFilter{
			Focus:         "all",
			IncludeSystem: false,
			StaleDays:     input.StaleDays,
			Limit:         input.ItemLimit,
		})
		if err != nil {
			return summary, fmt.Errorf("build access review report for tenant %s: %w", tenant.Slug, err)
		}
		candidates, err := s.accessReviewReminderCandidates(ctx, tenant.ID, report, input, now)
		if err != nil {
			return summary, fmt.Errorf("build access review reminder candidates for tenant %s: %w", tenant.Slug, err)
		}
		summary.Candidates += len(candidates)
		for _, recipient := range recipients {
			for _, candidate := range candidates {
				created, sent, err := s.createAccessReviewReminder(ctx, tenant, recipient, candidate, now)
				if err != nil {
					summary.Failed++
					continue
				}
				if !created {
					summary.Skipped++
					continue
				}
				if sent {
					summary.Sent++
				}
				summary.Created++
			}
		}
	}
	return summary, nil
}

func normalizeAccessReviewReminderRunInput(input AccessReviewReminderRunInput) AccessReviewReminderRunInput {
	if input.StaleDays <= 0 {
		input.StaleDays = defaultAccessReviewReminderStaleDays
	}
	if input.ItemLimit <= 0 {
		input.ItemLimit = defaultAccessReviewReminderItemLimit
	}
	if input.AttestationInterval <= 0 {
		input.AttestationInterval = defaultAccessReviewReminderAttestationInterval
	}
	return input
}

type accessReviewReminderCandidate struct {
	Kind        string
	Fingerprint string
	Item        *AccessReviewReportItem
}

func (s *AccessReviewReminderService) accessReviewReminderCandidates(ctx context.Context, tenantID int64, report AccessReviewReport, input AccessReviewReminderRunInput, now time.Time) ([]accessReviewReminderCandidate, error) {
	candidates := make([]accessReviewReminderCandidate, 0)
	for i := range report.Items {
		item := &report.Items[i]
		switch {
		case item.DecisionStatus == "" && item.Priority == "high":
			candidates = append(candidates, accessReviewReminderCandidate{Kind: accessReviewReminderPendingHighPriority, Fingerprint: item.Fingerprint, Item: item})
		case item.DecisionStatus == "remediation_required" && (item.NextReviewAt == nil || !item.NextReviewAt.After(now)):
			candidates = append(candidates, accessReviewReminderCandidate{Kind: accessReviewReminderDecisionFollowup, Fingerprint: item.Fingerprint, Item: item})
		case item.DecisionStatus == "approved" && item.NextReviewAt != nil && !item.NextReviewAt.After(now):
			candidates = append(candidates, accessReviewReminderCandidate{Kind: accessReviewReminderDecisionFollowup, Fingerprint: item.Fingerprint, Item: item})
		}
	}
	due, err := s.accessReviewAttestationDue(ctx, tenantID, input.AttestationInterval, now)
	if err != nil {
		return nil, err
	}
	if report.Summary.Total > 0 && due {
		candidates = append(candidates, accessReviewReminderCandidate{Kind: accessReviewReminderAttestationDue, Fingerprint: "attestation_due"})
	}
	return candidates, nil
}

func (s *AccessReviewReminderService) accessReviewAttestationDue(ctx context.Context, tenantID int64, interval time.Duration, now time.Time) (bool, error) {
	attestation, err := s.queries.GetLatestIAMAccessReviewAttestationForTenant(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return !attestation.SubmittedAt.Time.Add(interval).After(now), nil
}

func (s *AccessReviewReminderService) createAccessReviewReminder(ctx context.Context, tenant db.Tenant, recipient db.ListTenantAdminRecipientsForAccessReviewReminderRow, candidate accessReviewReminderCandidate, now time.Time) (bool, bool, error) {
	reminderDate := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	reminderKey := strings.Join([]string{candidate.Kind, candidate.Fingerprint, reminderDate.Format("2006-01-02")}, ":")
	snapshotValue := any(map[string]any{})
	if candidate.Item != nil {
		snapshotValue = candidate.Item
	}
	snapshot, err := json.Marshal(snapshotValue)
	if err != nil {
		return false, false, fmt.Errorf("encode access review item snapshot: %w", err)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return false, false, fmt.Errorf("begin access review reminder transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.queries.WithTx(tx)
	params := db.CreateIAMAccessReviewReminderParams{
		TenantID:        tenant.ID,
		RecipientUserID: recipient.ID,
		Fingerprint:     candidate.Fingerprint,
		ReminderKind:    candidate.Kind,
		ReminderKey:     reminderKey,
		ReminderDate:    pgtype.Date{Time: reminderDate, Valid: true},
		ItemSnapshot:    snapshot,
	}
	if candidate.Item != nil {
		params.ReviewKind = candidate.Item.ReviewKind
		params.Priority = candidate.Item.Priority
		params.SubjectType = candidate.Item.SubjectType
		params.SubjectPublicID = candidate.Item.SubjectPublicID
		params.SubjectName = candidate.Item.SubjectName
		params.Finding = candidate.Item.Finding
		params.DecisionStatus = candidate.Item.DecisionStatus
		if candidate.Item.NextReviewAt != nil {
			params.NextReviewAt = pgtype.Timestamptz{Time: *candidate.Item.NextReviewAt, Valid: true}
		}
	}
	reminder, err := qtx.CreateIAMAccessReviewReminder(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("create access review reminder: %w", err)
	}
	notificationInput := accessReviewReminderNotificationInput(tenant, recipient.ID, candidate)
	notificationRow, err := s.notifications.CreateWithQueries(ctx, qtx, notificationInput)
	if err != nil {
		_, _ = qtx.MarkIAMAccessReviewReminderFailed(ctx, db.MarkIAMAccessReviewReminderFailedParams{ID: reminder.ID, LastError: truncateAccessReviewReminderError(err)})
		return true, false, fmt.Errorf("create access review reminder notification: %w", err)
	}
	reminder, err = qtx.MarkIAMAccessReviewReminderSent(ctx, db.MarkIAMAccessReviewReminderSentParams{
		ID:             reminder.ID,
		NotificationID: pgtype.Int8{Int64: notificationRow.ID, Valid: true},
	})
	if err != nil {
		return true, false, fmt.Errorf("mark access review reminder sent: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return true, false, fmt.Errorf("commit access review reminder: %w", err)
	}
	_ = reminder
	s.notifications.publishNotificationEvent(ctx, "notification.created", notificationFromDB(notificationRow), recipient.ID)
	return true, true, nil
}

func accessReviewReminderNotificationInput(tenant db.Tenant, recipientUserID int64, candidate accessReviewReminderCandidate) NotificationInput {
	subject := "Access review reminder"
	body := fmt.Sprintf("Tenant %s has an access review item that needs attention.", tenant.Slug)
	if candidate.Kind == accessReviewReminderAttestationDue {
		subject = "Access review attestation is due"
		body = fmt.Sprintf("Tenant %s has access review findings and needs a fresh attestation.", tenant.Slug)
	}
	if candidate.Item != nil {
		switch candidate.Kind {
		case accessReviewReminderPendingHighPriority:
			subject = "Access review: high priority finding requires review"
		case accessReviewReminderDecisionFollowup:
			subject = "Access review: follow-up is due"
		}
		body = fmt.Sprintf("Tenant %s: %s Review the item in Tenant admin > Access review.", tenant.Slug, candidate.Item.Finding)
	}
	return NotificationInput{
		TenantID:        &tenant.ID,
		RecipientUserID: recipientUserID,
		Channel:         "in_app",
		Template:        "iam_access_review_reminder",
		Subject:         subject,
		Body:            body,
		Metadata: map[string]any{
			"tenant_slug":    tenant.Slug,
			"reminder_kind":  candidate.Kind,
			"fingerprint":    candidate.Fingerprint,
			"review_kind":    reviewKindForReminder(candidate),
			"subject_public": subjectPublicIDForReminder(candidate),
		},
	}
}

func reviewKindForReminder(candidate accessReviewReminderCandidate) string {
	if candidate.Item == nil {
		return ""
	}
	return candidate.Item.ReviewKind
}

func subjectPublicIDForReminder(candidate accessReviewReminderCandidate) string {
	if candidate.Item == nil {
		return ""
	}
	return candidate.Item.SubjectPublicID
}

func truncateAccessReviewReminderError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}
