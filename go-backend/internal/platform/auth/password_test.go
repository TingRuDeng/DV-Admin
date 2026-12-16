package auth

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const djangoAdminHash = "pbkdf2_sha256$600000$JZCEyobXZSuSPvADuAyVaH$fhzpbdmMDlIgv4YE6brmr64XU5gYurAFLqB4kU0qPTU="

func TestEmbeddedSecListsIntegrityAndLicense(t *testing.T) {
	if digest := EmbeddedCommonPasswordsSHA256(); digest != CommonPasswordsSHA256 {
		t.Fatalf("embedded blocklist sha256 = %s", digest)
	}
	if _, err := os.Stat("data/LICENSE.seclists"); err != nil {
		t.Fatalf("missing LICENSE.seclists: %v", err)
	}
	if _, err := loadCommonPasswords(); err != nil {
		t.Fatalf("loadCommonPasswords() error = %v", err)
	}
}

func TestPasswordHashFormatAndDjangoCompatibility(t *testing.T) {
	hashed, err := HashPassword("an unhurried walk beside the lake")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	parts := strings.Split(hashed, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" || parts[1] != "600000" {
		t.Fatalf("unexpected hash format: %s", hashed)
	}
	if len(parts[2]) != 22 {
		t.Fatalf("salt length = %d, want 22", len(parts[2]))
	}
	for _, char := range parts[2] {
		if !strings.ContainsRune(passwordSaltAlphabet, char) {
			t.Fatalf("salt contains non alphanumeric char %q", char)
		}
	}
	if _, err := base64.StdEncoding.DecodeString(parts[3]); err != nil {
		t.Fatalf("encoded digest is not base64: %v", err)
	}
	if !VerifyPassword("an unhurried walk beside the lake", hashed) {
		t.Fatal("hash should verify")
	}
	if VerifyPassword("wrong password", hashed) {
		t.Fatal("wrong password should not verify")
	}
	if !VerifyPassword("123456", djangoAdminHash) {
		t.Fatal("Django seed hash should verify with 123456")
	}
	if VerifyPassword("1234567", djangoAdminHash) {
		t.Fatal("Django seed hash should reject wrong password")
	}
}

func TestVerifyPasswordBcryptVariantsAndDisabledPrefix(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("legacy-secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("GenerateFromPassword() error = %v", err)
	}
	base := string(hash)
	for _, prefix := range []string{"$2a$", "$2b$", "$2y$"} {
		body := base
		for _, existing := range bcryptPrefixes {
			if strings.HasPrefix(body, existing) {
				body = prefix + body[len(existing):]
				break
			}
		}
		if !VerifyPassword("legacy-secret", body) {
			t.Fatalf("bcrypt prefix %s should verify", prefix)
		}
		if VerifyPassword("wrong-secret", body) {
			t.Fatalf("bcrypt prefix %s should reject wrong password", prefix)
		}
	}
	for _, disabled := range []string{"!", "!!", "!unusable-password"} {
		if VerifyPassword("anything", disabled) {
			t.Fatalf("disabled hash %q must always return false", disabled)
		}
	}
	if VerifyPassword("anything", "") || VerifyPassword("anything", "md5$deadbeef") {
		t.Fatal("unknown or empty formats must return false")
	}
	if VerifyPassword(strings.Repeat("x", 80), base) {
		t.Fatal("bcrypt should reject oversized plaintext")
	}
}

func TestVerifyPasswordMalformedPBKDF2(t *testing.T) {
	malformed := []string{
		"pbkdf2_sha256$600000$salt",
		"pbkdf2_sha256$abc$salt$aGFzaA==",
		"pbkdf2_sha256$-1$salt$aGFzaA==",
		"pbkdf2_sha256$10000001$salt$aGFzaA==",
		"pbkdf2_sha256$600000$$aGFzaA==",
		"pbkdf2_sha256$600000$salt$not-base64!",
		"pbkdf2_sha256$600000$salt$aGFzaA==\n",
	}
	for _, hashed := range malformed {
		if VerifyPassword("password", hashed) {
			t.Fatalf("malformed hash should fail: %q", hashed)
		}
	}
}

func TestNewPasswordPolicyRuneBoundsAndBlocklist(t *testing.T) {
	if err := ValidateBounds(15, 128); err != nil {
		t.Fatalf("valid bounds error = %v", err)
	}
	for _, bounds := range [][2]int{{14, 128}, {15, 129}, {20, 15}, {1, 1000}} {
		if err := ValidateBounds(bounds[0], bounds[1]); err == nil {
			t.Fatalf("bounds %v should be rejected", bounds)
		}
	}
	if utf8.RuneCountInString(strings.Repeat("密", 15)) != 15 {
		t.Fatal("test assumption failed")
	}
	if err := ValidateNewPassword(strings.Repeat("密", 14), 15, 128); err == nil {
		t.Fatal("14-rune password should be rejected")
	}
	if err := ValidateNewPassword(strings.Repeat("密", 15), 15, 128); err != nil {
		t.Fatalf("15-rune passphrase error = %v", err)
	}
	if err := ValidateNewPassword(strings.Repeat("x", 128), 15, 128); err != nil {
		t.Fatalf("128-rune passphrase error = %v", err)
	}
	if err := ValidateNewPassword(strings.Repeat("x", 129), 15, 128); err == nil {
		t.Fatal("129-rune password should be rejected")
	}
	for _, blocked := range []string{
		"    password    ",
		"ＰＡＳＳＷＯＲＤ",
		"films+pic+galeries",
		"FILMS+PIC+GALERIES",
	} {
		if err := ValidateNewPassword(blocked, 15, 128); err == nil {
			t.Fatalf("blocked password %q should be rejected", blocked)
		}
	}
	if err := ValidateNewPassword("an unhurried walk beside the lake", 15, 128); err != nil {
		t.Fatalf("valid passphrase error = %v", err)
	}
}
