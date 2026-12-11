package session

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// LooseEnd is what an agent's session left open (see the agent-integrations
// capability, "Loose ends"): its kind, the phrase found, "" when none, and
// when it was found, in UTC.
type LooseEnd struct {
	Kind string // LoosePending, LooseQuestion or LooseInterrupted
	Text string
	Time time.Time
}

// The kinds of a loose end.
const (
	LoosePending     = "pending"
	LooseQuestion    = "question"
	LooseInterrupted = "interrupted"
)

// LooseEndAgent is the only agent whose hooks find loose ends.
const LooseEndAgent = "claude"

// Glyph is the marker of a loose end of kind, "" for an unknown kind.
func Glyph(kind string) string {
	switch kind {
	case LoosePending:
		return MarkerPending
	case LooseQuestion:
		return MarkerWaiting
	case LooseInterrupted:
		return MarkerInterrupted
	}
	return ""
}

// tailRunes is how much of the end of a message Classify reads.
const tailRunes = 500

// phraseRunes is the longest text of a loose end.
const phraseRunes = 200

// pendingPhrases are matched folded (see fold) and as whole words.
var pendingPhrases = []string{
	// Spanish
	"queda pendiente", "quedan pendientes", "queda para después", "lo dejo para después",
	"dejo pendiente", "en un próximo paso", "en el próximo paso", "todavía falta",
	"falta hacer", "no llegué a",
	// English
	"left for later", "leave it for later", "i'll leave", "still to do", "still need to",
	"next step would be", "the next step is", "follow-up", "follow up", "remaining work",
	"not done yet",
}

// pendingWords are matched as they are, in capitals, and as whole words.
var pendingWords = []string{"TODO", "FIXME", "TBD"}

// negations cancel a pending phrase in the same sentence.
var negations = []string{
	"nada pendiente", "no queda nada", "no hay pendientes", "sin pendientes",
	"nothing left", "nothing pending", "no follow-up", "no remaining",
}

// Classify finds the loose end of a last message of an agent: its kind and
// its text, ok false when there is none. It reads no file and no clock.
func Classify(msg string) (kind, text string, ok bool) {
	tail := strings.TrimRightFunc(stripCode(msg), unicode.IsSpace)
	if n := utf8.RuneCountInString(tail); n > tailRunes {
		r := []rune(tail)
		tail = string(r[n-tailRunes:])
	}
	sents := sentences(tail)
	if isQuestion(tail) {
		for i := len(sents) - 1; i >= 0; i-- {
			if strings.HasSuffix(trimClosers(sents[i]), "?") {
				return LooseQuestion, Phrase(sents[i]), true
			}
		}
		for i := len(sents) - 1; i >= 0; i-- {
			if strings.Contains(sents[i], "?") {
				return LooseQuestion, Phrase(sents[i]), true
			}
		}
	}
	for i := len(sents) - 1; i >= 0; i-- {
		if pending(sents[i]) {
			return LoosePending, Phrase(sents[i]), true
		}
	}
	return "", "", false
}

// Phrase is s as the text of a loose end: every run of whitespace one
// space, trimmed, and at most 200 runes, the last one … when cut.
func Phrase(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= phraseRunes {
		return s
	}
	r := []rune(s)
	return string(r[:phraseRunes-1]) + "…"
}

// stripCode leaves out fenced code blocks, from a line that starts with
// three backticks to the next one or the end, and code spans, between two
// backticks on one line.
func stripCode(s string) string {
	var b strings.Builder
	fenced := false
	for _, line := range strings.SplitAfter(s, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		b.WriteString(stripSpans(line))
	}
	return b.String()
}

// stripSpans removes the text between pairs of backticks of a line,
// backticks included. An unpaired backtick stays.
func stripSpans(line string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(line, '`')
		if i < 0 {
			break
		}
		j := strings.IndexByte(line[i+1:], '`')
		if j < 0 {
			break
		}
		b.WriteString(line[:i])
		line = line[i+1+j+1:]
	}
	b.WriteString(line)
	return b.String()
}

// sentences splits tail at each line break and after each ., ! or ?
// followed by whitespace or the end, trimming each and leaving out the
// empty ones.
func sentences(tail string) []string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	r := []rune(tail)
	start := 0
	for i, c := range r {
		switch {
		case c == '\n':
			add(string(r[start:i]))
			start = i + 1
		case c == '.' || c == '!' || c == '?':
			if i+1 == len(r) || unicode.IsSpace(r[i+1]) {
				add(string(r[start : i+1]))
				start = i + 1
			}
		}
	}
	add(string(r[start:]))
	return out
}

// isQuestion reports whether tail ends with "?", ignoring trailing
// whitespace and closing marks, or has a "¿" with a "?" after it.
func isQuestion(tail string) bool {
	if strings.HasSuffix(trimClosers(tail), "?") {
		return true
	}
	if i := strings.Index(tail, "¿"); i >= 0 && strings.Contains(tail[i:], "?") {
		return true
	}
	return false
}

// trimClosers is s without the whitespace and closing marks at its end.
func trimClosers(s string) string {
	return strings.TrimRightFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("*_)\"'”»", r)
	})
}

// pending reports whether sentence has a pending phrase and no negation.
func pending(sentence string) bool {
	folded := fold(sentence)
	for _, n := range negations {
		if hasWords(folded, fold(n)) {
			return false
		}
	}
	for _, p := range pendingPhrases {
		if hasWords(folded, fold(p)) {
			return true
		}
	}
	for _, w := range pendingWords {
		if hasWords(sentence, w) {
			return true
		}
	}
	return false
}

// accents are the letters fold takes the accent off.
var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "’", "'")

// fold is s in lower case, without the accents of á é í ó ú ü, and with ’
// as '.
func fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}

// hasWords reports whether s contains phrase as whole words: not preceded
// or followed by a letter or a digit.
func hasWords(s, phrase string) bool {
	for off := 0; ; {
		i := strings.Index(s[off:], phrase)
		if i < 0 {
			return false
		}
		i += off
		j := i + len(phrase)
		before, _ := utf8.DecodeLastRuneInString(s[:i])
		after, _ := utf8.DecodeRuneInString(s[j:])
		if !wordRune(before) && !wordRune(after) {
			return true
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		off = i + size
	}
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
