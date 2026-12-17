package system

import (
	"strings"
	"unicode"
	"unicode/utf8"

	pinyin "github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

const (
	maxReadingsPerChar          = 3
	maxPinyinVariants           = 8
	namePinyinMaxLength         = 255
	namePinyinInitialsMaxLength = 128
)

var surnameReadings = map[rune]string{
	'单': "shan",
	'解': "xie",
	'曾': "zeng",
	'仇': "qiu",
	'查': "zha",
	'区': "ou",
	'朴': "piao",
	'乐': "yue",
	'任': "ren",
	'沈': "shen",
	'纪': "ji",
	'重': "chong",
	'秘': "bi",
	'盖': "ge",
	'折': "she",
	'贾': "jia",
	'缪': "miao",
	'柏': "bai",
	'宁': "ning",
	'冼': "xian",
	'覃': "qin",
	'繁': "po",
	'种': "chong",
}

var compoundSurnameReadings = map[string][2]string{
	"单于": {"chan", "yu"},
	"尉迟": {"yu", "chi"},
	"长孙": {"zhang", "sun"},
	"万俟": {"mo", "qi"},
	"澹台": {"tan", "tai"},
}

type pinyinToken struct {
	character string
	readings  []string
	initials  []string
	isHan     bool
}

func isHanCharacter(character rune) bool {
	return (character >= 0x3400 && character <= 0x4dbf) ||
		(character >= 0x4e00 && character <= 0x9fff) ||
		(character >= 0xf900 && character <= 0xfaff)
}

func hanReadings(character rune) []string {
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	args.Heteronym = true
	readings := make([]string, 0, maxReadingsPerChar)
	for _, reading := range pinyin.SinglePinyin(character, args) {
		value := strings.ToLower(strings.TrimSpace(reading))
		if value == "" || containsString(readings, value) {
			continue
		}
		readings = append(readings, value)
	}
	if len(readings) == 0 {
		return []string{strings.ToLower(string(character))}
	}
	return readings
}

func prioritiseReadings(readings []string, preferred string) []string {
	ordered := make([]string, 0, len(readings)+1)
	ordered = append(ordered, preferred)
	for _, reading := range readings {
		if reading != preferred {
			ordered = append(ordered, reading)
		}
	}
	if len(ordered) > maxReadingsPerChar {
		ordered = ordered[:maxReadingsPerChar]
	}
	return ordered
}

func tokenizePinyinName(name string) []pinyinToken {
	tokens := make([]pinyinToken, 0)
	buffer := make([]rune, 0)
	flushBuffer := func() {
		if len(buffer) == 0 {
			return
		}
		value := strings.ToLower(string(buffer))
		firstRune, _ := utf8.DecodeRuneInString(value)
		tokens = append(tokens, pinyinToken{
			readings: []string{value},
			initials: []string{string(firstRune)},
			isHan:    false,
		})
		buffer = buffer[:0]
	}
	for _, character := range name {
		switch {
		case unicode.IsSpace(character):
			flushBuffer()
		case isHanCharacter(character):
			flushBuffer()
			readings := hanReadings(character)
			initials := make([]string, 0, len(readings))
			for _, reading := range readings {
				first, _ := utf8.DecodeRuneInString(reading)
				initials = append(initials, string(first))
			}
			tokens = append(tokens, pinyinToken{
				character: string(character),
				readings:  readings,
				initials:  initials,
				isHan:     true,
			})
		default:
			buffer = append(buffer, character)
		}
	}
	flushBuffer()
	applySurnameReadings(tokens)
	return tokens
}

func applySurnameReadings(tokens []pinyinToken) {
	if len(tokens) == 0 || !tokens[0].isHan {
		return
	}
	compound := ""
	if len(tokens) > 1 && tokens[1].isHan {
		compound = tokens[0].character + tokens[1].character
	}
	if readings, ok := compoundSurnameReadings[compound]; ok {
		tokens[0].readings = prioritiseReadings(tokens[0].readings, readings[0])
		tokens[1].readings = prioritiseReadings(tokens[1].readings, readings[1])
	} else {
		firstRune, _ := utf8.DecodeRuneInString(tokens[0].character)
		if preferred, ok := surnameReadings[firstRune]; ok {
			tokens[0].readings = prioritiseReadings(tokens[0].readings, preferred)
		}
	}
	limit := len(tokens)
	if limit > 2 {
		limit = 2
	}
	for index := 0; index < limit; index++ {
		if !tokens[index].isHan {
			continue
		}
		initials := make([]string, 0, len(tokens[index].readings))
		for _, reading := range tokens[index].readings {
			first, _ := utf8.DecodeRuneInString(reading)
			initials = append(initials, string(first))
		}
		tokens[index].initials = initials
	}
}

func buildVariants(tokens []pinyinToken, field string) []string {
	variants := []string{""}
	for _, token := range tokens {
		options := token.readings
		if field == "initials" {
			options = token.initials
		}
		expanded := make([]string, 0, len(variants)*len(options))
		seen := make(map[string]struct{}, len(variants)*len(options))
		for _, prefix := range variants {
			for _, option := range options {
				candidate := prefix + option
				if _, exists := seen[candidate]; exists {
					continue
				}
				seen[candidate] = struct{}{}
				expanded = append(expanded, candidate)
			}
		}
		if len(expanded) > maxPinyinVariants {
			expanded = expanded[:maxPinyinVariants]
		}
		variants = expanded
	}
	return variants
}

func joinVariantsWithLimit(variants []string, limit int) string {
	text := ""
	for _, variant := range variants {
		candidate := variant
		if text != "" {
			candidate = text + " " + variant
		}
		if utf8.RuneCountInString(candidate) > limit {
			break
		}
		text = candidate
	}
	return text
}

// BuildUserPinyin 返回姓名全拼与首字母的多音变体串，对齐 FastAPI pinyin.py 契约。
func BuildUserPinyin(name string) (string, string) {
	normalized := strings.TrimSpace(norm.NFKC.String(name))
	if normalized == "" {
		return "", ""
	}
	tokens := tokenizePinyinName(normalized)
	if len(tokens) == 0 {
		return "", ""
	}
	return joinVariantsWithLimit(buildVariants(tokens, "readings"), namePinyinMaxLength),
		joinVariantsWithLimit(buildVariants(tokens, "initials"), namePinyinInitialsMaxLength)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
