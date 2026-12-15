package jwtc

import (
	"context"
	"errors"
	"flag"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "this-is-a-valid-32-byte-secret!!"

func TestActivateValidation(t *testing.T) {
	ctx := context.Background()

	t.Run("no default secret", func(t *testing.T) {
		j := New("jwt")
		j.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
		if err := j.Activate(ctx, nil); !errors.Is(err, ErrSecretKeyNotValid) {
			t.Fatalf("expected ErrSecretKeyNotValid without a configured secret, got %v", err)
		}
	})

	t.Run("secret from flag", func(t *testing.T) {
		j := New("auth")
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		j.InitFlags(fs)
		if err := fs.Parse([]string{"-auth-secret=" + testSecret}); err != nil {
			t.Fatal(err)
		}
		if err := j.Activate(ctx, nil); err != nil {
			t.Fatalf("unexpected Activate error: %v", err)
		}
		if err := j.Stop(ctx); err != nil {
			t.Fatalf("unexpected Stop error: %v", err)
		}
	})

	t.Run("secret too short", func(t *testing.T) {
		if err := New("jwt", WithSecret("too-short")).Activate(ctx, nil); !errors.Is(err, ErrSecretKeyNotValid) {
			t.Fatalf("expected ErrSecretKeyNotValid, got %v", err)
		}
	})

	t.Run("expiry too short", func(t *testing.T) {
		j := New("jwt", WithSecret(testSecret), WithExpiry(30*time.Second))
		if err := j.Activate(ctx, nil); !errors.Is(err, ErrTokenLifeTimeTooShort) {
			t.Fatalf("expected ErrTokenLifeTimeTooShort, got %v", err)
		}
	})

	t.Run("options survive InitFlags", func(t *testing.T) {
		j := New("jwt", WithSecret(testSecret), WithExpiry(time.Hour))
		j.InitFlags(flag.NewFlagSet("test", flag.ContinueOnError))
		if j.secret != testSecret || j.expiry != time.Hour {
			t.Fatal("options overwritten by flag defaults")
		}
	})
}

func TestIssueAndParseToken(t *testing.T) {
	j := New("jwt", WithSecret(testSecret), WithExpiry(time.Hour), WithIssuer("svc"), WithAudience("api"))
	ctx := context.Background()

	tokenStr, expSecs, err := j.IssueToken(ctx, "token-id-123", "user-456")
	if err != nil {
		t.Fatalf("IssueToken error: %v", err)
	}
	if tokenStr == "" || expSecs != 3600 {
		t.Fatalf("invalid token output: token=%s, expSecs=%d", tokenStr, expSecs)
	}

	claims, err := j.ParseToken(ctx, tokenStr)
	if err != nil {
		t.Fatalf("ParseToken error: %v", err)
	}
	if claims.ID != "token-id-123" || claims.Subject != "user-456" || claims.Issuer != "svc" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

type customClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

func TestIssueAndParseCustomClaims(t *testing.T) {
	j := New("jwt", WithSecret(testSecret), WithIssuer("svc"))
	ctx := context.Background()
	now := time.Now().UTC()
	in := customClaims{
		Role: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "svc",
			Subject:   "u1",
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	tok, err := j.IssueClaims(ctx, in)
	if err != nil {
		t.Fatalf("IssueClaims error: %v", err)
	}
	var out customClaims
	if err := j.ParseClaims(ctx, tok, &out); err != nil {
		t.Fatalf("ParseClaims error: %v", err)
	}
	if out.Role != "admin" || out.Subject != "u1" {
		t.Fatalf("unexpected custom claims: %+v", out)
	}
}

func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.RegisteredClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestParseRejects(t *testing.T) {
	j := New("jwt", WithSecret(testSecret), WithIssuer("svc"))
	ctx := context.Background()
	now := time.Now()
	valid := jwt.RegisteredClaims{
		Issuer:    "svc",
		Subject:   "user1",
		ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		IssuedAt:  jwt.NewNumericDate(now),
	}

	cases := map[string]string{
		"malformed":       "invalid.token.string",
		"other secret":    sign(t, jwt.SigningMethodHS256, []byte("another-valid-32-byte-secret-key"), valid),
		"HS512 not HS256": sign(t, jwt.SigningMethodHS512, []byte(testSecret), valid),
		"alg none":        sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid),
		"expired": sign(t, jwt.SigningMethodHS256, []byte(testSecret), jwt.RegisteredClaims{
			Issuer: "svc", ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)),
		}),
		"no exp": sign(t, jwt.SigningMethodHS256, []byte(testSecret), jwt.RegisteredClaims{Issuer: "svc"}),
		"wrong issuer": sign(t, jwt.SigningMethodHS256, []byte(testSecret), jwt.RegisteredClaims{
			Issuer: "evil", ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		}),
	}
	for name, tok := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := j.ParseToken(ctx, tok); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("expected ErrInvalidToken, got %v", err)
			}
		})
	}
}
