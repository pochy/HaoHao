package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrSessionNotFound = errors.New("session not found")

type SessionRecord struct {
	UserID              int64        `json:"userId"`
	CSRFToken           string       `json:"csrfToken"`
	ProviderIDTokenHint string       `json:"providerIdTokenHint,omitempty"`
	ActiveTenantID      int64        `json:"activeTenantId,omitempty"`
	SupportAccessID     int64        `json:"supportAccessId,omitempty"`
	AuthStrength        AuthStrength `json:"authStrength,omitempty"`
}

type SessionStore struct {
	client          *redis.Client
	prefix          string
	userIndexPrefix string
	ttl             time.Duration
}

func NewSessionStore(client *redis.Client, ttl time.Duration) *SessionStore {
	return &SessionStore{
		client:          client,
		prefix:          "session:",
		userIndexPrefix: "session-user:",
		ttl:             ttl,
	}
}

func (s *SessionStore) Create(ctx context.Context, userID int64) (string, string, error) {
	return s.CreateWithProviderHint(ctx, userID, "")
}

func (s *SessionStore) CreateWithProviderHint(ctx context.Context, userID int64, providerIDTokenHint string) (string, string, error) {
	return s.CreateWithProviderHintAndAuthStrength(ctx, userID, providerIDTokenHint, AuthStrength{})
}

func (s *SessionStore) CreateWithProviderHintAndAuthStrength(ctx context.Context, userID int64, providerIDTokenHint string, authStrength AuthStrength) (string, string, error) {
	sessionID, err := randomToken(32)
	if err != nil {
		return "", "", err
	}

	csrfToken, err := randomToken(32)
	if err != nil {
		return "", "", err
	}

	record := SessionRecord{
		UserID:              userID,
		CSRFToken:           csrfToken,
		ProviderIDTokenHint: providerIDTokenHint,
		AuthStrength:        authStrength,
	}
	if err := s.save(ctx, sessionID, record, s.ttl); err != nil {
		return "", "", err
	}

	return sessionID, csrfToken, nil
}

func (s *SessionStore) UpdateProviderHintAndAuthStrength(ctx context.Context, sessionID, providerIDTokenHint string, authStrength AuthStrength) (string, error) {
	record, ttl, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return "", err
	}

	csrfToken, err := randomToken(32)
	if err != nil {
		return "", err
	}

	record.CSRFToken = csrfToken
	record.ProviderIDTokenHint = providerIDTokenHint
	record.AuthStrength = authStrength
	if err := s.save(ctx, sessionID, record, ttl); err != nil {
		return "", err
	}
	return csrfToken, nil
}

func (s *SessionStore) Get(ctx context.Context, sessionID string) (SessionRecord, error) {
	record, _, err := s.loadWithTTL(ctx, sessionID)
	return record, err
}

func (s *SessionStore) Delete(ctx context.Context, sessionID string) error {
	record, _, err := s.loadWithTTL(ctx, sessionID)
	if err != nil && !errors.Is(err, ErrSessionNotFound) {
		return err
	}

	if err := s.client.Del(ctx, s.key(sessionID)).Err(); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	if err == nil {
		_ = s.client.SRem(ctx, s.userIndexKey(record.UserID), sessionID).Err()
	}
	return nil
}

func (s *SessionStore) ReissueCSRF(ctx context.Context, sessionID string) (string, error) {
	record, ttl, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return "", err
	}

	csrfToken, err := randomToken(32)
	if err != nil {
		return "", err
	}

	record.CSRFToken = csrfToken
	if err := s.save(ctx, sessionID, record, ttl); err != nil {
		return "", err
	}

	return csrfToken, nil
}

func (s *SessionStore) Rotate(ctx context.Context, sessionID string) (string, string, error) {
	record, _, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return "", "", err
	}

	newSessionID, err := randomToken(32)
	if err != nil {
		return "", "", err
	}

	newCSRFToken, err := randomToken(32)
	if err != nil {
		return "", "", err
	}

	record.CSRFToken = newCSRFToken
	if err := s.save(ctx, newSessionID, record, s.ttl); err != nil {
		return "", "", err
	}
	if err := s.Delete(ctx, sessionID); err != nil {
		return "", "", err
	}

	return newSessionID, newCSRFToken, nil
}

func (s *SessionStore) SetActiveTenant(ctx context.Context, sessionID string, tenantID int64) error {
	record, ttl, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return err
	}

	record.ActiveTenantID = tenantID
	if err := s.save(ctx, sessionID, record, ttl); err != nil {
		return err
	}

	return nil
}

func (s *SessionStore) SetSupportAccess(ctx context.Context, sessionID string, supportAccessID, tenantID int64) error {
	record, ttl, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return err
	}
	record.SupportAccessID = supportAccessID
	record.ActiveTenantID = tenantID
	return s.save(ctx, sessionID, record, ttl)
}

func (s *SessionStore) ClearSupportAccess(ctx context.Context, sessionID string) error {
	record, ttl, err := s.loadWithTTL(ctx, sessionID)
	if err != nil {
		return err
	}
	record.SupportAccessID = 0
	return s.save(ctx, sessionID, record, ttl)
}

func (s *SessionStore) DeleteUserSessions(ctx context.Context, userID int64) error {
	indexKey := s.userIndexKey(userID)
	sessionIDs, err := s.client.SMembers(ctx, indexKey).Result()
	if err != nil {
		return fmt.Errorf("list user sessions: %w", err)
	}

	if len(sessionIDs) > 0 {
		keys := make([]string, 0, len(sessionIDs)+1)
		for _, sessionID := range sessionIDs {
			keys = append(keys, s.key(sessionID))
		}
		keys = append(keys, indexKey)
		if err := s.client.Del(ctx, keys...).Err(); err != nil {
			return fmt.Errorf("delete user sessions: %w", err)
		}
		return nil
	}

	if err := s.client.Del(ctx, indexKey).Err(); err != nil {
		return fmt.Errorf("delete user session index: %w", err)
	}
	return nil
}

func (s *SessionStore) key(sessionID string) string {
	return s.prefix + sessionID
}

func (s *SessionStore) userIndexKey(userID int64) string {
	return s.userIndexPrefix + strconv.FormatInt(userID, 10)
}

func (s *SessionStore) loadWithTTL(ctx context.Context, sessionID string) (SessionRecord, time.Duration, error) {
	raw, err := s.client.Get(ctx, s.key(sessionID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return SessionRecord{}, 0, ErrSessionNotFound
	}
	if err != nil {
		return SessionRecord{}, 0, fmt.Errorf("get session: %w", err)
	}

	var record SessionRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return SessionRecord{}, 0, fmt.Errorf("decode session: %w", err)
	}

	ttl, err := s.client.TTL(ctx, s.key(sessionID)).Result()
	if err != nil {
		return SessionRecord{}, 0, fmt.Errorf("get session ttl: %w", err)
	}
	if ttl <= 0 {
		ttl = s.ttl
	}

	return record, ttl, nil
}

func (s *SessionStore) save(ctx context.Context, sessionID string, record SessionRecord, ttl time.Duration) error {
	payload, err := json.Marshal(record)
	if err != nil {
		return err
	}

	if err := s.client.Set(ctx, s.key(sessionID), payload, ttl).Err(); err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	if err := s.client.SAdd(ctx, s.userIndexKey(record.UserID), sessionID).Err(); err != nil {
		return fmt.Errorf("index session by user: %w", err)
	}
	if err := s.client.Expire(ctx, s.userIndexKey(record.UserID), ttl).Err(); err != nil {
		return fmt.Errorf("expire user session index: %w", err)
	}

	return nil
}

func randomToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
