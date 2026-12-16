package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const (
	PBKDF2SHA256Algorithm      = "pbkdf2_sha256"
	PBKDF2SHA256Iterations     = 600000
	PBKDF2SHA256MaxIterations  = 10000000
	PBKDF2SHA256SaltLength     = 22
	passwordSaltAlphabet       = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	passwordSaltRejectionLimit = 256 - (256 % len(passwordSaltAlphabet))
)

var bcryptPrefixes = [...]string{"$2a$", "$2b$", "$2y$"}

// HashPassword 生成与 Django 兼容的 pbkdf2_sha256 密码哈希。
func HashPassword(password string) (string, error) {
	salt, err := generateSalt(PBKDF2SHA256SaltLength)
	if err != nil {
		return "", err
	}
	digest, err := pbkdf2.Key(
		sha256.New,
		password,
		[]byte(salt),
		PBKDF2SHA256Iterations,
		sha256.Size,
	)
	if err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(digest)
	return PBKDF2SHA256Algorithm + "$" + strconv.Itoa(PBKDF2SHA256Iterations) + "$" + salt + "$" + encoded, nil
}

// VerifyPassword 校验 Django PBKDF2、历史 bcrypt 以及禁用前缀密码。
func VerifyPassword(password, hashedPassword string) bool {
	if hashedPassword == "" || strings.HasPrefix(hashedPassword, "!") {
		return false
	}
	if strings.HasPrefix(hashedPassword, PBKDF2SHA256Algorithm+"$") {
		return verifyPBKDF2SHA256(password, hashedPassword)
	}
	for _, prefix := range bcryptPrefixes {
		if strings.HasPrefix(hashedPassword, prefix) {
			return verifyBcrypt(password, hashedPassword)
		}
	}
	return false
}

func generateSalt(length int) (string, error) {
	salt := make([]byte, 0, length)
	buffer := make([]byte, length*2)
	for len(salt) < length {
		if _, err := rand.Read(buffer); err != nil {
			return "", err
		}
		for _, value := range buffer {
			if int(value) >= passwordSaltRejectionLimit {
				continue
			}
			salt = append(salt, passwordSaltAlphabet[int(value)%len(passwordSaltAlphabet)])
			if len(salt) == length {
				break
			}
		}
	}
	return string(salt), nil
}

func verifyPBKDF2SHA256(password, hashedPassword string) bool {
	parts := strings.Split(hashedPassword, "$")
	if len(parts) != 4 || parts[0] != PBKDF2SHA256Algorithm {
		return false
	}
	if parts[1] == "" || parts[2] == "" || parts[3] == "" {
		return false
	}
	for _, char := range parts[1] {
		if char < '0' || char > '9' {
			return false
		}
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1 || iterations > PBKDF2SHA256MaxIterations {
		return false
	}
	if strings.ContainsAny(parts[3], "\r\n \t") {
		return false
	}
	expected, err := base64.StdEncoding.Strict().DecodeString(parts[3])
	if err != nil {
		return false
	}
	actual, err := pbkdf2.Key(
		sha256.New,
		password,
		[]byte(parts[2]),
		iterations,
		sha256.Size,
	)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func verifyBcrypt(password, hashedPassword string) bool {
	candidate := hashedPassword
	if strings.HasPrefix(candidate, "$2y$") {
		candidate = "$2b$" + candidate[len("$2y$"):]
	}
	return bcrypt.CompareHashAndPassword([]byte(candidate), []byte(password)) == nil
}
