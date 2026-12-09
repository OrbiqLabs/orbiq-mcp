// Package synth turns editor content into engine calls: chunking, queueing, joining.
package synth

import (
	"regexp"
	"strings"
	"unicode"
)

// The engine caps one call at 512 DAC frames (~23.8 s). Chunks target ~15 s of speech so a
// slow, expressive read never hits the cap. Weighted length: CJK/kana count ~2.4x latin chars.
const chunkBudget = 220.0

// HasCJK reports whether s contains any Han, Hiragana, Katakana, or Hangul rune.
func HasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) {
			return true
		}
	}
	return false
}

func weight(r rune) float64 {
	switch {
	case unicode.Is(unicode.Han, r), unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r), unicode.Is(unicode.Hangul, r):
		return 2.4
	case unicode.IsSpace(r):
		return 0.5
	}
	return 1
}

func textWeight(s string) float64 {
	var w float64
	inTag := false
	for _, r := range s {
		// Direction tags like [excited] or <whisper> are not spoken.
		switch r {
		case '[', '<':
			inTag = true
		case ']', '>':
			inTag = false
			continue
		}
		if !inTag {
			w += weight(r)
		}
	}
	return w
}

var leadingTag = regexp.MustCompile(`^\s*(\[[^\]]{1,80}\])`)

// sentences splits after terminal punctuation (latin + CJK) and newlines.
func sentences(s string) []string {
	var out []string
	var cur strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		cur.WriteRune(r)
		end := false
		switch r {
		case '\n':
			end = true
		case '。', '！', '？', '…':
			end = true
		case '.', '!', '?':
			// "...", "?!" stay together; split when the next rune is a space/quote/end.
			if i+1 >= len(rs) || unicode.IsSpace(rs[i+1]) {
				end = true
			}
		}
		if end {
			// keep closing quotes/brackets with the sentence
			for i+1 < len(rs) && strings.ContainsRune(`"'”’」』)]`, rs[i+1]) {
				i++
				cur.WriteRune(rs[i])
			}
			if t := strings.TrimSpace(cur.String()); t != "" {
				out = append(out, t)
			}
			cur.Reset()
		}
	}
	if t := strings.TrimSpace(cur.String()); t != "" {
		out = append(out, t)
	}
	return out
}

// splitLong breaks one oversized sentence at commas, then at spaces.
func splitLong(s string) []string {
	if textWeight(s) <= chunkBudget {
		return []string{s}
	}
	var parts []string
	var cur strings.Builder
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			parts = append(parts, t)
		}
		cur.Reset()
	}
	for _, r := range s {
		cur.WriteRune(r)
		if textWeight(cur.String()) >= chunkBudget*0.6 && strings.ContainsRune(",，、;；:：", r) {
			flush()
		} else if textWeight(cur.String()) >= chunkBudget && unicode.IsSpace(r) {
			flush()
		} else if textWeight(cur.String()) >= chunkBudget*1.3 {
			flush() // no break opportunity (unspaced CJK): hard cut
		}
	}
	flush()
	return parts
}

// Chunk packs sentences into engine-sized chunks. A leading direction tag such as
// "[whispers]" is carried into following chunks that do not open with their own tag,
// so the delivery stays consistent across chunk boundaries.
func Chunk(text string) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return nil
	}
	var units []string
	for _, s := range sentences(text) {
		units = append(units, splitLong(s)...)
	}
	var chunks []string
	var cur strings.Builder
	var curW float64
	for _, u := range units {
		w := textWeight(u)
		if cur.Len() > 0 && curW+w > chunkBudget {
			chunks = append(chunks, cur.String())
			cur.Reset()
			curW = 0
		}
		if cur.Len() > 0 {
			cur.WriteByte(' ')
		}
		cur.WriteString(u)
		curW += w
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	if m := leadingTag.FindStringSubmatch(chunks[0]); m != nil {
		for i := 1; i < len(chunks); i++ {
			if !leadingTag.MatchString(chunks[i]) {
				chunks[i] = m[1] + " " + chunks[i]
			}
		}
	}
	return chunks
}
