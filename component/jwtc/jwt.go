// Package jwtc issues and verifies HS256 JWTs.
package jwtc

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	sctx "github.com/taimaifika/service-context/v2"
)

const (
	minSecretLen  = 32
	minExpiry     = time.Minute
	defaultExpiry = 7 * 24 * time.Hour
)

var (
	ErrSecretKeyNotValid     = errors.New("jwtc: secret key must be at least 32 bytes")
	ErrTokenLifeTimeTooShort = errors.New("jwtc: token lifetime must be longer than 1m")
	ErrInvalidToken          = errors.New("jwtc: invalid token")
)

type config struct {
	secret   string
	expiry   time.Duration
	issuer   string
	audience string
	leeway   time.Duration
}

// Component issues and parses HS256 tokens. Flags for ID "jwt":
// -jwt-secret (required, >= 32 bytes), -jwt-expiry, -jwt-issuer,
// -jwt-audience, -jwt-leeway.
type Component struct {
	id string
	config
}

type Option func(*Component)

func WithSecret(secret string) Option     { return func(c *Component) { c.secret = secret } }
func WithExpiry(d time.Duration) Option   { return func(c *Component) { c.expiry = d } }
func WithIssuer(issuer string) Option     { return func(c *Component) { c.issuer = issuer } }
func WithAudience(audience string) Option { return func(c *Component) { c.audience = audience } }
func WithLeeway(d time.Duration) Option   { return func(c *Component) { c.leeway = d } }

// New creates the component. There is no default secret: Activate fails
// until one of at least 32 bytes is configured.
func New(id string, opts ...Option) *Component {
	c := &Component{id: id, config: config{expiry: defaultExpiry}}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *Component) ID() string { return c.id }

func (c *Component) InitFlags(fs *flag.FlagSet) {
	p := c.id + "-"
	fs.StringVar(&c.secret, p+"secret", c.secret, "HMAC secret used to sign tokens (required, at least 32 bytes)")
	fs.DurationVar(&c.expiry, p+"expiry", c.expiry, "Token lifetime, e.g. 168h")
	fs.StringVar(&c.issuer, p+"issuer", c.issuer, "Issuer (iss) set on issued tokens and required on parsed tokens; empty to disable")
	fs.StringVar(&c.audience, p+"audience", c.audience, "Audience (aud) set on issued tokens and required on parsed tokens; empty to disable")
	fs.DurationVar(&c.leeway, p+"leeway", c.leeway, "Clock skew allowed when validating exp/nbf/iat")
}

func (c *Component) Activate(_ context.Context, _ sctx.ServiceContext) error {
	if len(c.secret) < minSecretLen {
		return fmt.Errorf("%w (component %s, flag -%s-secret)", ErrSecretKeyNotValid, c.id, c.id)
	}
	if c.expiry <= minExpiry {
		return ErrTokenLifeTimeTooShort
	}
	return nil
}

func (c *Component) Stop(_ context.Context) error { return nil }

// IssueToken signs a token with jti=id and sub=sub. It returns the token and
// its lifetime in seconds.
func (c *Component) IssueToken(_ context.Context, id, sub string) (token string, expSecs int, err error) {
	now := time.Now().UTC()

	claims := jwt.RegisteredClaims{
		Issuer:    c.issuer,
		Subject:   sub,
		ExpiresAt: jwt.NewNumericDate(now.Add(c.expiry)),
		NotBefore: jwt.NewNumericDate(now),
		IssuedAt:  jwt.NewNumericDate(now),
		ID:        id,
	}
	if c.audience != "" {
		claims.Audience = jwt.ClaimStrings{c.audience}
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(c.secret))
	if err != nil {
		return "", 0, fmt.Errorf("jwtc: sign token: %w", err)
	}
	return signed, int(c.expiry / time.Second), nil
}

// ParseToken verifies the signature (HS256 only), exp/nbf/iat and, when
// configured, iss and aud.
func (c *Component) ParseToken(_ context.Context, tokenString string) (*jwt.RegisteredClaims, error) {
	opts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(c.leeway),
	}
	if c.issuer != "" {
		opts = append(opts, jwt.WithIssuer(c.issuer))
	}
	if c.audience != "" {
		opts = append(opts, jwt.WithAudience(c.audience))
	}

	var claims jwt.RegisteredClaims
	token, err := jwt.ParseWithClaims(tokenString, &claims, func(*jwt.Token) (any, error) {
		return []byte(c.secret), nil
	}, opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if !token.Valid {
		return nil, ErrInvalidToken
	}
	return &claims, nil
}
