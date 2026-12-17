package system

import (
	"strings"
	"testing"
)

func TestBuildUserPinyinGoldenCases(t *testing.T) {
	pinyinValue, initials := BuildUserPinyin("单伟")
	if pinyinValue != "shanwei danwei chanwei" {
		t.Fatalf("单伟 pinyin = %q", pinyinValue)
	}
	if initials != "sw dw cw" {
		t.Fatalf("单伟 initials = %q", initials)
	}
	pinyinValue, initials = BuildUserPinyin("单于")
	if strings.Fields(pinyinValue)[0] != "chanyu" || strings.Fields(initials)[0] != "cy" {
		t.Fatalf("单于 = %q | %q", pinyinValue, initials)
	}
	pinyinValue, initials = BuildUserPinyin("John Doe")
	if pinyinValue != "johndoe" || initials != "jd" {
		t.Fatalf("John Doe = %q | %q", pinyinValue, initials)
	}
	for _, name := range []string{"", "   "} {
		pinyinValue, initials = BuildUserPinyin(name)
		if pinyinValue != "" || initials != "" {
			t.Fatalf("%q should produce empty pinyin, got %q | %q", name, pinyinValue, initials)
		}
	}
	pinyinValue, initials = BuildUserPinyin("曾明")
	if !containsString(strings.Fields(pinyinValue), "zengming") {
		t.Fatalf("曾明 missing zengming: %q", pinyinValue)
	}
	if !containsString(strings.Fields(initials), "cm") {
		t.Fatalf("曾明 missing cm initials: %q", initials)
	}
	pinyinValue, initials = BuildUserPinyin("Ｓｉｎｇｌｅ")
	if pinyinValue != "single" || initials != "s" {
		t.Fatalf("NFKC normalization failed: %q | %q", pinyinValue, initials)
	}
}

func TestBuildUserPinyinTruncationLimits(t *testing.T) {
	pinyinValue, initials := BuildUserPinyin(strings.Repeat("单", 60))
	if pinyinValue == "" || initials == "" {
		t.Fatal("truncated pinyin must not be empty")
	}
	if len([]rune(pinyinValue)) > namePinyinMaxLength {
		t.Fatalf("pinyin length = %d", len([]rune(pinyinValue)))
	}
	if len([]rune(initials)) > namePinyinInitialsMaxLength {
		t.Fatalf("initials length = %d", len([]rune(initials)))
	}
	if strings.Contains(pinyinValue, "  ") {
		t.Fatalf("pinyin contains double spaces: %q", pinyinValue)
	}
}
