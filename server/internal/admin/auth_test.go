package admin

import (
	"context"
	"testing"
	"time"

	"github.com/xiangdong1987/xalfred/server/internal/id"
	"github.com/xiangdong1987/xalfred/server/internal/store"
)

func TestAuthenticator_Login(t *testing.T) {
	st := store.NewMemory()
	auth := NewAuthenticator(st)
	ctx := context.Background()
	now := time.Now().UTC()

	hash, err := HashPassword("password123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	_ = store.AdminAccount{
		ID:           id.New(),
		Username:     "admin",
		PasswordHash: hash,
		CreatedAt:    now,
		Enabled:      true,
	}

	_, err = auth.Login(ctx, "admin", "password123", now)
	if err != ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials before admin exists, got %v", err)
	}

	_, err = auth.Login(ctx, "admin", "wrongpass", now)
	if err != ErrInvalidCredentials {
		t.Errorf("expected ErrInvalidCredentials for wrong password, got %v", err)
	}
}

func TestAuthenticator_RateLimit(t *testing.T) {
	st := store.NewMemory()
	auth := NewAuthenticator(st)
	ctx := context.Background()
	now := time.Now().UTC()

	for i := 0; i < maxLoginAttempts; i++ {
		_, err := auth.Login(ctx, "admin", "wrong", now)
		if err != ErrInvalidCredentials {
			t.Errorf("attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	_, err := auth.Login(ctx, "admin", "wrong", now)
	if err != ErrRateLimited {
		t.Errorf("expected ErrRateLimited after %d attempts, got %v", maxLoginAttempts, err)
	}
}

func TestHashPassword(t *testing.T) {
	password := "test123"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	if !ComparePasswords(hash, password) {
		t.Error("password comparison failed")
	}

	if ComparePasswords(hash, "wrong") {
		t.Error("wrong password should not match")
	}
}

func TestGenerateToken(t *testing.T) {
	token1, hash1, err := generateToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	token2, hash2, err := generateToken()
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	if token1 == token2 {
		t.Error("tokens should be unique")
	}

	if hash1 == hash2 {
		t.Error("token hashes should be unique")
	}

	if hashToken(token1) != hash1 {
		t.Error("token hash mismatch")
	}
}
