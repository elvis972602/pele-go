package util

import "testing"

// The second of each pair is what new URL(first).toString() gives in Node, or
// "" where it throws.
var webURLs = [][2]string{
	{"https://www.github.com", "https://www.github.com/"},
	{"https:mermaid.js.org/a", "https://mermaid.js.org/a"},
	{"https:///x.org//b", "https://x.org//b"},
	{"HTTPS://Example.COM/A b", "https://example.com/A%20b"},
	{"https://e.com/a/../b/./c/..", "https://e.com/b/"},
	{"https://e.com/%2e%2E/x", "https://e.com/x"},
	{"https://e.com/a[b]|c^d{e}`", "https://e.com/a[b]|c%5Ed%7Be%7D%60"},
	{"https://e.com/路徑?q=中'\"#片 段`", "https://e.com/%E8%B7%AF%E5%BE%91?q=%E4%B8%AD%27%22#%E7%89%87%20%E6%AE%B5%60"},
	{"https://e.com/%zz%", "https://e.com/%zz%"},
	{"https://user;x@e.com/", "https://user%3Bx@e.com/"},
	{"https://例え.jp/", "https://xn--r8jz45g.jp/"},
	{"https://bücher.example", "https://xn--bcher-kva.example/"},
	{"https://www.github.comı", "https://www.github.xn--com-lua/"},
	{"https://ｅｘ．com", "https://ex.com/"},
	{"https://e。com", "https://e.com/"},
	{"https://mermaid-->.js.org/x", ""},
	{"https://a b.com", ""},
	{"https://1.2", "https://1.0.0.2/"},
	{"https://0x7f.1/", "https://127.0.0.1/"},
	{"https://256", "https://0.0.1.0/"},
	{"https://1.2.3.4.5", ""},
	{"https://1.2.3.999", ""},
	{"https://4294967296", ""},
	{"https://e.com.", "https://e.com./"},
	{"https://e%41.com", "https://ea.com/"},
	{"https://e%2f.com", ""},
	{"https://", ""},
	{"https://?x", ""},
	{"https://e.com?x#", "https://e.com/?x#"},
	{"https://e.com/a//b/", "https://e.com/a//b/"},
	{"https://e.com/..", "https://e.com/"},
	{"https://faß.de", "https://xn--fa-hia.de/"},
	{"https://😀.com", "https://xn--e28h.com/"},
	{"https://中文標籤.com/", "https://xn--fiq228ckhdh3x.com/"},
	{"https://a.09/", ""},
	{"https://e.com/a/.", "https://e.com/a/"},
	{"https://РР.рф", "https://xn--p1aa.xn--p1ai/"},
}

func TestParseWebURL(t *testing.T) {
	for _, tc := range webURLs {
		if got, ok := parseWebURL(tc[0]); got != tc[1] || ok != (tc[1] != "") {
			t.Errorf("parseWebURL(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}
}
