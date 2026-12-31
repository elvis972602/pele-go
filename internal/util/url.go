package util

import (
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/svg"
)

const blankURL = "about:blank"

var (
	reInvalidProto   = jsstr.Regexp(`(?im)^([^\w]*)(javascript|data|vbscript)`)
	reHTMLDecEntity  = jsstr.Regexp(`&#(\w+);?`)
	reHTMLCtrlEntity = jsstr.Regexp(`(?i)&(newline|tab);`)
	reURLCtrl        = jsstr.Regexp(`[\x{0000}-\x{001f}\x{007f}-\x{009f}\x{2000}-\x{200d}\x{feff}\x{fffe}\x{ffff}]`)
	reURLScheme      = jsstr.Regexp(`(?im)^.+(:|&colon;)`)
	reWSEscape       = jsstr.Regexp(`(\\|%5[cC])((?:%(?:6[eE]|72|74))|[nrt])`)
	reSchemeName     = jsstr.Regexp(`(?i)^([a-z][a-z0-9+.-]*):`)
	reNetworkPath    = jsstr.Regexp(`^[\\/]{2}`)
)

func decodeURI(uri string) string {
	out, err := url.PathUnescape(uri)
	if err != nil || !utf8.ValidString(out) {
		return uri
	}
	return out
}

func unwrapURL(raw string, percent bool) (string, bool) {
	out := jsstr.Trim(raw)
	if percent {
		out = decodeURI(out)
	}
	for rounds := 0; ; {
		rounds++
		if rounds > 32 {
			return "", false
		}
		out = reURLCtrl.ReplaceAllString(out, "")
		out = reHTMLDecEntity.ReplaceAllStringFunc(out, func(m string) string {
			sub := reHTMLDecEntity.FindStringSubmatch(m)
			// String.fromCharCode keeps 16 bits, and takes what is no number for 0.
			n := jsstr.ToNumber(sub[1])
			if !(n < 1<<53) {
				n = 0
			}
			return string(rune(uint16(int64(n))))
		})
		out = reHTMLCtrlEntity.ReplaceAllString(out, "")
		out = reURLCtrl.ReplaceAllString(out, "")
		out = reWSEscape.ReplaceAllString(out, "")
		out = jsstr.Trim(out)
		if percent {
			out = decodeURI(out)
		}
		if !reURLCtrl.MatchString(out) && !reHTMLDecEntity.MatchString(out) && !reHTMLCtrlEntity.MatchString(out) && !reWSEscape.MatchString(out) {
			break
		}
	}
	return out, true
}

// SanitizeURL matches upstream src/util/url.ts sanitizeUrl().
func SanitizeURL(raw string) string {
	if raw == "" {
		return blankURL
	}
	decoded, ok1 := unwrapURL(raw, true)
	kept, ok2 := unwrapURL(raw, false)
	if !ok1 || !ok2 || decoded == "" || kept == "" {
		return blankURL
	}
	if decoded[0] == '.' || decoded[0] == '/' {
		return kept
	}
	scheme := reURLScheme.FindString(jsstr.TrimStart(decoded))
	if scheme == "" {
		return kept
	}
	protocol := strings.ToLower(jsstr.Trim(scheme))
	if reInvalidProto.MatchString(protocol) {
		return blankURL
	}
	normalized := strings.ReplaceAll(jsstr.TrimStart(kept), `\`, "/")
	if protocol == "mailto:" || strings.Contains(protocol, "://") {
		return normalized
	}
	if protocol == "http:" || protocol == "https:" {
		if u, ok := parseWebURL(normalized); ok {
			return u
		}
		return blankURL
	}
	return normalized
}

// SafeURL decodes entities and sanitizes raw.
func SafeURL(raw string) string {
	return SanitizeURL(entity.DecodeEntities(raw))
}

var (
	defaultLinkSchemes  = []string{"http", "https", "mailto", "tel"}
	defaultImageSchemes = []string{"http", "https"}
)

func schemeAllowed(raw string, schemes []string) bool {
	if reNetworkPath.MatchString(raw) {
		return false
	}
	m := reSchemeName.FindStringSubmatch(raw)
	if m == nil {
		return true
	}
	s := strings.ToLower(m[1])
	for _, a := range schemes {
		if a == s {
			return true
		}
	}
	return false
}

func allowURL(raw string, schemes []string) (string, bool) {
	decoded, ok := unwrapURL(raw, true)
	if !ok || !schemeAllowed(raw, schemes) || !schemeAllowed(decoded, schemes) {
		return "", false
	}
	return raw, true
}

// LinkURL checks whether raw is allowed as a hyperlink under opts.
func LinkURL(raw string, opts *core.Options) (string, bool) {
	if opts != nil && opts.Links != nil && !*opts.Links {
		return "", false
	}
	schemes := defaultLinkSchemes
	if opts != nil && opts.LinkSchemes != nil {
		schemes = opts.LinkSchemes
	}
	return allowURL(raw, schemes)
}

// ImageURL checks whether raw is allowed as an image source under opts.
func ImageURL(raw string, opts *core.Options) (string, bool) {
	if opts != nil && opts.Images != nil && !*opts.Images {
		return "", false
	}
	schemes := defaultImageSchemes
	if opts != nil && opts.ImageSchemes != nil {
		schemes = opts.ImageSchemes
	}
	return allowURL(raw, schemes)
}

// InternalLink reports whether an internal note link name is safe to emit.
func InternalLink(name string, opts *core.Options) bool {
	u := SanitizeURL(name)
	if u == blankURL {
		return false
	}
	if _, ok := LinkURL(u, opts); !ok {
		return false
	}
	var b strings.Builder
	for _, r := range name {
		if svg.IsInvalidXML(r) || r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		b.WriteRune(r)
	}
	seen := strings.TrimLeftFunc(b.String(), func(r rune) bool { return r >= 0 && r <= 0x20 })
	_, ok := LinkURL(seen, opts)
	return ok
}

// RelAttr returns ` rel="..."` for a link under opts.
func RelAttr(opts *core.Options) string {
	rel := "noopener"
	if opts != nil && opts.LinkRel != nil {
		rel = *opts.LinkRel
	}
	if rel == "" {
		return ""
	}
	return ` rel="` + svg.Esc(rel) + `"`
}

// Linked wraps body in an <a> element if url is permitted, recording the link in *links.
func Linked(body, rawURL, id string, links *[]core.LinkInfo, opts *core.Options, attrs string) string {
	href, ok := LinkURL(rawURL, opts)
	if !ok {
		return body
	}
	*links = append(*links, core.LinkInfo{ID: id, Href: href, Internal: false})
	return `<a href="` + svg.Esc(href) + `"` + attrs + RelAttr(opts) + `>` + body + `</a>`
}
