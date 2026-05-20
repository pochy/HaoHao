package service

import (
	"context"
	"strings"
	"testing"
	"time"

	db "example.com/haohao/backend/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type recordingEmailSender struct {
	messages []EmailMessage
}

func (s *recordingEmailSender) SendEmail(ctx context.Context, message EmailMessage) error {
	s.messages = append(s.messages, message)
	return nil
}

type fakeTenantInvitationDB struct {
	row       db.TenantInvitation
	err       error
	queryArgs []any
}

func (f *fakeTenantInvitationDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (f *fakeTenantInvitationDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, nil
}

func (f *fakeTenantInvitationDB) QueryRow(ctx context.Context, query string, args ...interface{}) pgx.Row {
	f.queryArgs = args
	return fakeTenantInvitationRow{row: f.row, err: f.err}
}

type fakeTenantInvitationRow struct {
	row db.TenantInvitation
	err error
}

func (r fakeTenantInvitationRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*int64)) = r.row.ID
	*(dest[1].(*uuid.UUID)) = r.row.PublicID
	*(dest[2].(*int64)) = r.row.TenantID
	*(dest[3].(*pgtype.Int8)) = r.row.InvitedByUserID
	*(dest[4].(*pgtype.Int8)) = r.row.AcceptedByUserID
	*(dest[5].(*string)) = r.row.InviteeEmailNormalized
	*(dest[6].(*[]byte)) = r.row.RoleCodes
	*(dest[7].(*string)) = r.row.TokenHash
	*(dest[8].(*string)) = r.row.Status
	*(dest[9].(*pgtype.Timestamptz)) = r.row.ExpiresAt
	*(dest[10].(*pgtype.Timestamptz)) = r.row.AcceptedAt
	*(dest[11].(*pgtype.Timestamptz)) = r.row.RevokedAt
	*(dest[12].(*pgtype.Timestamptz)) = r.row.CreatedAt
	*(dest[13].(*pgtype.Timestamptz)) = r.row.UpdatedAt
	return nil
}

func TestHandleInvitationCreatedSendsAcceptURLForPendingInvitation(t *testing.T) {
	token := "test-token"
	fakeDB := &fakeTenantInvitationDB{
		row: tenantInvitationEmailTestRow(token, "pending", time.Now().Add(time.Hour)),
	}
	sender := &recordingEmailSender{}
	service := NewTenantInvitationService(nil, db.New(fakeDB), nil, nil, time.Hour, "http://haohao.local")
	service.SetEmailSender(sender)

	err := service.HandleInvitationCreated(context.Background(), fakeDB.row.ID, token)
	if err != nil {
		t.Fatalf("HandleInvitationCreated() error = %v", err)
	}

	if len(sender.messages) != 1 {
		t.Fatalf("sent messages = %d, want 1", len(sender.messages))
	}
	message := sender.messages[0]
	if message.ToEmail != "invitee@example.com" {
		t.Fatalf("ToEmail = %q", message.ToEmail)
	}
	if message.Subject != "HaoHao tenant invitation" {
		t.Fatalf("Subject = %q", message.Subject)
	}
	if !strings.Contains(message.Body, "http://haohao.local/invitations/accept?token=test-token") {
		t.Fatalf("Body missing accept URL: %s", message.Body)
	}
}

func TestHandleInvitationCreatedSkipsInactiveOrStaleInvitations(t *testing.T) {
	tests := []struct {
		name      string
		rowToken  string
		sendToken string
		status    string
		expiresAt time.Time
	}{
		{
			name:      "revoked",
			rowToken:  "test-token",
			sendToken: "test-token",
			status:    "revoked",
			expiresAt: time.Now().Add(time.Hour),
		},
		{
			name:      "expired",
			rowToken:  "test-token",
			sendToken: "test-token",
			status:    "pending",
			expiresAt: time.Now().Add(-time.Minute),
		},
		{
			name:      "renewed token mismatch",
			rowToken:  "new-token",
			sendToken: "old-token",
			status:    "pending",
			expiresAt: time.Now().Add(time.Hour),
		},
		{
			name:      "missing token",
			rowToken:  "test-token",
			sendToken: "",
			status:    "pending",
			expiresAt: time.Now().Add(time.Hour),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeDB := &fakeTenantInvitationDB{
				row: tenantInvitationEmailTestRow(tt.rowToken, tt.status, tt.expiresAt),
			}
			sender := &recordingEmailSender{}
			service := NewTenantInvitationService(nil, db.New(fakeDB), nil, nil, time.Hour, "http://haohao.local")
			service.SetEmailSender(sender)

			err := service.HandleInvitationCreated(context.Background(), fakeDB.row.ID, tt.sendToken)
			if err != nil {
				t.Fatalf("HandleInvitationCreated() error = %v", err)
			}
			if len(sender.messages) != 0 {
				t.Fatalf("sent messages = %d, want 0", len(sender.messages))
			}
		})
	}
}

func tenantInvitationEmailTestRow(token, status string, expiresAt time.Time) db.TenantInvitation {
	now := time.Now()
	return db.TenantInvitation{
		ID:                     42,
		PublicID:               uuid.New(),
		TenantID:               1,
		InviteeEmailNormalized: "invitee@example.com",
		RoleCodes:              []byte(`["todo_user"]`),
		TokenHash:              invitationTokenHash(token),
		Status:                 status,
		ExpiresAt:              pgtype.Timestamptz{Time: expiresAt, Valid: true},
		CreatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
		UpdatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
	}
}
