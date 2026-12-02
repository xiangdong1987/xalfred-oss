package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
	
	"github.com/xiangdong1987/xalfred/server/internal/id"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

const (
	sessionTTL       = 8 * time.Hour
	tokenBytes       = 32
	maxLoginAttempts = 5
	loginWindow      = 15 * time.Minute
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrAccountDisabled = errors.New("account disabled")
var ErrRateLimited = errors.New("too many login attempts")

type Authenticator struct {
	store    store.Store
	attempts map[string][]time.Time
}

func NewAuthenticator(st store.Store) *Authenticator {
	return &Authenticator{
		store:    st,
		attempts: make(map[string][]time.Time),
	}
}

func (a *Authenticator) Login(ctx context.Context, username, password string, now time.Time) (string, error) {
	if a.isRateLimited(username, now) {
		return "", ErrRateLimited
	}
	
	admin, err := a.store.GetAdminByUsername(ctx, username)
	if err != nil {
		a.recordAttempt(username, now)
		if errors.Is(err, store.ErrNotFound) {
			return "", ErrInvalidCredentials
		}
		return "", err
	}
	
	if !admin.Enabled {
		return "", ErrAccountDisabled
	}
	
	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)); err != nil {
		a.recordAttempt(username, now)
		return "", ErrInvalidCredentials
	}
	
	a.clearAttempts(username)
	
	if err := a.store.UpdateAdminLastLogin(ctx, admin.ID, now); err != nil {
		return "", err
	}
	
	token, tokenHash, err := generateToken()
	if err != nil {
		return "", err
	}
	
	session := store.AdminSession{
		ID:        id.New(),
		AdminID:   admin.ID,
		TokenHash: tokenHash,
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
	}
	
	if err := a.store.CreateAdminSession(ctx, session); err != nil {
		return "", err
	}
	
	return token, nil
}

func (a *Authenticator) Verify(ctx context.Context, token string, now time.Time) (string, error) {
	if token == "" {
		return "", errors.New("missing token")
	}
	
	tokenHash := hashToken(token)
	session, err := a.store.GetAdminSession(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return "", errors.New("invalid session")
		}
		return "", err
	}
	
	if session.RevokedAt != nil {
		return "", errors.New("session revoked")
	}
	
	if now.After(session.ExpiresAt) {
		return "", errors.New("session expired")
	}
	
	return session.AdminID, nil
}

func (a *Authenticator) Revoke(ctx context.Context, token string, now time.Time) error {
	tokenHash := hashToken(token)
	return a.store.RevokeAdminSession(ctx, tokenHash, now)
}

func (a *Authenticator) isRateLimited(username string, now time.Time) bool {
	attempts, ok := a.attempts[username]
	if !ok {
		return false
	}
	
	recent := 0
	cutoff := now.Add(-loginWindow)
	for _, t := range attempts {
		if t.After(cutoff) {
			recent++
		}
	}
	
	return recent >= maxLoginAttempts
}

func (a *Authenticator) recordAttempt(username string, now time.Time) {
	a.attempts[username] = append(a.attempts[username], now)
	
	cutoff := now.Add(-loginWindow)
	filtered := []time.Time{}
	for _, t := range a.attempts[username] {
		if t.After(cutoff) {
			filtered = append(filtered, t)
		}
	}
	a.attempts[username] = filtered
}

func (a *Authenticator) clearAttempts(username string) {
	delete(a.attempts, username)
}

func generateToken() (string, string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token := hex.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func ComparePasswords(hashed, plain string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashed), []byte(plain))
	return err == nil
}

func SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (a *Authenticator) CreateInitialAdmin(ctx context.Context, username, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	
	_ = store.AdminAccount{
		ID:           id.New(),
		Username:     username,
		PasswordHash: hash,
		CreatedAt:    time.Now().UTC(),
		Enabled:      true,
	}
	
	return fmt.Errorf("not implemented: use create-admin command instead")
}
