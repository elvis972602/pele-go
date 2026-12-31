// Package packet implements packet diagrams.
//
// Pass Diagram to pele.Register, or import package all, to register the diagram
// type.
package packet

import (
	"fmt"
	"math"
	"strconv"

	"github.com/elvis972602/pele-go/core"
	"github.com/elvis972602/pele-go/internal/builtin"
	"github.com/elvis972602/pele-go/internal/diagrams/common"
	"github.com/elvis972602/pele-go/internal/entity"
	"github.com/elvis972602/pele-go/internal/jsmath"
	"github.com/elvis972602/pele-go/internal/jsstr"
	"github.com/elvis972602/pele-go/internal/perr"
	"github.com/elvis972602/pele-go/internal/srcpos"
	"github.com/elvis972602/pele-go/internal/svg"
	"github.com/elvis972602/pele-go/internal/text"
	"github.com/elvis972602/pele-go/internal/types"
)

const (
	tPacketBeta = iota
	tPacket
	tDash
	tPlus
	tColon
	tAccDescr
	tAccTitle
	tTitle
	tInt
	tString
	tNewline
)

// matchInt matches JS /0|[1-9][0-9]*(?!\.)/y at byte offset at.
func matchInt(src string, at, _ int) int {
	if at >= len(src) {
		return -1
	}
	c := src[at]
	if c == '0' {
		return at + 1
	}
	if c < '1' || c > '9' {
		return -1
	}
	end := at + 1
	for end < len(src) && src[end] >= '0' && src[end] <= '9' {
		end++
	}
	if end < len(src) && src[end] == '.' {
		if end-1 > at {
			return end - 1
		}
		return -1
	}
	return end
}

var packetTokens = []*common.TokenType{
	{Name: "packet-beta", Literal: "packet-beta"},
	common.Keyword("packet"),
	// A front matter block also starts with dashes, so Langium lets it win over a dash.
	{Name: "-", Literal: "-", Longer: []*common.TokenType{common.TokYAML}},
	{Name: "+", Literal: "+"},
	{Name: ":", Literal: ":"},
	common.TokAccDescr,
	common.TokAccTitle,
	common.TokTitle,
	{Name: "INT", Match: matchInt, First: "0123456789"},
	common.TokString,
	common.TokNewline,
	common.TokWhitespace,
	common.TokYAML,
	common.TokDirective,
	common.TokSingleLineComment,
}

type packetBlockAst struct {
	start    int
	hasStart bool
	end      int
	hasEnd   bool
	bits     int
	hasBits  bool
	label    string
	// The bounds as numbers of any size, for messages.
	first, last float64
}

type packetAst struct {
	title    string
	accTitle string
	accDescr string
	blocks   []packetBlockAst
}

// Block is one contiguous field segment within a packet row.
type Block struct {
	Start int
	End   int
	// As Mermaid counts it: one less than the width for the pieces of a field split across rows.
	Bits  int
	Label string
}

// Model is a parsed packet diagram.
//
// It corresponds to PacketModel in upstream Pele.
type Model struct {
	Title      string
	AccTitle   string
	AccDescr   string
	BitsPerRow int
	Rows       [][]*Block
}

const maxRows = 10_000

var (
	reLeadWS   = jsstr.Regexp(`^\s+`)
	reLineLead = jsstr.Regexp(`\n\s+`)
)

func parsePacket(src string, origin *srcpos.Origin) (packetAst, error) {
	toks, err := common.Tokenize(src, packetTokens, "packet", origin)
	if err != nil {
		return packetAst{}, err
	}
	r := common.NewReader(toks, packetTokens, "packet", origin)
	var ast packetAst

	endOfLine := func() {
		if r.Kind() == -1 {
			return
		}
		if r.Kind() != tNewline {
			r.Fail("a line break or the end of input")
		}
		for r.Kind() == tNewline {
			r.I++
		}
	}

	for r.Kind() == tNewline {
		r.I++
	}
	if !r.Accept(tPacketBeta) {
		r.Expect(tPacket)
	}
	for r.Kind() != -1 {
		switch r.Kind() {
		case tNewline:
			r.I++
		case tAccDescr:
			ast.accDescr = common.AccDescrValue(r.Take())
			endOfLine()
		case tAccTitle:
			ast.accTitle = common.AccTitleValue(r.Take())
			endOfLine()
		case tTitle:
			ast.title = common.TitleValue(r.Take())
			endOfLine()
		case tInt, tPlus:
			var blk packetBlockAst
			if r.Accept(tPlus) {
				v, _ := strconv.Atoi(r.Expect(tInt))
				blk.bits = v
				blk.hasBits = true
			} else {
				txt := r.Take()
				blk.start, _ = strconv.Atoi(txt)
				blk.first = jsstr.ToNumber(txt)
				blk.hasStart = true
				if r.Accept(tDash) {
					txt := r.Expect(tInt)
					blk.end, _ = strconv.Atoi(txt)
					blk.last = jsstr.ToNumber(txt)
					blk.hasEnd = true
				}
			}
			r.Expect(tColon)
			blk.label = common.StringValue(r.Expect(tString))
			ast.blocks = append(ast.blocks, blk)
			endOfLine()
		default:
			r.Fail("a field, a title, or a line break")
		}
	}
	return ast, nil
}

