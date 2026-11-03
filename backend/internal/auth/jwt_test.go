package auth

import (
	"testing"
	"time"
)

func TestJWTIssueAndParse(t *testing.T) {
	j := NewJWTIssuer("0123456789abcdef0123456789abcdef", "remotex", "remotex-clients", time.Minute)
	tok, exp, err := j.IssueAccess("user-1", "a@b.co")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !exp.After(time.Now()) {
		t.Fatal("exp in past")
	}
	claims, err := j.Parse(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.Subject != "user-1" || claims.Email != "a@b.co" {
		t.Fatalf("wrong claims: %+v", claims)
	}
}

func TestJWTRejectsWrongSecret(t *testing.T) {
	j1 := NewJWTIssuer("0123456789abcdef0123456789abcdef", "remotex", "remotex-clients", time.Minute)
	j2 := NewJWTIssuer("ffffffffffffffffffffffffffffffff", "remotex", "remotex-clients", time.Minute)
	tok, _, _ := j1.IssueAccess("u", "e")
	if _, err := j2.Parse(tok); err == nil {
		t.Fatal("expected parse failure across issuers")
	}
}
