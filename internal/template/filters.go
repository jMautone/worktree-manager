package template

import (
	"crypto/sha256"
	"hash/fnv"
	"strconv"
	"strings"
)

// CodenameMaxWords is the most words codename(n) takes.
const CodenameMaxWords = 8

// HashPort turns s into a TCP port from 10000 to 19999: 10000 plus the
// 32-bit FNV-1a hash of s's UTF-8 bytes modulo 10000. The same text gives
// the same port on every OS and in every version, so a dev server started
// with {branch|hash_port} keeps its port.
func HashPort(s string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return strconv.Itoa(10000 + int(h.Sum32()%10000))
}

// Codename turns s into n words joined with -: n-1 adjectives and a noun,
// chosen by the bytes of the SHA-256 digest of s, byte i for the word at
// position i. An adjective already chosen is replaced by the next one of
// the list, wrapping around, that was not. n is from 1 to
// CodenameMaxWords; Parse has checked it.
func Codename(s string, n int) string {
	d := sha256.Sum256([]byte(s))
	words := make([]string, 0, n)
	used := map[int]bool{}
	for i := 0; i < n-1; i++ {
		k := int(d[i])
		for used[k] {
			k = (k + 1) % len(adjectives)
		}
		used[k] = true
		words = append(words, adjectives[k])
	}
	words = append(words, nouns[d[n-1]])
	return strings.Join(words, "-")
}
