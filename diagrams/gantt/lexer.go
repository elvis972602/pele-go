package gantt

import (
	"regexp"
	"strings"

	"github.com/elvis972602/pele-go/internal/jsstr"
)

type tokens struct {
	types  []int
	texts  []string
	starts []int
}

const (
	sINITIAL = iota
	sAccTitle
	sAccDescr
	sAccDescrMultiline
	sHref
	sCallbackName
	sCallbackArgs
	sClick
)

var (
	reAccTitle   = jsstr.Regexp(`(?i)^accTitle\s*:\s*`)
	reAccDescr   = jsstr.Regexp(`(?i)^accDescr\s*:\s*`)
	reAccDescrML = jsstr.Regexp(`(?i)^accDescr\s*\{\s*`)
	reHref       = jsstr.Regexp(`(?i)^href\s+"`)
	reCall       = jsstr.Regexp(`(?i)^call\s+`)
	reClick      = jsstr.Regexp(`(?i)^click\s+`)
	reEmptyCall  = jsstr.Regexp(`^\(\s*\)`)
	reWeekday    = jsstr.Regexp(`(?i)^weekday\s+(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	reWeekend    = jsstr.Regexp(`(?i)^weekend\s+(?:(friday)|saturday)\b`)
	reDateTok    = jsstr.Regexp(`^\d\d\d\d-\d\d-\d\d\b`)
	reBareTitle  = jsstr.Regexp(`(?i)^title[^\S\r\n]*(?:[\r\n]|$)`)
)

var dayList = [7]string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

type kwRule struct {
	re  *regexp.Regexp
	typ int
}

var kwRules = map[byte][]kwRule{
	'a': {
		{jsstr.Regexp(`(?i)^axisFormat\s[^#\n;]+`), tAxisFormat},
		{jsstr.Regexp(`(?i)^accDescription\s[^#\n;]+`), tAccDescription},
	},
	'g': {
		{jsstr.Regexp(`(?i)^gantt\b`), tGantt},
	},
	'd': {
		{jsstr.Regexp(`(?i)^dateFormat\s[^#\n;]+`), tDateFormat},
	},
	'i': {
		{jsstr.Regexp(`(?i)^inclusiveEndDates\b`), tInclusiveEndDates},
		{jsstr.Regexp(`(?i)^includes\s[^#\n;]+`), tIncludes},
	},
	't': {
		{jsstr.Regexp(`(?i)^topAxis\b`), tTopAxis},
		{jsstr.Regexp(`(?i)^tickInterval\s[^#\n;]+`), tTickInterval},
		{jsstr.Regexp(`(?i)^todayMarker\s[^\n;]+`), tTodayMarker},
		{jsstr.Regexp(`(?i)^title[^\S\r\n][^\n]+`), tTitle},
	},
	'e': {
		{jsstr.Regexp(`(?i)^excludes\s[^#\n;]+`), tExcludes},
	},
	's': {
		{jsstr.Regexp(`(?i)^section\s[^\n]+`), tSection},
	},
}

func matchLen(re *regexp.Regexp, s string) int {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return -1
	}
	return loc[1]
}

