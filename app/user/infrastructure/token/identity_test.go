package token

import (
	"github.com/golang-jwt/jwt/v4"
	"testing"
	"time"
)

func TestAccessIdentityIncludesVerifiedTokenGeneration(t *testing.T) {
	cfg := Config{Secret: "synthetic-user-secret-for-identity-testing", Issuer: "issuer"}
	service := MustNewJWTIssuer(cfg)
	deadline := time.Now().Truncate(time.Second).Add(time.Hour)
	claims := jwt.RegisteredClaims{ID: "first", Subject: "7", Audience: jwt.ClaimStrings{"access"}, Issuer: "issuer", ExpiresAt: jwt.NewNumericDate(deadline)}
	sign := func(c jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(cfg.Secret))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	who, err := service.VerifyAccessIdentity(sign(claims))
	if err != nil || who.UserID != 7 || who.TokenID != "first" || !who.ExpiresAt.Equal(deadline) || who.Issuer != "issuer" {
		t.Fatal("identity is incomplete", err)
	}
	for _, change := range []func(*jwt.RegisteredClaims){
		func(c *jwt.RegisteredClaims) { c.ID = "" },
		func(c *jwt.RegisteredClaims) { c.Issuer = "unknown" },
		func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil },
	} {
		c := claims
		change(&c)
		raw := sign(c)
		if _, err := service.VerifyAccessIdentity(raw); err == nil {
			t.Fatal("incomplete identity accepted")
		}
		if id, err := service.Verify(raw, KindAccess); err != nil || id != 7 {
			t.Fatal("legacy Verify changed")
		}
	}
}
