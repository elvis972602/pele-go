package util

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

// parseWebURL normalizes an http or https URL as the URL class of a browser
// does, which net/url does not: any number of slashes may follow the scheme,
// dot segments are resolved, and an invalid host is refused. The caller has
// removed control characters and turned backslashes into slashes.
func parseWebURL(raw string) (string, bool) {
	colon := strings.IndexByte(raw, ':')
	if colon < 0 {
		return "", false
	}
	scheme := strings.ToLower(raw[:colon])
	rest := strings.TrimLeft(raw[colon+1:], "/")
	end := len(rest)
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		end = i
	}
	authority, rest := rest[:end], rest[end:]
	user := ""
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		if user = percentEncode(authority[:at], "\"#<>?`{}/;=@[]^|"); user != "" {
			user += "@"
		}
		authority = authority[at+1:]
	}
	host, ok := webHost(authority)
	if !ok {
		return "", false
	}

	fragment, query := "", ""
	if i := strings.IndexByte(rest, '#'); i >= 0 {
		rest, fragment = rest[:i], "#"+percentEncode(rest[i+1:], " \"<>`")
	}
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, query = rest[:i], "?"+percentEncode(rest[i+1:], " \"#<>'")
	}
	var path []string
	segments := strings.Split(strings.TrimPrefix(rest, "/"), "/")
	for i, segment := range segments {
		last := i == len(segments)-1
		switch strings.ReplaceAll(strings.ToLower(segment), "%2e", ".") {
		case ".":
		case "..":
			path = path[:max(0, len(path)-1)]
		default:
			path = append(path, percentEncode(segment, " \"#<>?^`{}"))
			continue
		}
		if last {
			path = append(path, "")
		}
	}
	return scheme + "://" + user + host + "/" + strings.Join(path, "/") + query + fragment, true
}

// percentEncode escapes controls, everything past ASCII and the bytes in set.
// Percent signs are left alone.
func percentEncode(s, set string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 || c > 0x7e || strings.IndexByte(set, c) >= 0 {
			b.WriteString(string([]byte{'%', hex[c>>4], hex[c&15]}))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func webHost(raw string) (string, bool) {
	var decoded strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] == '%' && i+2 < len(raw) {
			if v, err := strconv.ParseUint(raw[i+1:i+3], 16, 8); err == nil {
				decoded.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		decoded.WriteByte(raw[i])
	}
	name := decoded.String()
	if !utf8.ValidString(name) {
		return "", false
	}
	// The common part of the mapping for international names. The full tables
	// also fold compatibility characters, which are not worth their size here.
	name = strings.Map(func(r rune) rune {
		switch {
		case r == 0xad || r == 0x200b || r == 0x2060 || r == 0xfeff || r >= 0xfe00 && r <= 0xfe0f:
			return -1
		case r == 0x3002 || r == 0xff61:
			return '.'
		case r >= 0xff01 && r <= 0xff5e:
			r -= 0xfee0
		}
		return unicode.ToLower(r)
	}, name)
	labels := strings.Split(name, ".")
	for i, label := range labels {
		for _, r := range label {
			if r <= ' ' || r == 0x7f || r < utf8.RuneSelf && strings.ContainsRune("#/:<>?@[\\]^|%", r) || jsstr.IsSpace(r) {
				return "", false
			}
		}
		if !isASCII(label) {
			labels[i] = "xn--" + punycode(label)
		}
	}
	name = strings.Join(labels, ".")
	if name == "" {
		return "", false
	}
	if labels[len(labels)-1] == "" && len(labels) > 1 {
		labels = labels[:len(labels)-1]
	}
	if last := labels[len(labels)-1]; last != "" && (strings.Trim(last, "0123456789") == "" || validIPv4Part(last)) {
		return ipv4(labels)
	}
	return name, true
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func ipv4Part(s string) (uint64, bool) {
	base := 10
	if strings.HasPrefix(s, "0x") {
		s, base = s[2:], 16
	} else if len(s) > 1 && s[0] == '0' {
		s, base = s[1:], 8
	}
	if s == "" {
		return 0, base == 16
	}
	v, err := strconv.ParseUint(s, base, 64)
	return v, err == nil && s[0] != '+'
}

func validIPv4Part(s string) bool {
	_, ok := ipv4Part(s)
	return ok
}

// ipv4 reads an address of one to four numbers, the last of which fills the rest.
func ipv4(parts []string) (string, bool) {
	if len(parts) > 4 {
		return "", false
	}
	var address uint64
	for i, part := range parts {
		v, ok := ipv4Part(part)
		if !ok {
			return "", false
		}
		if i < len(parts)-1 {
			if v > 255 {
				return "", false
			}
			address |= v << (8 * (3 - i))
		} else if v >= 1<<(8*(4-i)) {
			return "", false
		} else {
			address |= v
		}
	}
	out := make([]string, 4)
	for i := range out {
		out[i] = strconv.Itoa(int(address >> (8 * (3 - i)) & 255))
	}
	return strings.Join(out, "."), true
}

// punycode encodes a label by RFC 3492, without the "xn--" before it.
func punycode(label string) string {
	const base, tMin, tMax, skew, damp = 36, 1, 26, 38, 700
	runes := []rune(label)
	var out []byte
	for _, r := range runes {
		if r < utf8.RuneSelf {
			out = append(out, byte(r))
		}
	}
	basic := len(out)
	handled := basic
	if basic > 0 {
		out = append(out, '-')
	}
	n, delta, bias := rune(0x80), 0, 72
	for handled < len(runes) {
		next := rune(math.MaxInt32)
		for _, r := range runes {
			if r >= n && r < next {
				next = r
			}
		}
		delta += int(next-n) * (handled + 1)
		n = next
		for _, r := range runes {
			if r < n {
				delta++
			}
			if r != n {
				continue
			}
			q := delta
			for k := base; ; k += base {
				t := min(max(k-bias, tMin), tMax)
				if q < t {
					break
				}
				out = append(out, punyDigit(t+(q-t)%(base-t)))
				q = (q - t) / (base - t)
			}
			out = append(out, punyDigit(q))
			if handled == basic {
				delta /= damp
			} else {
				delta /= 2
			}
			delta += delta / (handled + 1)
			k := 0
			for delta > (base-tMin)*tMax/2 {
				delta /= base - tMin
				k += base
			}
			bias = k + (base-tMin+1)*delta/(delta+skew)
			delta = 0
			handled++
		}
		delta++
		n++
	}
	return string(out)
}

func punyDigit(d int) byte {
	if d < 26 {
		return byte('a' + d)
	}
	return byte('0' + d - 26)
}
