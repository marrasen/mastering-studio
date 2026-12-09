package main

import (
	"image/color"
	"math"
	"testing"

	"github.com/marrasen/gunim/audioui"
	"github.com/marrasen/gunim/paint"
	"github.com/marrasen/gunim/theme"
	"github.com/marrasen/gunim/widget"
)

// The dark theme keeps the look the studio had before it had themes:
// its colours are the tokens' defaults, and the audio pieces' too.
func TestDarkThemeIsTheDefaults(t *testing.T) {
	if got := colours(nil); got != darkColours {
		t.Errorf("the tokens' defaults are %+v, the dark theme's colours %+v", got, darkColours)
	}
	l := theme.NewLive(darkTheme())
	if got := colours(l); got != darkColours {
		t.Errorf("the dark theme gives %+v, want %+v", got, darkColours)
	}
	for _, tok := range []theme.Token[color.NRGBA]{audioui.Ground, audioui.Raised, audioui.Sound,
		audioui.Near, audioui.Over, audioui.Spread} {
		if tok.Get(l) != tok.Default() {
			t.Errorf("the dark theme gives %s %v, want its default %v", tok.Key(), tok.Get(l), tok.Default())
		}
	}
}

// Each theme has a name of its own, which themeNamed knows, and an
// unknown name falls back to the dark one.
func TestThemeNames(t *testing.T) {
	seen := map[string]bool{}
	for _, th := range studioThemes {
		if th.Name != th.Theme.Name {
			t.Errorf("%s is registered as %q", th.Name, th.Theme.Name)
		}
		if seen[th.Name] {
			t.Errorf("%s twice", th.Name)
		}
		seen[th.Name] = true
		if got := themeNamed(th.Name); got != th.Name {
			t.Errorf("themeNamed(%q) = %q", th.Name, got)
		}
	}
	if studioThemes[0].Name != themeName {
		t.Errorf("the first theme is %q, want the default %q", studioThemes[0].Name, themeName)
	}
	for _, name := range []string{"", "neon"} {
		if got := themeNamed(name); got != themeName {
			t.Errorf("themeNamed(%q) = %q, want %q", name, got, themeName)
		}
	}
}

// Text reads on every surface: the light and dim themes at 4.5 to 1
// or more, the high contrast one at 7 to 1, quieter text included.
func TestThemeContrast(t *testing.T) {
	for _, c := range []struct {
		name  string
		least float64
		quiet float32
	}{{"light", 4.5, 0.45}, {"contrast", 7, 0.35}, {"dim", 4.5, 0.45}} {
		var th theme.Theme
		for _, s := range studioThemes {
			if s.Name == c.name {
				th = s.Theme
			}
		}
		l := theme.NewLive(th)
		pal := colours(l)
		for _, bg := range []color.NRGBA{pal.night, pal.panel, pal.raised} {
			for what, fg := range map[string]color.NRGBA{"ink": pal.ink, "teal": pal.teal, "sky": pal.sky,
				"amber": pal.amber, "coral": pal.coral, "quiet ink": over(pal.quiet(c.quiet), bg)} {
				if r := contrast(fg, bg); r < c.least {
					t.Errorf("%s: %s %v on %v is %.2f to 1, want %.1f", c.name, what, fg, bg, r, c.least)
				}
			}
		}
		if r := contrast(widget.Ink.Get(l), widget.DialogFill.Get(l)); r < c.least {
			t.Errorf("%s: a dialog's text is %.2f to 1, want %.1f", c.name, r, c.least)
		}
	}
}

// The scroll bar's thumb under the pointer and the split's lit line
// and grip stand out 3:1 from what is behind them, in every theme.
func TestTheLitBarsAndSplitsStandOut(t *testing.T) {
	for _, st := range studioThemes {
		l := theme.NewLive(st.Theme)
		pal := colours(l)
		for _, bg := range []color.NRGBA{pal.night, pal.panel, pal.raised} {
			track := over(widget.ScrollbarTrack.Get(l), bg)
			if r := contrast(over(widget.ScrollbarHover.Get(l), track), track); r < 3 {
				t.Errorf("%s: the scroll bar's thumb under the pointer is %.2f to 1 on %v, want 3", st.Name, r, bg)
			}
			for what, tok := range map[string]theme.Token[color.NRGBA]{"lit split": widget.SplitHot, "split grip": widget.SplitHandle} {
				if r := contrast(over(tok.Get(l), bg), bg); r < 3 {
					t.Errorf("%s: the %s is %.2f to 1 on %v, want 3", st.Name, what, r, bg)
				}
			}
		}
	}
}

// The high-contrast theme sets the menu bar's, the title bar's, the
// window buttons' and the slider rows' inks itself; each reads 4.5:1.
func TestHighContrastBarsRead(t *testing.T) {
	l := theme.NewLive(contrastTheme())
	pal := colours(l)
	bar := widget.MenubarFill.Get(l)
	for what, ink := range map[string]color.NRGBA{
		"a menu's title":         widget.MenubarInk.Get(l),
		"the window's title":     widget.TitleBarTitleInk.Get(l),
		"a window button's mark": widget.WindowButtonInk.Get(l),
	} {
		if r := contrast(over(ink, bar), bar); r < 4.5 {
			t.Errorf("%s is %.2f to 1 on the bar, want 4.5", what, r)
		}
	}
	for _, bg := range []color.NRGBA{pal.night, pal.panel, pal.raised} {
		if r := contrast(over(widget.SliderRowLabelInk.Get(l), bg), bg); r < 4.5 {
			t.Errorf("a slider row's label is %.2f to 1 on %v, want 4.5", r, bg)
		}
	}
}

// over is c laid over the opaque bg.
func over(c, bg color.NRGBA) color.NRGBA {
	a := float64(c.A) / 255
	ch := func(f, b uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(b)*(1-a))) }
	return color.NRGBA{R: ch(c.R, bg.R), G: ch(c.G, bg.G), B: ch(c.B, bg.B), A: 0xff}
}

// contrast is the contrast ratio of two opaque colours, as WCAG reckons
// it.
func contrast(a, b color.NRGBA) float64 { return paint.ContrastRatio(a, b) }

// One value colours the studio's own pieces and the audio pieces
// alike: the theme editor changes them together.
func TestTheStudioAndTheMetersShareTheirColours(t *testing.T) {
	red := rgb(0xff, 0, 0)
	for _, tok := range []theme.Token[color.NRGBA]{audioui.Ground, audioui.Raised, audioui.Sound,
		audioui.Spread, audioui.Near, audioui.Over} {
		pal := colours(theme.NewLive(darkTheme().With(theme.Set(tok, red))))
		if n := countColour(pal, red); n != 1 {
			t.Errorf("%s red colours %d of the studio's colours, want 1", tok.Key(), n)
		}
	}
}

// countColour counts pal's colours that are c.
func countColour(pal palette, c color.NRGBA) int {
	n := 0
	for _, have := range []color.NRGBA{pal.ink, pal.night, pal.panel, pal.raised, pal.teal, pal.sky, pal.amber,
		pal.coral, pal.edge} {
		if have == c {
			n++
		}
	}
	return n
}

// Every value the theme editor puts first is a token it can edit.
func TestTheThemeEditorKnowsEveryValueItPutsFirst(t *testing.T) {
	for _, s := range themeSections() {
		for _, f := range s.Fields {
			if _, ok := theme.Lookup(f.Key); !ok {
				t.Errorf("%s: %q (%s) is no token", s.Title, f.Key, f.Label)
			}
		}
	}
}
