package jsstr

import "testing"

func TestRegexpSpace(t *testing.T) {
	space, class := Regexp(`^\s$`), Regexp(`^[\s]$`)
	other, otherClass := Regexp(`^\S$`), Regexp(`^[\S]$`)
	any, inverse := Regexp(`(?i)^[\s\S]$`), Regexp(`(?i)^[^\S\n]$`)
	for r := rune(0); r <= 0x10ffff; r++ {
		if r == 0xd800 {
			r = 0xe000
		}
		if r > 0x3100 && r < 0xfe00 || r > 0x10100 && r < 0x10fff0 {
			continue
		}
		s, want := string(r), IsSpace(r)
		if space.MatchString(s) != want || class.MatchString(s) != want || other.MatchString(s) == want ||
			otherClass.MatchString(s) == want || !any.MatchString(s) || inverse.MatchString(s) != (want && r != '\n') {
			t.Fatalf("%U is classified wrongly, want space = %v", r, want)
		}
	}
}

func TestRegexpDot(t *testing.T) {
	dot, literal := Regexp(`^.$`), Regexp(`^[.]\.$`)
	for _, r := range "\n\r\u2028\u2029" {
		if dot.MatchString(string(r)) {
			t.Errorf("the dot matches %U", r)
		}
	}
	if !dot.MatchString("\u0085") || !dot.MatchString("😀") || !literal.MatchString("..") || literal.MatchString("aa") {
		t.Error("the dot is taken for another")
	}
}
