package auth

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	MinPasswordLength     = 15
	MaxPasswordLength     = 128
	CommonPasswordsSHA256 = "4adb3f0afb4a10cf19ebe48d8c69a46f934bbc8d77c694c210564f9583e7f4ba"
)

//go:embed data/common-passwords.txt
var embeddedCommonPasswords []byte

var (
	commonPasswordsOnce sync.Once
	commonPasswordsSet  map[string]struct{}
	commonPasswordsErr  error
	foldCaser           = cases.Fold()
)

// ValidateBounds 校验全局密码长度边界不变量。
func ValidateBounds(minLength, maxLength int) error {
	if minLength < MinPasswordLength || minLength > maxLength || maxLength > MaxPasswordLength {
		return errors.New("password bounds must satisfy 15 <= min <= max <= 128")
	}
	return nil
}

// ValidateNewPassword 校验新密码长度与 SecLists 常见密码拒绝列表。
// 归一化仅用于黑名单比对，绝不改变实际参与哈希的密码。
func ValidateNewPassword(password string, minLength, maxLength int) error {
	if err := ValidateBounds(minLength, maxLength); err != nil {
		return err
	}
	length := utf8.RuneCountInString(password)
	if length < minLength || length > maxLength {
		return fmt.Errorf("密码长度必须为 %d–%d 个字符", minLength, maxLength)
	}
	candidate := normalizeForBlocklist(password)
	if candidate == "" {
		return errors.New("请勿使用常见密码")
	}
	passwords, err := loadCommonPasswords()
	if err != nil {
		return err
	}
	if _, found := passwords[candidate]; found {
		return errors.New("请勿使用常见密码")
	}
	return nil
}

// EmbeddedCommonPasswordsSHA256 返回内嵌常见密码清单的 SHA-256，供测试与启动校验复用。
func EmbeddedCommonPasswordsSHA256() string {
	sum := sha256.Sum256(embeddedCommonPasswords)
	return hex.EncodeToString(sum[:])
}

func normalizeForBlocklist(value string) string {
	return foldCaser.String(strings.TrimSpace(norm.NFKC.String(value)))
}

func loadCommonPasswords() (map[string]struct{}, error) {
	commonPasswordsOnce.Do(func() {
		if digest := EmbeddedCommonPasswordsSHA256(); digest != CommonPasswordsSHA256 {
			commonPasswordsErr = errors.New("password blocklist integrity check failed")
			return
		}
		commonPasswordsSet = make(map[string]struct{}, 10000)
		scanner := bufio.NewScanner(bytes.NewReader(embeddedCommonPasswords))
		for scanner.Scan() {
			commonPasswordsSet[normalizeForBlocklist(scanner.Text())] = struct{}{}
		}
	})
	if commonPasswordsErr != nil {
		return nil, commonPasswordsErr
	}
	return commonPasswordsSet, nil
}
