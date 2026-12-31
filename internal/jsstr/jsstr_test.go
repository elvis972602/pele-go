package jsstr

import "testing"

func TestQuote(t *testing.T) {
	for s, want := range map[string]string{
		"":                   `""`,
		`a"b\c/`:             `"a\"b\\c/"`,
		"\b\f\n\r\t":         `"\b\f\n\r\t"`,
		"\x00\v\x1f\x7f":     "\"\\u0000\\u000b\\u001f\x7f\"",
		"<&>é中😀\u2028\u2029": "\"<&>é中😀\u2028\u2029\"",
	} {
		if got := Quote(s); got != want {
			t.Errorf("Quote(%q) = %s, want %s", s, got, want)
		}
	}
}
