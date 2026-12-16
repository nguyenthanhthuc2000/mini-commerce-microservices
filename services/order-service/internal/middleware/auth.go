package middleware

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer   = "auth-service"
	audience = "mini-commerce"
	leeway   = 30 * time.Second
	userKey  = "user"
)

// RoleAdmin is the role allowed to read the orders of every customer.
const RoleAdmin = "ADMIN"

// User is the caller, taken from a verified token.
type User struct {
	ID   int64
	Role string
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// LoadPublicKey reads the PEM key used to verify tokens.
func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	pem, err := os.ReadFile(path) //nolint:gosec // the path comes from our own configuration
	if err != nil {
		return nil, fmt.Errorf("read JWT public key: %w", err)
	}
	key, err := jwt.ParseRSAPublicKeyFromPEM(pem)
	if err != nil {
		return nil, fmt.Errorf("parse JWT public key: %w", err)
	}
	return key, nil
}

// Authenticate requires a valid token; deny writes the 401 response.
func Authenticate(key *rsa.PublicKey, deny func(*gin.Context)) gin.HandlerFunc {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(issuer), jwt.WithAudience(audience),
		jwt.WithExpirationRequired(), jwt.WithLeeway(leeway),
	)
	return func(c *gin.Context) {
		user, err := verify(parser, key, c.GetHeader("Authorization"))
		if err != nil {
			deny(c)
			c.Abort()
			return
		}
		c.Set(userKey, user)
		c.Next()
	}
}

// RequireRole lets only one role through. Use it only behind Authenticate.
func RequireRole(role string, deny func(*gin.Context)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if CurrentUser(c).Role != role {
			deny(c)
			c.Abort()
			return
		}
		c.Next()
	}
}

// CurrentUser returns the caller. Use it only behind Authenticate.
func CurrentUser(c *gin.Context) User {
	user, _ := c.MustGet(userKey).(User)
	return user
}

func verify(parser *jwt.Parser, key *rsa.PublicKey, header string) (User, error) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return User{}, errors.New("missing bearer token")
	}
	var parsed claims
	if _, err := parser.ParseWithClaims(token, &parsed, func(*jwt.Token) (any, error) { return key, nil }); err != nil {
		return User{}, fmt.Errorf("verify token: %w", err)
	}
	id, err := strconv.ParseInt(parsed.Subject, 10, 64)
	if err != nil || id <= 0 {
		return User{}, errors.New("token subject is not a user id")
	}
	return User{ID: id, Role: parsed.Role}, nil
}
