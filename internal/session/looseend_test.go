package session_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jMautone/worktree-manager/internal/session"
)

func TestClassify(t *testing.T) {
	const fence = "```"
	tests := []struct {
		name, msg  string
		kind, text string
	}{
		// The scenarios of "Loose ends".
		{"promise in Spanish", "Ya migré la tabla de clientes. Queda pendiente el test de expiración del token.",
			"pending", "Queda pendiente el test de expiración del token."},
		{"promise in English", "The cart now keeps the yerba order. Next step would be wiring the cache.",
			"pending", "Next step would be wiring the cache."},
		{"TODO in capitals", "Dejé un TODO en auth.go para el refresh.", "pending", "Dejé un TODO en auth.go para el refresh."},
		{"todo in lower case", "Ya está todo listo para el deploy.", "", ""},
		{"negation", "Terminé la migración. No queda nada pendiente.", "", ""},
		{"question and promise", "Queda pendiente el test de expiración. ¿Lo hago ahora?", "question", "¿Lo hago ahora?"},
		{"question in English", "I found two price lists for Mate & Co. Should I keep the newer one?", "question", "Should I keep the newer one?"},
		{"code left out", "Listo, quedó así:\n" + fence + "go\n// TODO: borrar\n" + fence + "\n", "", ""},
		{"phrase out of the tail", "Queda pendiente el test. " + strings.Repeat("Listo el cambio en el carrito. ", 20), "", ""},

		// Questions.
		{"closing marks", "¿Querés que **borre las notas**?**", "question", "¿Querés que **borre las notas**?**"},
		{"question then a sentence", "¿Sigo con el carrito? Mientras tanto dejé listo el login.", "question", "¿Sigo con el carrito?"},
		{"question mark without space", "¿Seguro?Sí, dale.", "question", "¿Seguro?Sí, dale."},
		{"question in code", "Probá con:\n" + fence + "\nwhy?\n" + fence + "\nListo.", "", ""},
		{"question in a code span", "Usá `x ?? y`.", "", ""},
		{"question line", "Opciones:\n- A\n- B\n¿Cuál preferís?\n", "question", "¿Cuál preferís?"},

		// Pending phrases.
		{"capitals", "QUEDA PENDIENTE el deploy.", "pending", "QUEDA PENDIENTE el deploy."},
		{"no accents", "Lo dejo para despues.", "pending", "Lo dejo para despues."},
		{"curly apostrophe", "I’ll leave the migration for tomorrow.", "pending", "I’ll leave the migration for tomorrow."},
		{"FIXME", "Hay un FIXME en cart.go.", "pending", "Hay un FIXME en cart.go."},
		{"TBD", "El precio final es TBD.", "pending", "El precio final es TBD."},
		{"not a whole word", "We are follow-uping tomorrow.", "", ""},
		{"TODOS", "TODOS los tests pasan.", "", ""},
		{"nothing left", "Done, nothing left to do.", "", ""},
		{"no follow-up", "No follow-up needed.", "", ""},
		{"last pending sentence", "Queda pendiente el cache. Listo el login. Todavía falta el deploy.\nNada más.", "pending", "Todavía falta el deploy."},
		{"unclosed fence", "Te dejo esto.\n" + fence + "\nTODO: x\n", "", ""},
		{"empty", "", "", ""},
	}
	for _, p := range []string{
		"queda pendiente", "quedan pendientes", "queda para después", "lo dejo para después", "dejo pendiente",
		"en un próximo paso", "en el próximo paso", "todavía falta", "falta hacer", "no llegué a",
		"left for later", "leave it for later", "i'll leave", "still to do", "still need to", "next step would be",
		"the next step is", "follow-up", "follow up", "remaining work", "not done yet",
	} {
		msg := "Listo. Y " + p + " lo del cache."
		tests = append(tests, struct{ name, msg, kind, text string }{"phrase " + p, msg, "pending", "Y " + p + " lo del cache."})
	}
	for _, tt := range tests {
		kind, text, ok := session.Classify(tt.msg)
		if ok != (tt.kind != "") || kind != tt.kind || text != tt.text {
			t.Errorf("%s: Classify = %q, %q, %v; want %q, %q", tt.name, kind, text, ok, tt.kind, tt.text)
		}
	}
}

func TestClassifyMultibyteTail(t *testing.T) {
	// 499 runes after the phrase, each two bytes: the phrase is 22 runes, so
	// it is out of the 500-rune tail although the tail is over 500 bytes.
	msg := "queda pendiente esto. " + strings.Repeat("ñ", 490)
	if _, _, ok := session.Classify(msg); ok {
		t.Error("phrase out of the tail found")
	}
	msg = "Queda pendiente esto. " + strings.Repeat("ñ", 470)
	if kind, _, _ := session.Classify(msg); kind != session.LoosePending {
		t.Errorf("kind = %q, want pending", kind)
	}
}

func TestPhrase(t *testing.T) {
	if got := session.Phrase("  a \n\t b  "); got != "a b" {
		t.Errorf("Phrase = %q", got)
	}
	long := strings.Repeat("é", 250)
	got := session.Phrase(long)
	if utf8.RuneCountInString(got) != 200 || !strings.HasSuffix(got, "…") {
		t.Errorf("Phrase of 250 runes = %d runes, %q", utf8.RuneCountInString(got), got[len(got)-6:])
	}
	if got := session.Phrase(strings.Repeat("a", 200)); got != strings.Repeat("a", 200) {
		t.Error("Phrase cut 200 runes")
	}
}

func TestGlyph(t *testing.T) {
	for kind, want := range map[string]string{
		session.LoosePending: "⏸️", session.LooseQuestion: "💬", session.LooseInterrupted: "✂️", "x": "",
	} {
		if got := session.Glyph(kind); got != want {
			t.Errorf("Glyph(%q) = %q, want %q", kind, got, want)
		}
	}
}
