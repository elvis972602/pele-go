// Package fontmeasure measures text with TrueType and OpenType fonts. Use it if
// diagrams are displayed in a font that differs from Arial in width.
//
//	font, err := opentype.Parse(data) // golang.org/x/image/font/opentype
//	if err != nil {
//		return err
//	}
//	measurer, err := fontmeasure.New(fontmeasure.Fonts{
//		Text: []fontmeasure.Family{{Regular: font}},
//	})
//	if err != nil {
//		return err
//	}
//	result, err := pele.Render(src, pele.Options{
//		Measurer:   measurer,
//		FontFamily: "Inter, sans-serif",
//	})
//
// The fonts are only used for layout and are not embedded in the SVG. The page
// that displays the SVG must provide them.
//
// # Limitations
//
// Widths consist of glyph advances and pair kerning. Ligatures and the shaping of
// complex scripts, such as Arabic and Devanagari, are not supported. Variable
// fonts are measured with their default instance. WOFF and WOFF2 files must be
// converted to TrueType or OpenType.
//
// Package sfnt is not hardened against malicious fonts. Only use trusted files.
package fontmeasure

import (
	"errors"
	"fmt"
	"sync"

	pele "github.com/elvis972602/pele-go"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Family contains the fonts of a font family. Regular is required. Styles that are
// not set are measured with another font of the family.
type Family struct {
	Regular    *sfnt.Font
	Bold       *sfnt.Font
	Italic     *sfnt.Font
	BoldItalic *sfnt.Font
}

// Fonts contains the font families for text and for monospace text, in order of
// preference. They should correspond to the FontFamily and FontFamilyMono options.
//
// A character is measured with the first family that contains it. Characters that
// no family contains are measured with pele.MetricsMeasurer.
type Fonts struct {
	Text []Family
	Mono []Family
}

// Measurer is a pele.TextMeasurer. It is safe for concurrent use.
type Measurer struct {
	// The first index is 1 for monospace text. The second is a combination of
	// pele.StyleBold and pele.StyleItalic.
	faces   [2][4][]*face
	buffers sync.Pool
}

var _ pele.TextMeasurer = (*Measurer)(nil)

// face is a font with the glyphs of the ASCII characters.
type face struct {
	font  *sfnt.Font
	em    fixed.Int26_6
	ascii [128]glyph
}

// glyph is a glyph of a font. The index is 0 if the font does not contain the
// character. The advance is in units of the font.
type glyph struct {
	index   sfnt.GlyphIndex
	advance fixed.Int26_6
}

// New returns a Measurer for the given fonts.
func New(fonts Fonts) (*Measurer, error) {
	if len(fonts.Text) == 0 && len(fonts.Mono) == 0 {
		return nil, errors.New("fontmeasure: no fonts")
	}
	m := &Measurer{buffers: sync.Pool{New: func() any { return new(sfnt.Buffer) }}}
	cache := make(map[*sfnt.Font]*face)
	for i, families := range [2][]Family{fonts.Text, fonts.Mono} {
		for n, family := range families {
			if family.Regular == nil {
				return nil, fmt.Errorf("fontmeasure: %s family %d has no regular font", [2]string{"text", "monospace"}[i], n)
			}
			for style := range m.faces[i] {
				f := family.font(style)
				if cache[f] == nil {
					face, err := newFace(f)
					if err != nil {
						return nil, fmt.Errorf("fontmeasure: %w", err)
					}
					cache[f] = face
				}
				m.faces[i][style] = append(m.faces[i][style], cache[f])
			}
		}
	}
	return m, nil
}

// font returns the font for a style. As in CSS, a matching slant is preferred to a
// matching weight.
func (f Family) font(style int) *sfnt.Font {
	var order []*sfnt.Font
	switch style {
	case pele.StyleBold:
		order = []*sfnt.Font{f.Bold}
	case pele.StyleItalic:
		order = []*sfnt.Font{f.Italic}
	case pele.StyleBold | pele.StyleItalic:
		order = []*sfnt.Font{f.BoldItalic, f.Italic, f.Bold}
	}
	for _, font := range order {
		if font != nil {
			return font
		}
	}
	return f.Regular
}

func newFace(f *sfnt.Font) (*face, error) {
	out := &face{font: f, em: fixed.Int26_6(f.UnitsPerEm())}
	var b sfnt.Buffer
	for r := range out.ascii {
		g, err := out.load(&b, rune(r))
		if err != nil {
			return nil, err
		}
		out.ascii[r] = g
	}
	return out, nil
}

func (f *face) load(b *sfnt.Buffer, r rune) (glyph, error) {
	index, err := f.font.GlyphIndex(b, r)
	if err != nil || index == 0 {
		return glyph{}, err
	}
	advance, err := f.font.GlyphAdvance(b, index, f.em, font.HintingNone)
	return glyph{index, advance}, err
}

func (f *face) glyph(b *sfnt.Buffer, r rune) glyph {
	if r < rune(len(f.ascii)) {
		return f.ascii[r]
	}
	g, err := f.load(b, r)
	if err != nil {
		return glyph{}
	}
	return g
}

// Width implements pele.TextMeasurer.
func (m *Measurer) Width(text string, size float64, style int) float64 {
	if style&(pele.StyleSub|pele.StyleSup) != 0 {
		size /= 1.2
	}
	mono := style & pele.StyleMono
	set := 0
	if mono != 0 {
		set = 1
	}
	slant := style & (pele.StyleBold | pele.StyleItalic)
	faces := m.faces[set][slant]

	b := m.buffers.Get().(*sfnt.Buffer)
	defer m.buffers.Put(b)
	width := 0.0
	var last *face
	var previous sfnt.GlyphIndex
	for _, r := range text {
		estimate := -1.0
		if r >= 0x80 || r < ' ' {
			// Fonts can contain visible glyphs for characters that are not displayed,
			// such as soft hyphens.
			if estimate = pele.MetricsMeasurer.Width(string(r), 1, mono|slant); estimate == 0 {
				continue
			}
		}
		var in *face
		var g glyph
		for _, f := range faces {
			if g = f.glyph(b, r); g.index != 0 {
				in = f
				break
			}
		}
		if in == nil {
			if estimate < 0 {
				estimate = pele.MetricsMeasurer.Width(string(r), 1, mono|slant)
			}
			width += estimate
			last = nil
			continue
		}
		units := g.advance
		if in == last {
			// An error means that the font has no kerning for the pair.
			if kern, err := in.font.Kern(b, previous, g.index, in.em, font.HintingNone); err == nil {
				units += kern
			}
		}
		width += float64(units) / float64(in.em)
		last, previous = in, g.index
	}
	return width * size
}
