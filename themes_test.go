package main

import (
	"image/color"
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

// Every theme reads, by the rules the studio keeps: text at 4.5 to 1 or
// more on what it sits on, and each state that marks a choice, a lit
// button or the track playing at 3 to 1 or more against what is round
// it.
func TestEveryThemeReads(t *testing.T) {
	const text, state = 4.5, 3
	for _, st := range studioThemes {
		l := theme.NewLive(st.Theme)
		pal := colours(l)
		check := func(least float64, what string, fg, bg color.NRGBA) {
			t.Helper()
			bg = over(bg, pal.night)
			if r := contrast(over(fg, bg), bg); r < least {
				t.Errorf("%s: %s is %.2f to 1, want %.1f", st.Label, what, r, least)
			}
		}
		grounds := map[string]color.NRGBA{"the background": pal.night, "a panel": pal.panel, "a card": pal.raised}
		for gn, bg := range grounds {
			for what, fg := range map[string]color.NRGBA{"text": pal.ink, "the quietest text": pal.quiet(0.35),
				"teal": pal.teal, "sky": pal.sky, "amber": pal.amber, "coral": pal.coral} {
				check(text, what+" on "+gn, fg, bg)
			}
		}
		for gn, bg := range grounds {
			check(text, "a small teal heading on "+gn, pal.head(), bg)
		}
		pill, word := pal.switchLit()
		check(text, "the view switch's lit word", word, over(pill, over(faded(pal.ink, 0.06), pal.panel)))
		ink := widget.Ink.Get(l)
		check(text, "a segmented control's chosen word", widget.SegmentedSelectedInk.GetOr(l, widget.ButtonStrongInk.Get(l)),
			widget.SegmentedPill.GetOr(l, widget.Accent.Get(l)))
		check(text, "a dialog's text", ink, widget.DialogFill.Get(l))
		check(text, "a caption in a dialog", widget.CaptionInk.Get(l), widget.DialogFill.Get(l))
		check(text, "a field's text", ink, widget.FieldFill.Get(l))
		check(text, "a field's placeholder", widget.Placeholder.Get(l), widget.FieldFill.Get(l))
		check(text, "a menu's text", ink, widget.MenuFill.Get(l))
		check(text, "a menu's hint", widget.MenuHint.Get(l), widget.MenuFill.Get(l))
		check(text, "a tooltip", widget.TooltipInk.Get(l), widget.TooltipFill.Get(l))
		check(text, "a button's words", widget.ButtonInk.GetOr(l, ink), over(widget.ButtonFill.Get(l), pal.panel))
		check(text, "a primary button's words", widget.ButtonPrimaryInk.Get(l), widget.ButtonPrimaryFill.Get(l))
		check(text, "a primary button's words under the pointer", widget.ButtonPrimaryInk.Get(l), widget.ButtonPrimaryHover.Get(l))
		check(text, "a dialog's problem", widget.DialogProblem.Get(l), widget.DialogFill.Get(l))
		// A track picked: its ring against its row and the list round it.
		for name, tint := range map[string]color.NRGBA{"A": pal.teal, "B": pal.sky} {
			row := over(faded(mix(pal.raised, tint, 0.14), 1), pal.panel)
			ring := faded(tint, 0.8)
			check(state, "session "+name+"'s ring on its row", ring, row)
			check(state, "session "+name+"'s ring on the list", ring, pal.panel)
		}
		// The accent marks what is chosen: a segment's pill, a focus ring.
		check(state, "the accent on a panel", widget.Accent.Get(l), pal.panel)
		check(state, "the accent on the background", widget.Accent.Get(l), pal.night)
		// A lit pill shows by its edge, as the button draws it: the
		// theme's own, or the accent at 0x8c.
		accent := widget.Accent.Get(l)
		accent.A = 0x8c
		edge := widget.ButtonActiveEdge.GetOr(l, accent)
		check(state, "a lit button's edge on a panel", edge, pal.panel)
		check(state, "a lit button's edge on the background", edge, pal.night)
		// A warning pill shows by its amber edge, its words amber on its
		// amber fill.
		warnFill, warnEdge := pal.warnLook()
		for gn, bg := range map[string]color.NRGBA{"a panel": pal.panel, "the background": pal.night} {
			check(state, "a warning button's edge on "+gn, warnEdge, bg)
			check(text, "a warning button's words on "+gn, audioui.Near.Get(l), over(warnFill, bg))
		}
	}
}
