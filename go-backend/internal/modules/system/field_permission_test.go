package system

import "testing"

func stringPointer(value string) *string { return &value }

func TestMaskSensitiveFields(t *testing.T) {
	maskedMobile := maskMobile(stringPointer("13800138000"))
	if maskedMobile == nil || *maskedMobile != "138****8000" {
		t.Fatalf("maskMobile = %v", maskedMobile)
	}
	if value := maskMobile(stringPointer("12345")); value == nil || *value != MaskedText {
		t.Fatalf("short mobile mask = %v", value)
	}
	maskedEmail := maskEmail(stringPointer("sensitive@example.com"))
	if maskedEmail == nil || *maskedEmail != "s********@example.com" {
		t.Fatalf("maskEmail = %v", maskedEmail)
	}
	if value := maskEmail(stringPointer("malformed")); value == nil || *value != MaskedText {
		t.Fatalf("malformed email mask = %v", value)
	}
	if value := maskEmail(stringPointer("a@b.c")); value == nil || *value != "a*@b.c" {
		t.Fatalf("single char local mask = %v", value)
	}
	for _, mobile := range []string{
		"12345",
		"abcdefg",
		"138abc8000",
		"138-0013-8000",
		"1234567890123456",
	} {
		if value := maskMobile(stringPointer(mobile)); value == nil || *value != MaskedText {
			t.Fatalf("abnormal mobile %q mask = %v", mobile, value)
		}
	}
	for _, email := range []string{
		"malformed",
		"a@",
		"@example.com",
		"a@@b.com",
		"a@b",
		"a@.com",
		"a@com.",
		"a@b..c",
		"a@b c.com",
	} {
		if value := maskEmail(stringPointer(email)); value == nil || *value != MaskedText {
			t.Fatalf("abnormal email %q mask = %v", email, value)
		}
	}
}

func TestMaskedSensitiveValueDetection(t *testing.T) {
	for _, value := range []string{"[已脱敏]", "138****8000", "s********@example.com"} {
		if !isMaskedSensitiveValue(stringPointer(value)) {
			t.Fatalf("%q should be rejected as masked value", value)
		}
	}
	for _, value := range []string{"13800138000", "user@example.com", ""} {
		if isMaskedSensitiveValue(stringPointer(value)) {
			t.Fatalf("%q should be accepted as raw value", value)
		}
	}
}