func packetOption(config core.Config, key string, fallback, minVal, maxVal float64) float64 {
	pkt := types.ConfigRecord(config, "packet")
	if v, ok := types.ConfigNumber(pkt, key); ok && v >= minVal {
		return math.Min(v, maxVal)
	}
	return fallback
}

func invalid(msg string) error {
	return perr.Of("packet", perr.New(msg, core.ErrSemantic))
}

func buildPacket(ast packetAst, config core.Config, title string) (*Model, error) {
	bitsPerRow := int(math.Floor(packetOption(config, "bitsPerRow", 32, 1, 4096)))
	var rows [][]*Block
	lastBit := -1
	var word []*Block
	row := 1

	for _, blk := range ast.blocks {
		if blk.hasStart && blk.hasEnd && blk.end < blk.start {
			return nil, invalid(fmt.Sprintf("Packet block %s - %s is invalid. End must be greater than start.", jsstr.FormatNumber(blk.first), jsstr.FormatNumber(blk.last)))
		}
		start := blk.start
		if !blk.hasStart {
			start = lastBit + 1
		}
		if start != lastBit+1 {
			endShown := start
			if blk.hasEnd {
				endShown = blk.end
			}
			return nil, invalid(fmt.Sprintf("Packet block %d - %d is not contiguous. It should start from %d.", start, endShown, lastBit+1))
		}
		if blk.hasBits && blk.bits == 0 {
			return nil, invalid(fmt.Sprintf("Packet block %d is invalid. Cannot have a zero bit field.", start))
		}
		end := blk.end
		if !blk.hasEnd {
			bitsVal := 1
			if blk.hasBits {
				bitsVal = blk.bits
			}
			end = start + bitsVal - 1
		}
		bits := blk.bits
		if !blk.hasBits {
			bits = end - start + 1
		}
		lastBit = end

		for len(word) <= bitsPerRow+1 && len(rows) < maxRows {
			rowEnd := row*bitsPerRow - 1
			if end <= rowEnd {
				word = append(word, &Block{Start: start, End: end, Bits: bits, Label: blk.label})
				if end == rowEnd {
					rows = append(rows, word)
					word = nil
					row++
				}
				break
			}
			word = append(word, &Block{Start: start, End: rowEnd, Bits: rowEnd - start, Label: blk.label})
			rows = append(rows, word)
			word = nil
			row++
			start = rowEnd + 1
			bits = end - start
		}
	}
	if len(word) > 0 {
		rows = append(rows, word)
	}

	t := ast.title
	if t == "" {
		t = title
	}
	accT := ""
	if ast.accTitle != "" {
		accT = reLeadWS.ReplaceAllString(ast.accTitle, "")
	}
	accD := ""
	if ast.accDescr != "" {
		accD = reLineLead.ReplaceAllString(ast.accDescr, "\n")
	}

	return &Model{
		Title:      t,
		AccTitle:   accT,
		AccDescr:   accD,
		BitsPerRow: bitsPerRow,
		Rows:       rows,
	}, nil
}

func renderPacket(model *Model, config core.Config, rc *types.RenderContext) (core.Rendered, error) {
	return common.TurnToFit(rc, func(down bool) core.Rendered {
		return drawPacket(model, config, rc, down)
	}), nil
}

