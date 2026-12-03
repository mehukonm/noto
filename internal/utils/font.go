package utils

import (
	"strings"
	"unicode"
)

var smallCapsLetters = []string{
	"ᴧ", "ʙ", "ᴄ", "ᴅ", "є", "ғ", "ɢ", "ʜ", "ɪ", "ᴊ", "ᴋ", "ʟ", "ᴍ",
	"η", "σ", "ᴘ", "ǫ", "ʀ", "s", "ᴛ", "ᴜ", "ᴠ", "ᴡ", "x", "ʏ", "ᴢ",
}

// SC converts plain text to the small-caps font used across the bot.
// Only pass plain labels (never HTML markup).
func SC(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteString(smallCapsLetters[r-'a'])
		case r >= 'A' && r <= 'Z':
			b.WriteString(smallCapsLetters[r-'A'])
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fancyMap is Kavya's small-caps table (same glyphs as smallCapsLetters).
var fancyMap = map[rune]rune{
	'a': 'ᴧ', 'b': 'ʙ', 'c': 'ᴄ', 'd': 'ᴅ', 'e': 'є', 'f': 'ғ', 'g': 'ɢ',
	'h': 'ʜ', 'i': 'ɪ', 'j': 'ᴊ', 'k': 'ᴋ', 'l': 'ʟ', 'm': 'ᴍ', 'n': 'η',
	'o': 'σ', 'p': 'ᴘ', 'q': 'ǫ', 'r': 'ʀ', 's': 's', 't': 'ᴛ', 'u': 'ᴜ',
	'v': 'ᴠ', 'w': 'ᴡ', 'x': 'x', 'y': 'ʏ', 'z': 'ᴢ',
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Fancy converts ASCII letters to the Kavya small-caps font. HTML tags, entities,
// {placeholders}, /commands, @mentions, URLs, <code>/<pre> and <a> link text are
// left untouched, so markup and names keep working.
func Fancy(text string) string {
	rs := []rune(text)
	n := len(rs)
	var b strings.Builder
	inCode, inLink := false, false

	for i := 0; i < n; {
		r := rs[i]
		switch {
		case r == '<':
			j := i
			for j < n && rs[j] != '>' {
				j++
			}
			end := min(j+1, n)
			tag := strings.ToLower(string(rs[i:end]))
			switch {
			case strings.HasPrefix(tag, "<code"), strings.HasPrefix(tag, "<pre"):
				inCode = true
			case strings.HasPrefix(tag, "</code"), strings.HasPrefix(tag, "</pre"):
				inCode = false
			case strings.HasPrefix(tag, "<a "), strings.HasPrefix(tag, "<a>"):
				inLink = true
			case strings.HasPrefix(tag, "</a"):
				inLink = false
			}
			b.WriteString(string(rs[i:end]))
			i = end

		case inCode || inLink:
			b.WriteRune(r)
			i++

		case r == '&':
			j := i
			for j < n && j-i < 10 && rs[j] != ';' && !unicode.IsSpace(rs[j]) {
				j++
			}
			if j < n && rs[j] == ';' {
				b.WriteString(string(rs[i : j+1]))
				i = j + 1
			} else {
				b.WriteRune(r)
				i++
			}

		case r == '{':
			j := i
			for j < n && rs[j] != '}' {
				j++
			}
			end := min(j+1, n)
			b.WriteString(string(rs[i:end]))
			i = end

		case (r == 'h' || r == 't') && (strings.HasPrefix(string(rs[i:min(i+8, n)]), "https://") ||
			strings.HasPrefix(string(rs[i:min(i+7, n)]), "http://") ||
			strings.HasPrefix(string(rs[i:min(i+6, n)]), "tg://")):
			j := i
			for j < n && !unicode.IsSpace(rs[j]) && rs[j] != '<' && rs[j] != '"' {
				j++
			}
			b.WriteString(string(rs[i:j]))
			i = j

		case r == '/' && i+1 < n && isWordRune(rs[i+1]) && (i == 0 || (!isWordRune(rs[i-1]) && rs[i-1] != '/')):
			j := i + 1
			for j < n && isWordRune(rs[j]) {
				j++
			}
			b.WriteString(string(rs[i:j]))
			i = j

		case r == '@' && i+1 < n && isWordRune(rs[i+1]):
			j := i + 1
			for j < n && isWordRune(rs[j]) {
				j++
			}
			b.WriteString(string(rs[i:j]))
			i = j

		default:
			if m, ok := fancyMap[unicode.ToLower(r)]; ok && r < 128 {
				b.WriteRune(m)
			} else {
				b.WriteRune(r)
			}
			i++
		}
	}
	return b.String()
}
