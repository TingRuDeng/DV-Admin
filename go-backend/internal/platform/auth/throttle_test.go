package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestRateLimitKeysAndRetrySeconds(t *testing.T) {
	failure, cooldown, ip := RateLimitKeys("  ADMIN  ", "203.0.113.10")
	accountHash := sha256Hex("admin")
	ipHash := sha256Hex("203.0.113.10")
	if failure != "login:failures:"+accountHash {
		t.Fatalf("failure key = %s", failure)
	}
	if cooldown != "login:cooldown:"+accountHash {
		t.Fatalf("cooldown key = %s", cooldown)
	}
	if ip != "login:ip:"+ipHash {
		t.Fatalf("ip key = %s", ip)
	}
	failure2, cooldown2, _ := RateLimitKeys("admin", "203.0.113.10")
	if failure != failure2 || cooldown != cooldown2 {
		t.Fatal("account normalization should be stable")
	}
	if _, err := hex.DecodeString(sha256Hex("x")); err != nil {
		t.Fatalf("sha256Hex should be hex: %v", err)
	}
	if sum := sha256.Sum256([]byte("admin")); hex.EncodeToString(sum[:]) != accountHash {
		t.Fatal("sha256Hex mismatch")
	}
	if RetrySeconds(0) != 1 || RetrySeconds(1) != 1 || RetrySeconds(1000) != 1 || RetrySeconds(1001) != 2 {
		t.Fatal("RetrySeconds rounding mismatch")
	}
}

func TestTrustedClientIP(t *testing.T) {
	const trusted = "10.0.0.0/8, 192.168.1.10"
	cases := []struct {
		name      string
		peer      string
		forwarded string
		want      string
	}{
		{"untrusted peer ignores xff", "198.51.100.7", "203.0.113.9", "198.51.100.7"},
		{"trusted peer no xff", "10.1.2.3", "", "10.1.2.3"},
		{"rightmost untrusted hop", "10.0.0.2", "203.0.113.50, 10.0.0.3, 10.0.0.4", "203.0.113.50"},
		{"stop at first untrusted from right", "10.0.0.2", "198.51.100.1, 203.0.113.8, 10.0.0.4", "203.0.113.8"},
		{"single trusted proxy ip", "192.168.1.10", "203.0.113.99", "203.0.113.99"},
		{"all hops trusted returns leftmost", "10.0.0.2", "10.0.0.9, 10.0.0.8", "10.0.0.9"},
		{"invalid forwarded returns peer", "10.0.0.2", "not-an-ip", "10.0.0.2"},
		{"invalid peer returns unknown", "not-an-ip", "203.0.113.9", "unknown"},
		{"host port peer accepted", "10.0.0.2:54321", "203.0.113.9", "203.0.113.9"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := TrustedClientIP(testCase.peer, testCase.forwarded, trusted); got != testCase.want {
				t.Fatalf("TrustedClientIP(%q, %q) = %q, want %q", testCase.peer, testCase.forwarded, got, testCase.want)
			}
		})
	}
	if got := TrustedClientIP("::1", "2001:db8::5", "::1/128"); got != "2001:db8::5" {
		t.Fatalf("IPv6 trusted proxy result = %q", got)
	}
}

func TestIsTrustedProxy(t *testing.T) {
	cases := []struct {
		name    string
		peer    string
		trusted string
		want    bool
	}{
		{"CIDR match with port", "10.1.2.3:4567", "10.0.0.0/8", true},
		{"bare IP match", "192.168.1.10", "10.0.0.0/8, 192.168.1.10", true},
		{"untrusted peer", "203.0.113.5:4567", "10.0.0.0/8", false},
		{"empty trusted list", "127.0.0.1:4567", "", false},
		{"invalid peer", "not-an-ip", "10.0.0.0/8", false},
		{"IPv6 CIDR match", "[::1]:4567", "::1/128", true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := IsTrustedProxy(testCase.peer, testCase.trusted); got != testCase.want {
				t.Fatalf("IsTrustedProxy(%q, %q) = %v, want %v", testCase.peer, testCase.trusted, got, testCase.want)
			}
		})
	}
}
