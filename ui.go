package main

import (
	"fmt"
	"image/color"
	"math"
	"sync"
	"time"

	"github.com/marrasen/gunim"
	"github.com/marrasen/gunim/anim"
	"github.com/marrasen/gunim/audioui"
	"github.com/marrasen/gunim/geom"
	"github.com/marrasen/gunim/icon"
	"github.com/marrasen/gunim/input"
	"github.com/marrasen/gunim/paint"
	"github.com/marrasen/gunim/text"
	"github.com/marrasen/gunim/theme"
	"github.com/marrasen/gunim/widget"
)

// The studio's own colours, as theme tokens, their defaults the dark
// theme's. Its other colours are the audio pieces' tokens, so one value
// colours the studio and the meters alike: audioui.Ground is its night,
// Raised its raised, Sound its teal, Spread its sky, Near its amber and
// Over its coral.
var (
	studioInk   = theme.Foreground("studio.ink", rgb(0xec, 0xee, 0xf4))
	studioPanel = theme.Color("studio.panel", rgb(0x15, 0x18, 0x20))
	// studioEdge is the rule round pills, chips, cards and rows, clear
	// in a theme that tells them apart by their fills alone.
	studioEdge = theme.Color("studio.edge", color.NRGBA{})
	// studioLift is how far quieter text is raised toward full ink, from
	// 0 to 1, so the quietest text the studio draws, at 35%, still reads
	// at 4.5 to 1; a theme that wants all its text at a higher contrast
	// raises it further.
	studioLift = theme.Number("studio.lift", 0.25)
	// studioHeading is how strong the small teal headings are, from 0
	// to 1: full where the teal needs it to read on a light ground.
	studioHeading = theme.Number("studio.heading", 0.85)
)

// palette is the studio's colours: ink for text and faint lines; night
// behind everything; panel and raised for the surfaces on it; teal for
// what plays; sky for references, gaps and fades; amber for a reading
// near its mark and for notes; coral for one off it. edge rules round
// pills, chips, cards and rows, and lift raises quieter text toward
// full ink.
type palette struct {
	ink, night, panel, raised color.NRGBA
	teal, sky, amber, coral   color.NRGBA
	edge                      color.NRGBA
	lift, heading             float32
}

// colours is the studio's colours in l right now, part way through a
// theme switch while one runs. A Paint reads it every time it paints.
func colours(l *theme.Live) palette {
	return palette{
		ink: studioInk.Get(l), night: audioui.Ground.Get(l), panel: studioPanel.Get(l), raised: audioui.Raised.Get(l),
		teal: audioui.Sound.Get(l), sky: audioui.Spread.Get(l), amber: audioui.Near.Get(l), coral: audioui.Over.Get(l),
		edge: studioEdge.Get(l), lift: studioLift.Get(l), heading: studioHeading.Get(l),
	}
}

// quiet is ink at alpha a, for quieter text and icons, raised by the
// theme's lift.
func (pal palette) quiet(a float32) color.NRGBA { return faded(pal.ink, a+(1-a)*pal.lift) }

// head is the teal of the small headings, as LOUDNESS and CHAIN, at the
// theme's strength for them.
func (pal palette) head() color.NRGBA { return faded(pal.teal, pal.heading) }

// outline draws the theme's edge round r, its corners radius round, at
// alpha a.
func (pal palette) outline(p *paint.Painter, r geom.Rect, radius, a float32) {
	if pal.edge.A == 0 || a <= 0 {
		return
	}
	p.RRectStroke(r.Inset(geom.Uniform(0.5)), radius, paint.Solid(color.NRGBA{}), paint.Stroke{Width: 1, Color: faded(pal.edge, a)})
}

// entries gives pal's colours to the studio's tokens and to the audio
// pieces' tokens it shares, so the meters, the waveform and the
// spectrum match the rest of the window.
func (pal palette) entries() []theme.Entry {
	return []theme.Entry{
		theme.Set(studioInk, pal.ink),
		// Toasts wide enough for a driver's two buttons side by side.
		theme.Set(widget.ToastWidth, 400),
		theme.Set(audioui.Ground, pal.night),
		theme.Set(studioPanel, pal.panel),
		theme.Set(audioui.Raised, pal.raised),
		theme.Set(audioui.Sound, pal.teal),
		theme.Set(audioui.Spread, pal.sky),
		theme.Set(audioui.Near, pal.amber),
		theme.Set(audioui.Over, pal.coral),
		theme.Set(studioEdge, pal.edge), theme.Set(studioLift, pal.lift), theme.Set(studioHeading, pal.heading),
	}
}

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 0xff} }

