package usecase

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
)

type orderedJSON struct {
	value         map[string]any
	propertyOrder map[string][]string
}

type walkErr struct {
	offset int
}

type jsonFrame struct {
	isObject bool
	pointer  string
	keys     []string
	ranges   map[string][2]int
	key      string
	from     int
	index    int
}

const (
	jStateValue = iota
	jStateKey
	jStateAfter
)

func escapePointer(k string) string {
	return strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
}

func extractPropertyOrder(src string) (map[string][]string, int, bool) {
	order := make(map[string][]string)
	var created []string
	var stack []jsonFrame
	n := len(src)
	at := 0
	pointer := ""
	state := jStateValue

	byteAt := func(i int) byte {
		if i < n {
			return src[i]
		}
		return 0
	}
	skip := func() {
		for at < n {
			c := src[at]
			if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
				return
			}
			at++
		}
	}
	readString := func(decode bool) (string, int, bool) {
		at++
		var sb strings.Builder
		for at < n {
			start := at
			ch := src[at]
			at++
			if ch == '"' {
				return sb.String(), 0, true
			}
			if ch < 0x20 {
				return "", start, false
			}
			if ch != '\\' {
				if decode {
					sb.WriteByte(ch)
				}
				continue
			}
			escapeAt := at
			if at >= n {
				return "", escapeAt, false
			}
			esc := src[at]
			at++
			var decoded string
			switch esc {
			case '"', '\\', '/':
				decoded = string(esc)
			case 'b':
				decoded = "\b"
			case 'f':
				decoded = "\f"
			case 'n':
				decoded = "\n"
			case 'r':
				decoded = "\r"
			case 't':
				decoded = "\t"
			case 'u':
				if at+4 > n {
					return "", at, false
				}
				unit := src[at : at+4]
				val, err := strconv.ParseUint(unit, 16, 16)
				if err != nil {
					return "", at, false
				}
				decoded = string(rune(val))
				at += 4
			default:
				return "", escapeAt, false
			}
			if decode {
				sb.WriteString(decoded)
			}
		}
		return "", at, false
	}
	literal := func(word string) (int, bool) {
		for k := 0; k < len(word); k++ {
			if byteAt(at+k) != word[k] {
				return at + k, false
			}
		}
		at += len(word)
		return 0, true
	}
	number := func() (int, bool) {
		if byteAt(at) == '-' {
			at++
		}
		if byteAt(at) == '0' {
			at++
		} else if isDigitByte(byteAt(at)) {
			for isDigitByte(byteAt(at)) {
				at++
			}
		} else {
			return at, false
		}
		if byteAt(at) == '.' {
			at++
			if !isDigitByte(byteAt(at)) {
				return at, false
			}
			for isDigitByte(byteAt(at)) {
				at++
			}
		}
		if (byteAt(at) | 32) == 'e' {
			at++
			if byteAt(at) == '+' || byteAt(at) == '-' {
				at++
			}
			if !isDigitByte(byteAt(at)) {
				return at, false
			}
			for isDigitByte(byteAt(at)) {
				at++
			}
		}
		return 0, true
	}

	skip()
	for {
		switch state {
		case jStateValue:
			skip()
			c := byteAt(at)
			state = jStateAfter
			switch c {
			case '{':
				at++
				order[pointer] = []string{}
				created = append(created, pointer)
				skip()
				if byteAt(at) == '}' {
					at++
				} else {
					stack = append(stack, jsonFrame{
						isObject: true,
						pointer:  pointer,
						keys:     []string{},
						ranges:   make(map[string][2]int),
					})
					state = jStateKey
				}
			case '[':
				at++
				skip()
				if byteAt(at) == ']' {
					at++
				} else {
					stack = append(stack, jsonFrame{
						isObject: false,
						pointer:  pointer,
					})
					pointer += "/0"
					state = jStateValue
				}
			case '"':
				if _, off, ok := readString(false); !ok {
					return nil, off, false
				}
			case 't':
				if off, ok := literal("true"); !ok {
					return nil, off, false
				}
			case 'f':
				if off, ok := literal("false"); !ok {
					return nil, off, false
				}
			case 'n':
				if off, ok := literal("null"); !ok {
					return nil, off, false
				}
			default:
				if c == '-' || isDigitByte(c) {
					if off, ok := number(); !ok {
						return nil, off, false
					}
				} else {
					return nil, at, false
				}
			}
		case jStateKey:
			frame := &stack[len(stack)-1]
			if byteAt(at) != '"' {
				return nil, at, false
			}
			key, off, ok := readString(true)
			if !ok {
				return nil, off, false
			}
			if rng, exists := frame.ranges[key]; exists {
				for k := rng[0]; k < rng[1]; k++ {
					delete(order, created[k])
				}
			} else {
				frame.keys = append(frame.keys, key)
			}
			frame.key = key
			frame.from = len(created)
			skip()
			if byteAt(at) != ':' {
				return nil, at, false
			}
			at++
			pointer = frame.pointer + "/" + escapePointer(key)
			state = jStateValue
		default:
			if len(stack) == 0 {
				skip()
				if at != n {
					return nil, at, false
				}
				return order, 0, true
			}
			frame := &stack[len(stack)-1]
			if frame.isObject {
				frame.ranges[frame.key] = [2]int{frame.from, len(created)}
				order[frame.pointer] = frame.keys
			} else {
				frame.index++
			}
			skip()
			c := byteAt(at)
			closeCh := byte(']')
			if frame.isObject {
				closeCh = '}'
			}
			if c == closeCh {
				at++
				stack = stack[:len(stack)-1]
			} else if c != ',' {
				return nil, at, false
			} else {
				at++
				skip()
				pointer = frame.pointer + "/" + strconv.Itoa(frame.index)
				if frame.isObject {
					state = jStateKey
				} else {
					state = jStateValue
				}
			}
		}
	}
}

// jsonLocationAt returns the position of offset in src, which starts at line and
// col. Columns count UTF-16 code units.
func jsonLocationAt(src string, offset, line, col int) (int, int) {
	end := min(max(offset, 0), len(src))
	from := 0
	for i := range end {
		if src[i] == '\r' || src[i] == '\n' {
			if src[i] == '\r' || i == 0 || src[i-1] != '\r' {
				line++
			}
			col = 1
			from = i + 1
		}
	}
	return line, col + jsstr.UTF16Len(src[from:end])
}

func jsonError(msg string, line, col int) *core.Error {
	err := perr.New(fmt.Sprintf("%s (line %d, column %d)", msg, line, col), core.ErrSyntax)
	err.Type = "usecase"
	err.Line = line
	err.Column = col
	return err
}

func parseOrderedJSON(raw string, originFn func() (int, int)) orderedJSON {
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		msg := err.Error()
		shown := entity.WrittenCodes(raw)
		if shown != raw {
			if err2 := json.Unmarshal([]byte(shown), &parsed); err2 != nil {
				msg = err2.Error()
			}
		}
		line, col := originFn()
		offset := 0
		if _, off, ok := extractPropertyOrder(shown); !ok {
			offset = off
		}
		line, col = jsonLocationAt(shown, offset, line, col)
		perr.Throw(jsonError("Invalid JSON: "+msg, line, col))
	}
	obj, ok := parsed.(map[string]any)
	if !ok || obj == nil {
		line, col := originFn()
		perr.Throw(jsonError("JSON value must have an object root", line, col))
	}
	order, _, _ := extractPropertyOrder(raw)
	return orderedJSON{value: obj, propertyOrder: order}
}
