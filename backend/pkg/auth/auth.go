// Package auth issues and verifies JWT access tokens and provides
// authorization middleware.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/golang-jwt/jwt/v5"
)

// Roles.
const (
	RoleCustomer = "customer"
	RoleMerchant = "merchant"
	RoleDriver   = "driver"
	RoleAdmin    = "admin"
)

// ValidRole reports whether r is a self-registrable role.
func ValidRole(r string) bool {
	return r == RoleCustomer || r == RoleMerchant || r == RoleDriver
}

// Claims are carried by access tokens.
type Claims struct {
	Role  string `json:"role"`
	Phone string `json:"phone,omitempty"`
	Name  string `json:"name,omitempty"`
	Scope string `json:"scope,omitempty"`
	jwt.RegisteredClaims
}

// Principal identifies the caller of a request.
type Principal struct {
	UserID string
	Role   string
	Phone  string
	Name   string
}

type ctxKey struct{}

// Issue signs an access token.
func Issue(secret, userID, role, phone, name, scope string, ttl time.Duration) (string, error) {
	now := time.Now()
	c := Claims{
		Role: role, Phone: phone, Name: name, Scope: scope,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    "binstore-auth",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(secret))
}

// Parse verifies a token and returns its claims.
func Parse(secret, token string) (*Claims, error) {
	c := &Claims{}
	t, err := jwt.ParseWithClaims(token, c, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithIssuer("binstore-auth"), jwt.WithLeeway(30*time.Second))
	if err != nil || !t.Valid {
		return nil, errors.New("invalid token")
	}
	return c, nil
}

// BearerToken extracts a bearer token from the Authorization header.
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// Middleware parses the access token when present and stores the principal in
// the request context. It never rejects requests by itself.
func Middleware(secret string) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tok := BearerToken(r); tok != "" {
				if c, err := Parse(secret, tok); err == nil && c.Scope == "" {
					p := Principal{UserID: c.Subject, Role: c.Role, Phone: c.Phone, Name: c.Name}
					r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, p))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// From returns the authenticated principal, if any.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Require ensures the caller is authenticated and has one of roles.
func Require(fn httpx.HandlerFunc, roles ...string) http.HandlerFunc {
	return httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		p, ok := From(r.Context())
		if !ok {
			return httpx.Unauthorized("Authentication required")
		}
		if len(roles) > 0 && !slices.Contains(roles, p.Role) {
			return httpx.Forbidden("You do not have access to this resource")
		}
		return fn(w, r)
	})
}

// Internal guards service-to-service endpoints with a shared token.
func Internal(token string, fn httpx.HandlerFunc) http.HandlerFunc {
	return httpx.H(func(w http.ResponseWriter, r *http.Request) error {
		got := r.Header.Get("X-Internal-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			return httpx.Forbidden("internal endpoint")
		}
		return fn(w, r)
	})
}

// MustUser returns the principal; only call inside Require-protected handlers.
func MustUser(r *http.Request) Principal {
	p, _ := From(r.Context())
	return p
}
