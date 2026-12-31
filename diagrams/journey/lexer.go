package journey

import (
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/jsstr"
)

const (
	tEND = iota
	tEOF
	tINVALID
	tNEWLINE
	tJourney
	tTitle
	tAccTitle
	tAccTitleValue
	tAccDescr
	tAccDescrValue
	tAccDescrMultilineValue
	tSection
	tTaskName
	tTaskData
	tColon
)

var tokenNames = [...]string{
	"$end",
	"EOF",
	"INVALID",
	"NEWLINE",
	"journey",
	"title",
	"acc_title",
	"acc_title_value",
	"acc_descr",
	"acc_descr_value",
	"acc_descr_multiline_value",
	"section",
	"taskName",
	"taskData",
	":",
}

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func textEnd(src string, from int, colon bool) int {
	n := len(src)
	e := from
	for ; e < n; e++ {
		c := src[e]
		if c == '#' || c == '\n' || c == ';' || (colon && c == ':') {
			break
		}
	}
	return e
}

func tokenize(src string) common.ScanTokens {
	n := len(src)
	var out common.ScanTokens
	p := 0

	emit := func(typ, e int) {
		out.Types = append(out.Types, typ)
		out.Texts = append(out.Texts, src[p:e])
		out.Starts = append(out.Starts, p)
		p = e
	}

	for {
		p = common.SkipTrivia(src, p)
		if p >= n {
			break
		}
		c := src[p]
		e := p + 1
		if c == '\n' {
			for e < n && src[e] == '\n' {
				e++
			}
			emit(tNEWLINE, e)
			continue
		}
		if common.KeywordAt(src, p, "journey") && (p+7 >= n || !isWordByte(src[p+7])) {
			emit(tJourney, p+7)
			continue
		}
		if common.KeywordAt(src, p, "title") {
			e = p + 5
			for w := jsstr.SpaceAt(src, e); w > 0 && src[e] != '\n'; w = jsstr.SpaceAt(src, e) {
				e += w
			}
			if e == n || src[e] == '\n' {
				p = e
				continue
			}
			if w := jsstr.SpaceAt(src, p+5); w > 0 && src[p+5] != '\r' {
				e = textEnd(src, p+5+w, false)
				if e > p+5+w {
					emit(tTitle, e)
					continue
				}
			}
		}
		e = common.ScanAccessibility(src, p, &out, tAccTitle)
		if e != p {
			p = e
			continue
		}
		if w := jsstr.SpaceAt(src, p+7); w > 0 && common.KeywordAt(src, p, "section") {
			e = textEnd(src, p+7+w, true)
			if e > p+7+w {
				emit(tSection, e)
				continue
			}
		}
		if c == ':' {
			e = textEnd(src, p+1, false)
			if e > p+1 {
				emit(tTaskData, e)
			} else {
				emit(tColon, p+1)
			}
		} else if c == ';' {
			emit(tINVALID, p+1)
		} else {
			emit(tTaskName, textEnd(src, p+1, true))
		}
	}

	if len(out.Starts) == 0 || out.Starts[len(out.Starts)-1] < n {
		emit(tEOF, n)
	}
	emit(tEND, n)
	return out
}