func tokenize(src string) tokens {
	n := len(src)
	var tok tokens
	state := sINITIAL
	p := 0

	emit := func(typ, s, e int) {
		tok.types = append(tok.types, typ)
		tok.texts = append(tok.texts, src[s:e])
		tok.starts = append(tok.starts, s)
		p = e
	}
	until := func(ch byte, from int) int {
		if from >= n {
			return n
		}
		e := strings.IndexByte(src[from:], ch)
		if e == -1 {
			return n
		}
		return from + e
	}

	matchKeyword := func(c byte) bool {
		rest := src[p:]
		lower := c | 32
		switch lower {
		case 'a':
			if l := matchLen(reAccTitle, rest); l >= 0 {
				state = sAccTitle
				emit(tAccTitle, p, p+l)
				return true
			}
			if l := matchLen(reAccDescr, rest); l >= 0 {
				state = sAccDescr
				emit(tAccDescr, p, p+l)
				return true
			}
			if l := matchLen(reAccDescrML, rest); l >= 0 {
				state = sAccDescrMultiline
				p += l
				return true
			}
		case 'h':
			if l := matchLen(reHref, rest); l >= 0 {
				state = sHref
				p += l
				return true
			}
		case 'c':
			if l := matchLen(reCall, rest); l >= 0 {
				state = sCallbackName
				p += l
				return true
			}
			if l := matchLen(reClick, rest); l >= 0 {
				state = sClick
				p += l
				return true
			}
		case 't':
			if m := reBareTitle.FindStringIndex(rest); m != nil {
				// Lookahead doesn't consume line end in JS; strip trailing \r/\n if matched.
				e := p + m[1]
				if e > p && (src[e-1] == '\n' || src[e-1] == '\r') {
					e--
				}
				p = e
				return true
			}
		case 'w':
			if m := reWeekday.FindStringSubmatchIndex(rest); m != nil {
				day := strings.ToLower(rest[m[2]:m[3]])
				for idx, d := range dayList {
					if d == day {
						emit(tWeekdayMonday+idx, p, p+m[1])
						return true
					}
				}
			}
			if m := reWeekend.FindStringSubmatchIndex(rest); m != nil {
				typ := tWeekendSaturday
				if m[2] >= 0 {
					typ = tWeekendFriday
				}
				emit(typ, p, p+m[1])
				return true
			}
		}
		if rules, ok := kwRules[lower]; ok {
			for _, r := range rules {
				if l := matchLen(r.re, rest); l >= 0 {
					emit(r.typ, p, p+l)
					return true
				}
			}
		}
		return false
	}

	for {
		if p >= n {
			typ := tEOF
			switch state {
			case sAccTitle:
				typ = tAccTitleValue
			case sAccDescr:
				typ = tAccDescrValue
			case sAccDescrMultiline:
				typ = tAccDescrMultilineValue
			case sHref:
				typ = tHref
			case sCallbackName:
				typ = tCallbackName
			case sCallbackArgs:
				typ = tCallbackArgs
			case sClick:
				typ = tClick
			}
			emit(typ, n, n)
			break
		}

		c := src[p]
		switch state {
		case sINITIAL:
			var d byte
			if p+1 < n {
				d = src[p+1]
			}
			if c == '%' {
				if d != '%' {
					e := until('\n', p+1)
					for e < n && src[e] == '\n' {
						e++
					}
					p = e
				} else if p+2 < n && src[p+2] == '{' {
					emit(tOpenDirective, p, p+3)
					emit(tERROR, p, p)
					return tok
				} else {
					p = until('\n', p+2)
				}
			} else if c == '\n' {
				e := p + 1
				for e < n && src[e] == '\n' {
					e++
				}
				emit(tNL, p, e)
			} else if jsstr.SpaceAt(src, p) > 0 {
				p = jsstr.SkipSpace(src, p)
			} else if matchKeyword(c) {
				// handled
			} else if c >= '0' && c <= '9' && matchLen(reDateTok, src[p:]) >= 0 {
				emit(tDate, p, p+10)
			} else if c != ':' {
				e := p + 1
				for e < n {
					ch := src[e]
					if ch == ':' || ch == '\n' {
						break
					}
					e++
				}
				emit(tTaskTxt, p, e)
			} else {
				e := p + 1
				for e < n {
					ch := src[e]
					if ch == '#' || ch == '\n' || ch == ';' {
						break
					}
					e++
				}
				if e > p+1 {
					emit(tTaskData, p, e)
				} else {
					emit(tCOLON, p, e)
				}
			}
		case sAccTitle:
			state = sINITIAL
			emit(tAccTitleValue, p, until('\n', p))
		case sAccDescr:
			state = sINITIAL
			emit(tAccDescrValue, p, until('\n', p))
		case sAccDescrMultiline:
			if c == '}' {
				state = sINITIAL
				p++
			} else {
				emit(tAccDescrMultilineValue, p, until('}', p))
			}
		case sHref:
			if c == '"' {
				state = sINITIAL
				p++
			} else {
				emit(tHref, p, until('"', p))
			}
		case sCallbackName:
			if c == '(' {
				if l := matchLen(reEmptyCall, src[p:]); l >= 0 {
					state = sINITIAL
					p += l
				} else {
					state = sCallbackArgs
					p++
				}
			} else {
				emit(tCallbackName, p, until('(', p))
			}
		case sCallbackArgs:
			if c == ')' {
				state = sINITIAL
				p++
			} else {
				emit(tCallbackArgs, p, until(')', p))
			}
		case sClick:
			if w := jsstr.SpaceAt(src, p); w > 0 {
				state = sINITIAL
				p += w
			} else {
				e := p + 1
				for e < n && jsstr.SpaceAt(src, e) == 0 {
					e++
				}
				emit(tClick, p, e)
			}
		}
	}

	tok.types = append(tok.types, tEND)
	tok.texts = append(tok.texts, "")
	tok.starts = append(tok.starts, n)
	return tok
}
