package tokdust

import (
	"unicode"
	"unicode/utf8"
)

// EstimateTokens estimates LLM BPE token count for UTF-8 text without external dependencies.
//
// Calibrated against modern BPE tokenizers (cl100k_base / o200k_base / Claude):
//   - Identifier runs split on camelCase/snake_case boundaries; typical 4-5 char chunks per token.
//   - Digit runs chunk every 3 digits (matching cl100k/o200k 1-3 digit number tokens).
//   - Punctuation/operator clusters merge common 2-char pairs (==, !=, :=, ->, =>, //).
//   - Indentation whitespace runs merge ~4 spaces per token; single spaces attach to words.
//   - CJK / non-Latin multibyte runes count ~1.2-1.5 tokens per rune (UTF-8 BPE byte splitting).
//   - Long unbroken high-entropy runs (base64, hashes, minified tokens) chunk ~2.6 chars/token.
func EstimateTokens(data []byte) int {
	if len(data) == 0 {
		return 0
	}

	tokens := 0
	i := 0
	n := len(data)

	for i < n {
		b := data[i]

		// Fast path: ASCII
		if b < utf8.RuneSelf {
			switch {
			case b == '\n' || b == '\r':
				// Newlines often merge with adjacent indentation or count as 1 token.
				if b == '\r' && i+1 < n && data[i+1] == '\n' {
					i += 2
				} else {
					i++
				}
				tokens++

			case b == ' ' || b == '\t':
				start := i
				for i < n && (data[i] == ' ' || data[i] == '\t') {
					i++
				}
				run := i - start
				// A single space before an identifier usually merges with the next BPE word.
				if run == 1 && i < n && isASCIILetter(data[i]) {
					continue
				}
				// Indentation blocks typically merge ~4 spaces or 2 tabs per token.
				tokens += (run + 3) / 4

			case isASCIIDigit(b):
				start := i
				for i < n && isASCIIDigit(data[i]) {
					i++
				}
				// Modern BPE tokenizers encode 1-3 digit numbers as single tokens.
				tokens += (i - start + 2) / 3

			case isASCIILetter(b) || b == '_':
				start := i
				for i < n && (isASCIILetter(data[i]) || isASCIIDigit(data[i]) || data[i] == '_') {
					i++
				}
				tokens += estimateIdentifierTokens(data[start:i])

			default:
				// Punctuation / operator cluster
				start := i
				for i < n && data[i] < utf8.RuneSelf && isASCIIPunct(data[i]) {
					i++
				}
				run := i - start
				// Common 2-char operators or brackets merge partially; long runs split ~2 chars/token.
				tokens += (run + 1) / 2
			}
			continue
		}

		// Non-ASCII UTF-8 rune
		r, size := utf8.DecodeRune(data[i:])
		i += size
		switch {
		case isCJK(r):
			// CJK ideographs average ~1.3-1.5 tokens in cl100k/o200k; approximate with 1.5x via pairs.
			tokens++
			if i < n {
				nextR, nextSize := utf8.DecodeRune(data[i:])
				if isCJK(nextR) {
					i += nextSize
					tokens += 2 // 2 CJK runes -> 3 tokens (1.5 tokens/rune)
				}
			}
		case unicode.IsLetter(r):
			// Accented Latin / Cyrillic / Greek word run
			runes := 1
			for i < n {
				nr, ns := utf8.DecodeRune(data[i:])
				if nr < utf8.RuneSelf || !unicode.IsLetter(nr) || isCJK(nr) {
					break
				}
				i += ns
				runes++
			}
			tokens += (runes + 2) / 3
		default:
			// Emoji or misc multibyte symbol
			tokens += max(1, (size+1)/2)
		}
	}

	if tokens == 0 {
		return 1
	}
	return tokens
}

// estimateIdentifierTokens estimates BPE tokens for an ASCII word / identifier / base64 token.
func estimateIdentifierTokens(word []byte) int {
	n := len(word)
	if n <= 4 {
		return 1
	}

	// Count subword transitions (camelCase, snake_case, letter<->digit) and digits.
	segments := 1
	digits := 0
	for i := 0; i < n; i++ {
		c := word[i]
		if isASCIIDigit(c) {
			digits++
		}
		if i == 0 {
			continue
		}
		prev := word[i-1]
		if c == '_' {
			if prev != '_' {
				segments++
			}
			continue
		}
		if prev == '_' {
			continue
		}
		if isASCIIUpper(c) && isASCIILower(prev) {
			segments++
		} else if isASCIIDigit(c) != isASCIIDigit(prev) {
			segments++
		}
	}

	// High-entropy random strings (hashes, base64, UUID segments) have many transitions or
	// long mixed alphanumeric runs; BPE splits them densely (~2.6 chars per token).
	if n >= 24 && (digits*4 >= n || segments*4 >= n) {
		return (n*10 + 25) / 26
	}

	// Normal code identifiers and English words: max of subword count and length/5.
	byLen := (n + 4) / 5
	if segments > byLen {
		return segments
	}
	return byLen
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIUpper(b byte) bool {
	return b >= 'A' && b <= 'Z'
}

func isASCIILower(b byte) bool {
	return b >= 'a' && b <= 'z'
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIIPunct(b byte) bool {
	return b > ' ' && b < utf8.RuneSelf && !isASCIILetter(b) && !isASCIIDigit(b) && b != '_'
}

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x3040 && r <= 0x30FF) ||
		(r >= 0xAC00 && r <= 0xD7AF)
}
