package auth

import "testing"

func TestNewToken(t *testing.T) {
	tok, err := NewToken(20)
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 20 {
		t.Fatalf("len = %d", len(tok))
	}
	for _, r := range tok {
		if !containsChar(tokenAlphabet, r) {
			t.Fatalf("bad char %q in %s", r, tok)
		}
	}
	tok2, _ := NewToken(20)
	if tok == tok2 {
		t.Fatal("tokens should differ")
	}
}

func containsChar(alphabet string, r rune) bool {
	for _, c := range alphabet {
		if c == r {
			return true
		}
	}
	return false
}