// faded is c at alpha a, from 0 to 1.
func faded(c color.NRGBA, a float32) color.NRGBA {
	c.A = uint8(float32(c.A) * min(max(a, 0), 1))
	return c
}

// mix blends a toward b by t.
// over is c laid over the opaque bg.
func over(c, bg color.NRGBA) color.NRGBA {
	a := float64(c.A) / 255
	ch := func(f, b uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(b)*(1-a))) }
	return color.NRGBA{R: ch(c.R, bg.R), G: ch(c.G, bg.G), B: ch(c.B, bg.B), A: 0xff}
}

func mix(a, b color.NRGBA, t float32) color.NRGBA { return anim.Mix(anim.ColorCodec, a, b, t) }

// shaped is s shaped at size, from the cache.
func shaped(s string, size float32, bold bool) text.Run { return audioui.Shaped(s, size, bold, false) }

// shapedFace is s shaped at size, in the monospaced face for figures
// that change, so they hold still.
func shapedFace(s string, size float32, bold bool) text.Run {
	return audioui.Shaped(s, size, bold, true)
}

// paintFit draws s at size, its top left at at, cut short with an
// ellipsis where it is wider than room, in shaped's faces. Fit keeps
// the cut for the next frame.
func paintFit(p *paint.Painter, s string, size float32, bold bool, at geom.Point, room float32, c color.NRGBA) {
	face := text.InterRegular()
	if bold {
		face = text.InterSemiBold()
	}
	face.Fit(s, size, room).Paint(p, at, c)
}

// clock writes d as minutes, seconds and tenths.
func clock(d time.Duration) string {
	d = max(d, 0)
	t := int(d.Round(100*time.Millisecond) / (100 * time.Millisecond))
	return fmt.Sprintf("%d:%02d.%d", t/600, t/10%60, t%10)
}