func drawPacket(model *Model, config core.Config, rc *types.RenderContext, down bool) core.Rendered {
	size := rc.Options.EffectiveFontSize()
	labelSize := jsmath.Round(size * 0.875)
	bitSize := jsmath.Round(size * 0.625)
	measurer := rc.Options.Measurer
	if measurer == nil {
		measurer = text.DefaultMeasurer()
	}
	pad := rc.Options.EffectivePadding()

	pkt := types.ConfigRecord(config, "packet")
	rowHeight := packetOption(config, "rowHeight", 32, 1, 400)
	bitWidth := packetOption(config, "bitWidth", 32, 1, 400)
	paddingX := packetOption(config, "paddingX", 5, 0, 400)
	paddingY := packetOption(config, "paddingY", 5, 0, 400)
	showBits := true
	if sb, ok := types.ConfigBool(pkt, "showBits"); ok && !sb {
		showBits = false
	}
	bitOrder, _ := types.ConfigString(pkt, "bitOrder")
	descending := bitOrder == "descending"
	bitsPerRow := model.BitsPerRow
	rows := model.Rows

	if down {
		maxW := rc.Options.MaxWidth
		if !(maxW > 0) {
			maxW = 320
		}
		count := math.Max(1, math.Floor((maxW-2*pad)/math.Min(bitWidth, 18)))
		// A byte is the shortest row. Below that every label is one character to a line, and a long
		// packet is a row to a bit.
		bitsPerRow = min(bitsPerRow, int(math.Max(8, math.Pow(2, math.Floor(math.Log2(count))))))
		last := 0
		if len(model.Rows) > 0 {
			lastRow := model.Rows[len(model.Rows)-1]
			if len(lastRow) > 0 {
				last = lastRow[len(lastRow)-1].End
			}
		}
		if math.Ceil(float64(last+1)/float64(bitsPerRow)) > 10000 {
			bitsPerRow = model.BitsPerRow
		}
		bitWidth = math.Min(bitWidth, math.Max(18, (maxW-2*pad)/float64(bitsPerRow)))
		// The model has split each field at its own rows. Its pieces are joined again first, so that
		// a field is only split where one of the new rows ends. A piece counts one bit short.
		piece := func(b *Block) bool { return b.Bits == b.End-b.Start }
		var whole []*Block
		for _, r := range model.Rows {
			for _, b := range r {
				if len(whole) > 0 {
					prev := whole[len(whole)-1]
					if piece(prev) && piece(b) && prev.Label == b.Label && b.Start == prev.End+1 && b.Start%model.BitsPerRow == 0 {
						prev.End = b.End
						prev.Bits = prev.End - prev.Start
						continue
					}
				}
				cp := *b
				whole = append(whole, &cp)
			}
		}
		rows = nil
		for _, b := range whole {
			for start := b.Start; start <= b.End; {
				end := min(b.End, (start/bitsPerRow+1)*bitsPerRow-1)
				idx := start / bitsPerRow
				for len(rows) <= idx {
					rows = append(rows, nil)
				}
				cp := *b
				cp.Start = start
				cp.End = end
				rows[idx] = append(rows[idx], &cp)
				start = end + 1
			}
		}
	}

	var labels map[*Block]text.Label
	if down {
		labels = make(map[*Block]text.Label)
		for _, r := range rows {
			for _, b := range r {
				room := math.Max(1, float64(b.End-b.Start+1)*bitWidth-math.Min(paddingX, bitWidth-1)-6)
				labels[b] = common.LiteralLabel(jsstr.Trim(entity.DecodeEntities(b.Label)), measurer, labelSize, room, 0)
			}
		}
	}

	numbers := 0.0
	if showBits {
		numbers = bitSize + 4
	}
	rowHeights := make([]float64, len(rows))
	for i, r := range rows {
		h := rowHeight
		if down {
			for _, b := range r {
				h = math.Max(h, labels[b].Height+10)
			}
		}
		rowHeights[i] = h
	}
	tops := make([]float64, len(rows))
	rowsHeight := 0.0
	for i, h := range rowHeights {
		tops[i] = rowsHeight
		rowsHeight += numbers + h + paddingY
	}
	if len(rows) > 0 {
		rowsHeight -= paddingY
	}

	gap := math.Min(paddingX, bitWidth-1)
	width := 0.0
	if len(rows) > 0 {
		width = float64(bitsPerRow)*bitWidth - gap
	}
	titleMaxW := 4000.0
	if down {
		titleMaxW = common.TitleRoom(rc)
	}
	title := text.LayoutLabel(model.Title, model.Title != "", false, measurer, size, titleMaxW, text.StyleBold, rc)
	titleHeight := 0.0
	if title.Height > 0 {
		titleHeight = title.Height
		if rowsHeight > 0 {
			titleHeight += 12
		}
	}

	type fitResult struct {
		fitted common.Fitted
		ok     bool
	}
	fits := make(map[string]map[float64]fitResult)
	fit := func(label string, maxW float64) (common.Fitted, bool) {
		byWidth := fits[label]
		if byWidth == nil {
			byWidth = make(map[float64]fitResult)
			fits[label] = byWidth
		}
		res, cached := byWidth[maxW]
		if !cached {
			f, ok := common.FitText(jsstr.Trim(entity.DecodeEntities(label)), maxW, labelSize, jsmath.Round(size*0.5), measurer, 0)
			res = fitResult{fitted: f, ok: ok}
			byWidth[maxW] = res
		}
		return res.fitted, res.ok
	}

	left := pad + math.Max(0, (title.Width-width)/2)
	fields, bits := svg.NewLayer(rc), svg.NewLayer(rc)
	for index, r := range rows {
		y := pad + tops[index] + numbers
		rh := rowHeights[index]
		for _, b := range r {
			count := b.End - b.Start + 1
			first := b.Start % bitsPerRow
			colPos := first
			if descending {
				colPos = bitsPerRow - first - count
			}
			x := left + float64(colPos)*bitWidth
			w := float64(count)*bitWidth - gap

			fields.Begin(` class="pele-node" data-id="` + strconv.Itoa(b.Start) + `-` + strconv.Itoa(b.End) + `"`)
			fields.Rect(x, y, w, rh, 0, ` fill="var(--_s)" stroke="var(--_b)"`+svg.Rounded)
			if down {
				fields.Label(labels[b], x+w/2, y+rh/2, "", nil)
			} else if f, ok := fit(b.Label, w-6); ok && f.Size <= rh {
				fsAttr := ""
				if f.Size != labelSize {
					fsAttr = ` font-size="` + svg.Num(f.Size) + `"`
				}
				fields.Text(` x="`+svg.Num(x+w/2)+`" y="`+svg.Num(y+rh/2+f.Size*0.35)+`"`+fsAttr, svg.Esc(f.Text))
			}
			fields.End()

			if !showBits {
				continue
			}
			leading, trailing := b.Start, b.End
			if descending {
				leading, trailing = b.End, b.Start
			}
			if count == 1 {
				bits.Text(` x="`+svg.Num(x+w/2)+`" y="`+svg.Num(y-4)+`" text-anchor="middle"`, strconv.Itoa(leading))
			} else {
				bits.Text(` x="`+svg.Num(x)+`" y="`+svg.Num(y-4)+`"`, strconv.Itoa(leading))
				bits.Text(` x="`+svg.Num(x+w)+`" y="`+svg.Num(y-4)+`" text-anchor="end"`, strconv.Itoa(trailing))
			}
		}
	}

	totalWidth := int(math.Ceil(math.Max(width, title.Width) + 2*pad))
	totalHeight := int(math.Ceil(rowsHeight + titleHeight + 2*pad))
	content := svg.NewLayer(rc)
	if fields.Len() > 0 {
		content.Group(` class="pele-packet-fields" font-size="`+svg.Num(labelSize)+`" text-anchor="middle"`, fields)
	}
	if bits.Len() > 0 {
		content.Group(` class="pele-packet-bits" font-size="`+svg.Num(bitSize)+`" fill="var(--_m)"`, bits)
	}
	// Mermaid puts a packet's title under it.
	content.Label(title, float64(totalWidth)/2, float64(totalHeight)-pad-title.Height/2, ` class="pele-title" font-weight="var(--_tw)"`, nil)

	return content.Document("packet", totalWidth, totalHeight, size, rc, svg.Accessible{AccTitle: model.AccTitle, AccDescr: model.AccDescr}, nil)
}

// Diagram is the packet diagram type.
var Diagram *core.Diagram = builtin.New(builtinSpec)

var builtinSpec = builtin.Spec[*Model]{
	Type: core.TypePacket,
	Parse: func(in core.ParseInput, origin *srcpos.Origin) (*Model, error) {
		ast, err := parsePacket(in.Source, origin)
		if err != nil {
			return nil, err
		}
		return buildPacket(ast, in.Config, in.Title)
	},
	Render: renderPacket,
}