// short writes d as minutes and seconds.
func short(d time.Duration) string {
	s := int(max(d, 0).Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// loudnessColor colours a reading by how far it is from the target, in
// l's colours: teal within half a unit, amber within one and a half,
// coral past.
func loudnessColor(l *theme.Live, off float32) color.NRGBA { return audioui.LoudnessColor(l, off) }

// iconButton is a round button with an icon, lit as the pointer comes
// over it, squashed as it is pressed; primary fills it with teal.
type iconButton struct {
	anim.Group
	// from is the icon the button turns from, as turn runs to 1.
	from        *icon.Icon
	turn        *anim.Float
	ic          *icon.Icon
	press       func(*gunim.UI)
	primary     bool
	hover, down *anim.Float
	held        bool
	size        geom.Size
}

func newIconButton(ic *icon.Icon, press func(*gunim.UI)) *iconButton {
	b := &iconButton{ic: ic, press: press, hover: anim.NewFloat(0), down: anim.NewFloat(0),
		turn: anim.NewFloat(1)}
	b.Add(b.hover, b.down, b.turn)
	return b
}

// morph turns the icon into ic, the one turning out as the other turns
// in, as play into pause.
func (b *iconButton) morph(ic *icon.Icon) {
	if ic == b.ic {
		return
	}
	b.from, b.ic = b.ic, ic
	b.turn.Jump(0)
	b.turn.Animate(1, anim.Spring{Response: 0.35, Damping: 0.75})
}

// Focusable implements [gunim.Focusable]: the window's own keys work
// what the buttons do.
func (b *iconButton) Focusable() bool { return false }

// Handle implements [gunim.Handler].
func (b *iconButton) Handle(e input.Event, u *gunim.UI) bool {
	switch e := e.(type) {
	case input.PointerEnter:
		b.hover.Animate(1, anim.Snappy)
	case input.PointerLeave:
		b.hover.Animate(0, anim.Gentle)
		b.down.Animate(0, anim.Gentle)
	case input.PointerDown:
		if e.Button != input.ButtonPrimary {
			return false
		}
		b.held = true
		b.down.Animate(1, anim.Spring{Response: 0.12, Damping: 1})
	case input.PointerUp:
		if !b.held {
			return false
		}
		b.held = false
		b.down.Animate(0, anim.Spring{Response: 0.4, Damping: 0.45})
		if (geom.Rect{Max: b.size.Point()}).Contains(e.Pos) {
			u.Cue(gunim.CuePress, b)
			b.press(u)
		}
	default:
		return false
	}
	u.Invalidate()
	return true
}

// Layout implements [gunim.Node].
func (b *iconButton) Layout(c gunim.Constraints, _ gunim.Frame, _ gunim.Children) geom.Size {
	b.size = c.Max
	return c.Max
}

// Paint implements [gunim.Node].
func (b *iconButton) Paint(p *paint.Painter, f gunim.Frame, box geom.Size, _ gunim.Children) {
	pal := colours(f.Theme)
	mid := geom.Pt(box.W/2, box.H/2)
	defer p.Push(paint.Scale(1-0.1*b.down.Value()+0.04*b.hover.Value(), mid))()
	whole := geom.Rect{Max: box.Point()}
	r := min(box.W, box.H) / 2
	c := pal.quiet(0.8 + 0.2*b.hover.Value())
	switch {
	case b.primary:
		p.ShadowRRect(whole, r, paint.Solid(pal.teal), paint.Shadow{Blur: 14 + 8*b.hover.Value(), Color: faded(pal.teal, 0.4)})
		c = pal.night
	case b.hover.Value() > 0.01:
		p.RRect(whole, r, paint.Solid(faded(pal.ink, 0.08*b.hover.Value())))
	}
	side := min(box.W, box.H) * 0.46
	turn := b.turn.Value()
	draw := func(ic *icon.Icon, alpha, angle float32) {
		if ic == nil || alpha <= 0.01 {
			return
		}
		defer p.Push(paint.Rotate(angle, mid))()
		widget.PaintIcon(p, f.Theme, ic, geom.Rc(mid.X-side/2, mid.Y-side/2, side, side), faded(c, alpha))
	}
	if turn < 1 {
		draw(b.from, 1-turn, turn*math.Pi/2)
	}
	draw(b.ic, min(turn, 1), (turn-1)*math.Pi/2)
}

// valueChip is a value to drag: a label over a figure, which a drag
// across or up moves, the wheel steps and a double-click sets back.
type valueChip struct {
	anim.Group
	label  string
	value  float64
	text   func(v float64) string
	step   float64 // per pixel dragged
	notch  float64 // per notch of the wheel
	lo, hi float64
	reset  float64
	send   func(v float64, u *gunim.UI)
	held   bool
	from   geom.Point
	start  float64
	hover  *anim.Float
	size   geom.Size
}

func newValueChip(label string, show func(float64) string, step, notch, lo, hi, reset float64, send func(float64, *gunim.UI)) *valueChip {
	c := &valueChip{label: label, text: show, step: step, notch: notch, lo: lo, hi: hi, reset: reset, send: send, hover: anim.NewFloat(0)}
	c.Add(c.hover)
	return c
}

// DragsTouch implements [gunim.TouchDragger].
func (c *valueChip) DragsTouch() bool { return c.held }

// Focusable implements [gunim.Focusable].
func (c *valueChip) Focusable() bool { return false }

func (c *valueChip) set(v float64, u *gunim.UI) {
	v = max(c.lo, min(v, c.hi))
	if v != c.value {
		c.value = v
		c.send(v, u)
	}
}

// Handle implements [gunim.Handler].
func (c *valueChip) Handle(e input.Event, u *gunim.UI) bool {
	switch e := e.(type) {
	case input.PointerEnter:
		c.hover.Animate(1, anim.Snappy)
	case input.PointerLeave:
		if !c.held {
			c.hover.Animate(0, anim.Gentle)
		}
	case input.PointerDown:
		if e.Button != input.ButtonPrimary {
			return false
		}
		if e.Clicks == 2 {
			c.set(c.reset, u)
			break
		}
		c.held, c.from, c.start = true, e.Pos, c.value
	case input.PointerMove:
		if !c.held {
			return false
		}
		d := (e.Pos.X - c.from.X) - (e.Pos.Y - c.from.Y)
		fine := 1.0
		if e.Mods.Has(input.ModShift) {
			fine = 0.1
		}
		c.set(c.start+float64(d)*c.step*fine, u)
	case input.PointerUp:
		c.held = false
	case input.Scroll:
		n := float64(e.Notches.Y)
		if n == 0 {
			n = float64(e.Delta.Y) / 40
		}
		c.set(c.value+n*c.notch, u)
	default:
		return false
	}
	u.Invalidate()
	return true
}

// Layout implements [gunim.Node].
func (c *valueChip) Layout(cs gunim.Constraints, _ gunim.Frame, _ gunim.Children) geom.Size {
	c.size = cs.Max
	return cs.Max
}

// Paint implements [gunim.Node].
func (c *valueChip) Paint(p *paint.Painter, f gunim.Frame, box geom.Size, _ gunim.Children) {
	pal := colours(f.Theme)
	whole := geom.Rect{Max: box.Point()}
	fill := faded(pal.ink, 0.05+0.05*c.hover.Value())
	if c.held {
		fill = faded(pal.teal, 0.18)
	}
	p.RRect(whole, 10, paint.Solid(fill))
	pal.outline(p, whole, 10, 1)
	shaped(c.label, 9, true).Paint(p, geom.Pt(10, 6), pal.head())
	paintFit(p, c.text(c.value), 14, true, geom.Pt(10, 19), box.W-14, pal.ink)
}

// pill is a button of words, gunim's own: lit (Active) while on, in
// the accent where primary, in amber where warn says it waits on the
// user, and with a chevron where menu says it opens a menu. A click
// leaves the keyboard where it was, so Space still plays and pauses.
type pill struct {
	*widget.Button
	words               string
	press               func(*gunim.UI)
	primary, warn, menu bool
	lit                 bool
	// warned glides the warning's look, an amber fill and edge, in and
	// out.
	warned *anim.Float
}

func newPill(words string, press func(*gunim.UI)) *pill {
	b := &pill{Button: widget.NewButton(words), words: words, press: press, warned: anim.NewFloat(0)}
	b.Add(b.warned)
	b.KeepFocus = true
	b.OnClick = func(u *gunim.UI) gunim.Intent {
		b.press(u)
		return nil
	}
	return b
}

func (b *pill) setLit(on bool) { b.lit = on }

// Layout implements [gunim.Node]: the button takes the pill's words
// and states, then lays out as gunim's.
// A warning is a state of its own, not a lit pill: its words, fill and
// edge in amber, so it shows by its edge as well as its colour.
func (b *pill) Layout(c gunim.Constraints, f gunim.Frame, kids gunim.Children) geom.Size {
	b.Label, b.Active, b.Chevron = b.words, b.lit && !b.primary && !b.warn, b.menu
	b.Kind = widget.ButtonPlain
	if b.primary {
		b.Kind = widget.ButtonPrimary
	}
	b.Ink, b.Ghost = theme.Token[color.NRGBA]{}, b.warn
	if b.warn {
		b.Ink = audioui.Near
	}
	if want := map[bool]float32{false: 0, true: 1}[b.warn]; b.warned.Target() != want {
		b.warned.Animate(want, anim.Snappy)
	}
	return b.Button.Layout(c, f, kids)
}

// Paint implements [gunim.Node]: gunim's button, over the warning's
// fill and under its edge while it warns.
func (b *pill) Paint(p *paint.Painter, f gunim.Frame, box geom.Size, kids gunim.Children) {
	w := min(max(b.warned.Value(), 0), 1)
	whole := geom.Rect{Max: box.Point()}
	radius := min(widget.ButtonRadius.Get(f.Theme), box.H/2)
	pal := colours(f.Theme)
	fill, edge := pal.warnLook()
	if w > 0.01 {
		p.RRect(whole, radius, paint.Solid(faded(fill, w*float32(fill.A)/255)))
	}
	b.Button.Paint(p, f, box, kids)
	if w > 0.01 {
		p.RRectStroke(whole.Inset(geom.Uniform(0.75)), radius, paint.Solid(color.NRGBA{}), paint.Stroke{Width: 1.5, Color: faded(edge, w)})
	}
}

// warnLook is a warning pill's fill and edge: the fill a card's colour
// tinted amber, solid, so its amber words read the same on any ground.
func (pal palette) warnLook() (fill, edge color.NRGBA) {
	return mix(pal.raised, pal.amber, 0.14), pal.amber
}

// menuPillWidth is the width a pill of words that opens a menu takes in
// th: its words, and its chevron after them.
func menuPillWidth(th *theme.Live, words string) float32 { return probeWidth(th, words, true) }

// pillWidth is the width a pill of words takes in th, as gunim's button
// lays it out: in the theme's button face, text size and scale, with its
// padding.
func pillWidth(th *theme.Live, words string) float32 { return probeWidth(th, words, false) }

// widthProbe is a button laid out to measure pills, one layout at a
// time; probeTheme the theme it measures in before a widget has one.
var (
	widthProbe = struct {
		sync.Mutex
		b *widget.Button
	}{b: widget.NewButton("")}
	probeTheme = sync.OnceValue(func() *theme.Live { return theme.NewLive(darkTheme()) })
)

// probeWidth is the width a button of words takes in th, with a chevron
// after them or not. A nil th is the default theme.
func probeWidth(th *theme.Live, words string, chevron bool) float32 {
	if th == nil {
		th = probeTheme()
	}
	widthProbe.Lock()
	defer widthProbe.Unlock()
	b := widthProbe.b
	b.Label, b.Chevron = words, chevron
	return float32(math.Ceil(float64(b.Layout(gunim.Loose(geom.Sz(1e6, 1e6)), gunim.Frame{Theme: th}, gunim.Children{}).W)))
}
