package main

import (
	"encoding/json"
	"fmt"
	"log"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/marrasen/gunim"
	"github.com/marrasen/gunim/audio/driver"
	"github.com/marrasen/gunim/geom"
	"github.com/marrasen/gunim/install"
	"github.com/marrasen/gunim/theme"
	"github.com/marrasen/gunim/themeedit"
	"github.com/marrasen/gunim/widget"
)

// The settings' dialog: how the studio plays its sound, how it looks,
// and how it takes newer releases. Each change applies as it is made.

type (
	// SettingsDraft is what the settings' dialog shows.
	SettingsDraft struct {
		// Output is how the studio plays, Drivers the drivers it can
		// play through, Panels those of them with a control panel of
		// their own (ASIO drivers), OutputNames the outputs of the
		// driver chosen, by name, and Now how it plays at this moment.
		Output      Output
		Drivers     []string
		Panels      []string
		OutputNames []string
		Now         OutputState
		// Theme is the theme's name, and Edits the changes made to it,
		// as theme.MarshalValues writes them.
		Theme string
		Edits []byte
		// Installed says the studio is installed, Updates how it takes
		// newer releases, and Beta that it takes pre-releases too.
		Installed bool
		Updates   string
		Beta      bool
		// Checking says a look for a newer release is under way, and
		// Checked how the last one went.
		Checking bool
		Checked  string
	}

	// OpenSettings opens the settings' dialog.
	OpenSettings struct{}
	// SettingsClosed says the settings' dialog closed.
	SettingsClosed struct{}
	// ChooseTheme paints the studio in the theme named.
	ChooseTheme struct{ Name string }
	// SaveThemeEdits keeps the changes made to the theme named, as
	// theme.MarshalValues writes them: none takes it back to itself.
	SaveThemeEdits struct {
		Theme string
		Edits []byte
	}
	// SetUpdates sets how the installed studio takes newer releases, as
	// install.UpdateMode names it.
	SetUpdates struct{ Mode string }
	// CheckForUpdates looks for a newer release now, and opens the
	// window to update to one.
	CheckForUpdates struct{}
	// UseSystemSound plays through the system's own sound, in place of
	// a driver.
	UseSystemSound struct{}
)

// settingsTopic is what the settings' dialog watches.
const settingsTopic = "settings"

// updateModes are the ways to take newer releases the settings offer,
// as they name them.
var updateModes = []struct {
	mode install.UpdateMode
	name string
}{
	{install.UpdatesInstall, "Fetch and install them"},
	{install.UpdatesNotify, "Ask first"},
	{install.UpdatesOff, "Look for none"},
}

// The settings' dialog's width, and its width on the Look tab, which
// lookTab is.
const (
	settingsWidth = 600
	wideLook      = 1040
	lookTab       = 1
)

// settingsDialog is the settings' dialog, a tab for each part.
type settingsDialog struct {
	*widget.Dialog
	draft SettingsDraft
	// The sound's: pairs offers the driver's outputs two at a time, by
	// the first of each in firsts, and shows under it where a driver is
	// chosen.
	driver, rate, bits, buffer *widget.Dropdown
	// tabs chooses the page; pages shows the chosen one, tab, of
	// pageList.
	tabs                     *widget.Tabs
	pages                    *widget.Pages
	pageList                 []gunim.Node
	tab                      int
	dither, auto             *widget.Checkbox
	panel                    *widget.Button
	note, now, path, problem *widget.Label
	pairs                    *widget.Dropdown
	firsts                   []int
	pairFold                 *widget.Fold
	// noteFold and problemFold hold the note and the problem, closed
	// while each is empty, so neither leaves a blank line.
	noteFold, problemFold *widget.Fold
	// The look's: editor edits the theme called editing, and the
	// dialog is wideLook wide on its tab. Then the updates'.
	look, updates *widget.Dropdown
	editor        *themeedit.Editor
	editing       string
	beta          *widget.Checkbox
	check         *widget.Button
	installNote   *widget.Label
}

func newSettingsDialog(d SettingsDraft) *settingsDialog {
	dlg := widget.NewDialog("Settings")
	dlg.Width = settingsWidth
	s := &settingsDialog{Dialog: dlg, draft: d}
	set := func() gunim.Intent { return SetOutput{Output: s.output()} }

	s.driver = widget.NewDropdown(widget.Labels(append([]string{systemSound()}, d.Drivers...)...))
	s.driver.Label = "Output"
	s.driver.SetSelected(slices.Index(d.Drivers, d.Output.Driver)+1, nil)
	s.driver.OnChange = func(_ int, _ *gunim.UI) gunim.Intent { return set() }
	s.panel = widget.NewButton("Control panel…")
	s.panel.Tooltip = "The ASIO driver's own settings"
	s.panel.OnClick = widget.Sends(OpenControlPanel{})
	s.pairs = widget.NewDropdown(nil)
	s.pairs.Label = "Outputs"
	s.setPairs(d, nil)
	s.pairs.OnChange = func(_ int, _ *gunim.UI) gunim.Intent { return set() }
	// The outputs sit under the driver, the room between them inside the
	// fold, so a shut fold leaves none.
	pairRow := widget.NewPad(widget.Row(s.pairs))
	pairRow.Padding = theme.Fixed(geom.Insets{Top: 8})
	s.pairFold = widget.NewFold(pairRow, d.Output.Driver != "")

	rates := make([]string, len(outputRates))
	for i, r := range outputRates {
		rates[i] = hz(r)
	}
	s.rate = widget.NewDropdown(widget.Labels(rates...))
	s.rate.Label = "Sample rate"
	s.rate.SetSelected(max(0, slices.Index(outputRates, d.Output.rate())), nil)
	s.rate.OnChange = func(_ int, _ *gunim.UI) gunim.Intent { return set() }

	bits := make([]string, len(bitsChoices))
	for i, c := range bitsChoices {
		bits[i] = c.name
	}
	s.bits = widget.NewDropdown(widget.Labels(bits...))
	s.bits.Label = "Bit depth"
	s.bits.SetSelected(max(0, slices.IndexFunc(bitsChoices, func(c bitsChoice) bool { return c.bits == d.Output.bits() })), nil)
	s.bits.OnChange = func(_ int, _ *gunim.UI) gunim.Intent { return set() }
	s.dither = widget.NewCheckbox("Dither")
	s.dither.SetChecked(d.Output.Dither, nil)
	s.dither.OnChange = func(_ bool, _ *gunim.UI) gunim.Intent { return set() }

	s.auto = widget.NewCheckbox("Auto: grow it each time the sound breaks up")
	s.auto.SetChecked(!d.Output.Fixed, nil)
	s.auto.OnChange = func(_ bool, _ *gunim.UI) gunim.Intent { return set() }
	s.buffer = widget.NewDropdown(widget.Labels(bufferNames(d.Output.rate())...))
	s.buffer.Label = "Buffer size"
	s.buffer.OnChange = func(_ int, _ *gunim.UI) gunim.Intent { return set() }
	s.buffer.SetSelected(nearestBuffer(d.Output.Buffer), nil)

	s.note, s.now, s.path, s.problem = widget.NewLabel(""), widget.NewLabel(""), widget.NewLabel(""), widget.NewLabel("")
	// What the driver means for other programs, and how it plays now,
	// under the controls, quieter than they are.
	for _, l := range []*widget.Label{s.note, s.now, s.path, s.problem} {
		l.Size, l.Color = widget.CaptionSize, widget.CaptionInk
	}
	s.problem.Color = widget.DialogProblem
	// The outputs show where there is a driver to choose, and the
	// control panel's button where one has a panel: an ASIO driver.
	output := widget.Row(s.driver)
	switch {
	case len(d.Panels) > 0:
		output = widget.Column(widget.Row(s.driver, s.panel), s.pairFold)
	case len(d.Drivers) > 0:
		output = widget.Column(output, s.pairFold)
	}
	output.Gap = theme.Fixed[float32](0)
	sound := widget.NewForm()
	sound.Add("Output", output).
		Add("Sample rate", widget.Row(s.rate)).
		Add("Bit depth", widget.Row(s.bits, s.dither)).
		Add("Buffer", s.auto).
		Add("", widget.Row(s.buffer)).
		Add("", s.status())
	soundPage := sound

	labels := make([]string, len(studioThemes))
	for i, t := range studioThemes {
		labels[i] = t.Label
	}
	s.look = widget.NewDropdown(widget.Labels(labels...))
	s.look.Label = "Theme"
	s.look.SetSelected(max(0, slices.IndexFunc(studioThemes, func(t studioTheme) bool { return t.Name == d.Theme })), nil)
	s.look.OnChange = func(i int, _ *gunim.UI) gunim.Intent { return ChooseTheme{Name: studioThemes[i].Name} }
	s.editing = d.Theme
	s.editor = themeedit.New(themeedit.Options{
		Base: editorBase(d.Theme), Overrides: themeEdits(d.Edits), Sections: themeSections(),
		ChosenTitle: "The studio", Preview: newThemePreview(), PreviewTitle: appName,
		// Each change paints the window at once, and is kept as it ends.
		OnChange: func(th theme.Theme, u *gunim.UI) gunim.Intent {
			th.Name = s.editing
			u.UseTheme(th)
			return nil
		},
		OnCommit: func(over theme.Theme, _ *gunim.UI) gunim.Intent { return s.saveEdits(over) },
	})
	lookPage := widget.Column(widget.NewForm().Add("Theme", widget.Row(s.look)), s.editor)
	lookPage.Cross = widget.CrossStretch

	modes := make([]string, len(updateModes))
	for i, m := range updateModes {
		modes[i] = m.name
	}
	s.updates = widget.NewDropdown(widget.Labels(modes...))
	s.updates.Label = "Newer releases"
	s.updates.OnChange = func(i int, _ *gunim.UI) gunim.Intent { return SetUpdates{Mode: string(updateModes[i].mode)} }
	s.beta = widget.NewCheckbox("Beta: take pre-releases too")
	s.beta.SetChecked(d.Beta, nil)
	s.beta.OnChange = func(on bool, _ *gunim.UI) gunim.Intent { return SetBeta{On: on} }
	s.installNote = widget.NewLabel("")
	s.check = widget.NewButton("Check for Updates")
	s.check.OnClick = widget.Sends(CheckForUpdates{})
	updates := widget.NewForm().Add("Newer releases", widget.Row(s.updates)).Add("", s.beta).
		Add("", widget.Row(s.check))
	updatesPage := widget.Column(updates, s.installNote)

	// The titles over the pages, which the dialog fits as each comes in,
	// its height gliding with them.
	pages := []gunim.Node{soundPage, lookPage, updatesPage}
	s.pageList = pages
	s.pages = widget.NewPages(soundPage)
	s.pages.GlideHeight = true
	// A bar of titles alone: the pages are s.pages's, shown from
	// OnChange.
	tabs := widget.NewTabBar("Sound", "Look", "Updates")
	s.tabs = tabs
	// The theme editor wants room for its controls and its preview side
	// by side.
	tabs.OnChange = func(i int, u *gunim.UI) gunim.Intent {
		dlg.Width = settingsWidth
		if i == lookTab {
			dlg.Width = wideLook
		}
		from := geom.Pt(1, 0)
		if i < s.tab {
			from = geom.Pt(-1, 0)
		}
		s.tab = i
		s.pages.Show(pages[i], from, u)
		u.Invalidate()
		return nil
	}
	body := widget.Column(tabs, s.pages)
	body.Cross = widget.CrossStretch
	dlg.Body = body
	dlg.SetButtons("Done", "")
	dlg.OnAccept = widget.Sends(SettingsClosed{})
	dlg.OnDismiss = widget.Sends(SettingsClosed{})
	s.fill(d, nil)
	return s
}

// show takes the draft anew, as the sound plays on and settings change.
func (s *settingsDialog) show(d SettingsDraft, u *gunim.UI) {
	if d.Output.rate() != s.draft.Output.rate() {
		s.buffer.SetItems(widget.Labels(bufferNames(d.Output.rate())...))
	}
	if !slices.Equal(d.OutputNames, s.draft.OutputNames) || d.Output.Pair != s.draft.Output.Pair {
		s.setPairs(d, u)
	}
	s.draft = d
	if d.Theme != s.editing {
		// Another theme picked: its changes are edited from now on.
		s.editing = d.Theme
		s.editor.SetBase(editorBase(d.Theme), u)
		s.editor.SetOverrides(themeEdits(d.Edits), u)
	}
	if i := slices.Index(d.Drivers, d.Output.Driver) + 1; i != s.driver.Selected() {
		// The output changed outside the dialog, as from the toast of a
		// driver that failed.
		s.driver.SetSelected(i, u)
	}
	s.fill(d, u)
	u.Invalidate()
}

// fill sets what follows from the draft: which choices apply, the
// buffer an auto buffer has grown to, and what the sound does now.
func (s *settingsDialog) fill(d SettingsDraft, u *gunim.UI) {
	// A driver that failed to start opens its control panel too: a
	// change there may let it. Only an ASIO driver has one.
	s.panel.Disabled = !slices.Contains(d.Panels, d.Output.Driver)
	s.panel.Why = ""
	if d.Output.Driver != "" && s.panel.Disabled {
		s.panel.Why = d.Output.Driver + " has no control panel of its own"
	}
	s.pairs.Disabled = d.Output.Driver == ""
	s.pairFold.SetOpen(d.Output.Driver != "", u)
	s.dither.Disabled = d.Output.bits() == 32
	s.buffer.Disabled = !d.Output.Fixed
	if !d.Output.Fixed && d.Now.Frames > 0 {
		s.buffer.SetSelected(nearestBuffer(int(d.Now.Frames)), u)
	}
	i := slices.IndexFunc(updateModes, func(m struct {
		mode install.UpdateMode
		name string
	}) bool {
		return string(m.mode) == d.Updates
	})
	s.updates.SetSelected(max(0, i), u)
	s.updates.Disabled = !d.Installed
	s.check.Disabled = !d.Installed || d.Checking
	s.installNote.Text = d.Checked
	if d.Checking {
		s.installNote.Text = "Checking for updates…"
	}
	if !d.Installed {
		s.installNote.Text = "The studio takes newer releases once it is installed."
	}
	s.note.Text = driverNote(d.Output.Driver)
	defer func() {
		s.noteFold.SetOpen(s.note.Text != "", u)
		s.problemFold.SetOpen(s.problem.Text != "", u)
	}()
	s.now.Text, s.path.Text, s.problem.Text = soundNow(d.Now), soundPath(d), soundProblem(d)
}

// status is the lines under the sound's controls, close together: the
// driver's note, how it plays now, and what is wrong.
func (s *settingsDialog) status() *widget.Flex {
	s.noteFold, s.problemFold = widget.NewFold(s.note, false), widget.NewFold(s.problem, false)
	col := widget.Column(s.noteFold, s.now, s.path, s.problemFold)
	col.Gap = theme.Fixed[float32](2)
	return col
}

// setPairs offers the pairs of the driver's outputs, the one kept
// chosen.
func (s *settingsDialog) setPairs(d SettingsDraft, u *gunim.UI) {
	firsts, labels := outputPairs(d.OutputNames, d.Output.Pair)
	s.firsts = firsts
	s.pairs.SetItems(widget.Labels(labels...))
	s.pairs.SetSelected(slices.Index(firsts, d.Output.Pair), u)
}

// saveEdits asks to keep over as the changes to the theme edited.
func (s *settingsDialog) saveEdits(over theme.Theme) gunim.Intent {
	in := SaveThemeEdits{Theme: s.editing}
	if over.Len() > 0 {
		data, err := theme.MarshalValues(over)
		if err != nil {
			log.Printf("mastering: keeping the theme's changes: %v", err)
			return nil
		}
		in.Edits = data
	}
	return in
}

// editorBase is the theme called name, as the theme editor starts from
// it: named in the words the theme menu uses, for its header.
func editorBase(name string) theme.Theme {
	t := studioThemeNamed(name)
	th := t.Theme
	th.Name = t.Label
	return th
}

// output returns the sound's settings as the dialog shows them.
func (s *settingsDialog) output() Output {
	o := Output{Rate: outputRates[max(0, min(s.rate.Selected(), len(outputRates)-1))], Dither: s.dither.Checked(),
		Fixed: !s.auto.Checked(), Buffer: bufferSizes[max(0, min(s.buffer.Selected(), len(bufferSizes)-1))]}
	if i := s.driver.Selected() - 1; i >= 0 && i < len(s.draft.Drivers) {
		o.Driver = s.draft.Drivers[i]
	}
	if i := s.pairs.Selected(); i >= 0 && i < len(s.firsts) {
		o.Pair = s.firsts[i]
	}
	if b := bitsChoices[max(0, min(s.bits.Selected(), len(bitsChoices)-1))].bits; b != 32 {
		o.Bits = b
	}
	return o
}

// bits returns the bits o plays in, 32 for floats.
func (o Output) bits() int {
	if o.Bits == 16 || o.Bits == 24 {
		return o.Bits
	}
	return 32
}

// systemSound names the system's own sound, as the output choices
// list it.
func systemSound() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows sound"
	case "linux":
		return "PulseAudio or PipeWire"
	}
	return "System sound"
}

// hz writes a rate as kilohertz.
func hz(r int) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(r)/1000), ".0") + " kHz"
}

// bufferNames names the buffer sizes, in samples and in time at rate.
func bufferNames(rate int) []string {
	out := make([]string, len(bufferSizes))
	for i, n := range bufferSizes {
		out[i] = fmt.Sprintf("%d samples · %s", n, ms(time.Duration(int64(n)*int64(time.Second)/int64(rate))))
	}
	return out
}

// ms writes d as whole milliseconds.
func ms(d time.Duration) string {
	return fmt.Sprintf("%d ms", d.Round(time.Millisecond)/time.Millisecond)
}

// nearestBuffer returns the buffer size nearest n samples, by its
// place.
func nearestBuffer(n int) int {
	best := 0
	for i, b := range bufferSizes {
		if abs(b-n) < abs(bufferSizes[best]-n) {
			best = i
		}
	}
	return best
}

func abs(n int) int { return max(n, -n) }

// soundNow says how far ahead the sound plays now, and how often it
// broke up.
func soundNow(n OutputState) string {
	if n.Silent {
		return "No sound plays."
	}
	s := fmt.Sprintf("The buffer is %d samples now, %s.", n.Frames, ms(n.Latency))
	switch n.Dropouts {
	case 0:
	case 1:
		s += " The sound broke up once."
	default:
		s += fmt.Sprintf(" The sound broke up %d times.", n.Dropouts)
	}
	return s
}

// driverNote says what choosing the driver of the name means for the
// computer's other programs, where it means something.
func driverNote(name string) string {
	if strings.HasPrefix(name, driver.ALSAPrefix) {
		return "The studio has this card to itself, for the shortest delay. Other programs can't play through it while it is chosen."
	}
	return ""
}

// soundPath says what the sound passes through on its way out, and
// where the system resamples it.
func soundPath(d SettingsDraft) string {
	n := d.Now
	if n.Silent {
		return ""
	}
	if n.Driver != "" {
		s := fmt.Sprintf("%s plays it at %s", n.Driver, hz(n.Rate))
		switch {
		case n.DriverBits == 0:
		case n.DriverFloat:
			s += fmt.Sprintf(", in %d-bit float samples", n.DriverBits)
		default:
			s += fmt.Sprintf(", in %d-bit integer samples", n.DriverBits)
		}
		if n.DriverBuffer > 0 {
			s += fmt.Sprintf(", %d at a time", n.DriverBuffer)
		}
		return s + "."
	}
	if n.DeviceRate != 0 && n.DeviceRate != n.Rate {
		where := "the system's sound settings"
		if runtime.GOOS == "windows" {
			where = "Windows' sound settings, under the device's advanced properties"
		}
		s := fmt.Sprintf("The system resamples it to %s for the device. To hear %s as it is, set the device to %s in %s",
			hz(n.DeviceRate), hz(n.Rate), hz(n.Rate), where)
		switch {
		case slices.ContainsFunc(d.Drivers, func(n string) bool { return strings.HasPrefix(n, driver.ALSAPrefix) }):
			s += ", or choose the sound card under ALSA, which plays to it directly"
		case len(d.Panels) > 0:
			s += ", or choose an ASIO driver"
		}
		return s + "."
	}
	return fmt.Sprintf("The system plays it at %s.", hz(n.Rate))
}

// soundProblem says why the output chosen plays otherwise, and, where
// the system's sound plays in place of a driver, says so. Before that
// it says where the driver lacks the outputs kept.
func soundProblem(d SettingsDraft) string {
	p := d.Now.Problem
	if p != "" && d.Output.Driver != "" && d.Now.Driver == "" && !d.Now.Silent {
		p += ". " + systemSound() + " plays in its place."
	}
	if pp := pairProblem(d); pp != "" {
		p = strings.TrimSpace(pp + " " + p)
	}
	return p
}

// pairProblem says where the driver chosen lacks the outputs kept: the
// sound meant for one it lacks plays nowhere.
func pairProblem(d SettingsDraft) string {
	o := d.Output
	if o.Driver == "" || hasPair(d.OutputNames, o.Pair) {
		return ""
	}
	if o.Pair+1 == len(d.OutputNames) {
		return fmt.Sprintf("%s has no output %d, so the right channel plays nowhere. Choose other outputs.", o.Driver, o.Pair+2)
	}
	return fmt.Sprintf("%s has no outputs %d and %d, so nothing plays on them. Choose other outputs.", o.Driver, o.Pair+1, o.Pair+2)
}

// The app's half of the dialog.

// settingsDraft is the settings' dialog's state.
func (a *app) settingsDraft() SettingsDraft {
	return SettingsDraft{Output: a.output, Drivers: a.drivers, Panels: a.panels, OutputNames: a.outputNames, Now: a.d.outputState(), Theme: a.theme, Edits: a.themeEdits[a.theme],
		Installed: a.installed != nil, Updates: a.updatesMode(), Beta: a.Beta, Checking: a.checking, Checked: a.checked}
}

// updatesMode is how the installed studio takes newer releases.
func (a *app) updatesMode() string {
	if a.installed == nil {
		return ""
	}
	return string(a.installed.Updates)
}

// openSettings opens the settings' dialog, or closes it.
func (a *app) openSettings(open bool) {
	if a.c == nil || open == a.settingsOpen {
		return
	}
	a.settingsOpen = open
	var err error
	if open {
		a.drivers, a.panels = listDrivers()
		a.outputNames = driverOutputs(a.output.Driver)
		a.installed, _ = install.Find(installer())
		a.settingsTick = time.NewTicker(500 * time.Millisecond)
		err = a.c.Mount(gunim.Root, "settings", "settings", a.settingsDraft(), settingsTopic)
	} else {
		a.settingsTick.Stop()
		a.settingsTick = nil
		err = a.c.Unmount("settings")
	}
	if err != nil {
		log.Print(err)
	}
}

// saveThemeEdits keeps the changes made to a theme, and gives the
// window the theme with them, to take at its name. The window wears
// them already: the editor put them on as they were made.
func (a *app) saveThemeEdits(in SaveThemeEdits) {
	if themeNamed(in.Theme) != in.Theme || (len(in.Edits) > 0 && !json.Valid(in.Edits)) {
		return
	}
	if len(in.Edits) == 0 {
		delete(a.themeEdits, in.Theme)
	} else {
		if a.themeEdits == nil {
			a.themeEdits = map[string]json.RawMessage{}
		}
		a.themeEdits[in.Theme] = in.Edits
	}
	a.writeSettings()
	a.registerEdited(in.Theme)
}

// registerEdited gives the window the theme called name with the
// changes made to it, to take at its name.
func (a *app) registerEdited(name string) {
	for _, w := range a.plugWins {
		w.w.RegisterTheme(a.themed(name))
	}
	if a.registerTheme == nil {
		return
	}
	a.registerTheme(a.themed(name))
}

// themed is the theme called name, with the changes made to it.
func (a *app) themed(name string) theme.Theme {
	return themeEdits(a.themeEdits[name]).Over(studioThemeNamed(name).Theme)
}

// listDrivers lists the drivers the studio can play through, by name,
// and those of them with a control panel of their own: ASIO drivers,
// on Windows. A test puts a function of its own here.
var listDrivers = func() (names, panels []string) {
	ds, err := driver.Drivers()
	if err != nil {
		log.Printf("mastering: listing the drivers: %v", err)
	}
	for _, d := range ds {
		names = append(names, d.Name)
		if d.CLSID != "" {
			panels = append(panels, d.Name)
		}
	}
	return names, panels
}

// driverOutputs returns the names of the outputs of the driver
// named, or none where it can't say; a test puts a function of its own
// here.
var driverOutputs = func(name string) []string {
	if name == "" {
		return nil
	}
	_, outs, err := driver.Channels(name)
	if err != nil {
		log.Printf("mastering: the outputs of %s: %v", name, err)
		return nil
	}
	return outs
}

// setOutput has the studio play as o says, and keeps it. Another driver
// chosen tells its outputs, and where it lacks the pair kept, the sound
// plays on its first two.
func (a *app) setOutput(o Output) {
	was := a.output.Driver
	a.output = o
	err := a.d.openOutput(a.output)
	if o.Driver != was {
		// Asked once it plays: a driver can't say while another does.
		a.outputNames = driverOutputs(o.Driver)
		if !hasPair(a.outputNames, o.Pair) {
			a.output.Pair = 0
			err = a.d.openOutput(a.output)
		}
	}
	a.writeSettings()
	if err != nil {
		a.Note = "The sound: " + err.Error()
	}
	a.tellFallback()
}

// problemWhy is a driver's problem without the name of the package
// that tells it, as "asio: " or "jack: ", for a person to read.
func problemWhy(p string) string {
	if pkg, rest, ok := strings.Cut(p, ": "); ok && pkg != "" && strings.IndexFunc(pkg, func(r rune) bool { return r < 'a' || r > 'z' }) < 0 {
		return rest
	}
	return p
}

// tellFallback has the window ask about a driver chosen that failed to
// start, while the system's sound plays in its place, and stop asking
// once the driver plays or another output is chosen.
func (a *app) tellFallback() {
	st := a.d.outputState()
	if a.output.Driver == "" || st.Driver != "" || st.Silent {
		a.Fallback, a.FallbackWhy, a.FallbackPanel = "", "", false
		return
	}
	why := problemWhy(st.Problem)
	if a.Fallback != a.output.Driver || a.FallbackWhy != why {
		if !slices.Contains(a.drivers, a.output.Driver) {
			a.drivers, a.panels = listDrivers()
		}
		a.Fallback, a.FallbackWhy = a.output.Driver, why
		a.FallbackPanel = slices.Contains(a.panels, a.output.Driver)
		a.Fallbacks++
	}
}

// checkForUpdates looks for a newer release, in the background, as the
// settings ask; checks carries what it found.
func (a *app) checkForUpdates() {
	if a.checking {
		return
	}
	a.checking, a.checked = true, ""
	go func() {
		// Made anew, so Beta as it is now holds.
		r, newer, err := install.Check(a.ctx, installer())
		select {
		case a.checks <- checked{r, newer, err}:
		case <-a.ctx.Done():
		}
	}()
}

// checked is what a look for a newer release found.
type checked struct {
	release install.Release
	newer   bool
	err     error
}

// tookCheck takes what a look for a newer release found: a newer one
// opens gunim's window to update to it, which restarts the studio.
func (a *app) tookCheck(c checked) {
	a.checking = false
	switch {
	case c.err != nil:
		a.checked = "Couldn't check: " + c.err.Error()
	case !c.newer:
		a.checked = appName + " " + strings.TrimPrefix(version, "v") + " is up to date."
	case a.gunim == nil:
		a.checked = strings.TrimPrefix(c.release.Version, "v") + " is out."
	default:
		a.checked = strings.TrimPrefix(c.release.Version, "v") + " is out: its window shows what it brings."
		u := install.Update{Release: c.release, Quit: a.quitForUpdate}
		if err := install.ShowUpdate(a.ctx, a.gunim, installer(), u); err != nil {
			a.checked = "Couldn't open the update: " + err.Error()
		}
	}
}

// quitForUpdate asks the studio to close, as the new release it updated
// to starts: as Quit does, asking first of changes not saved.
func (a *app) quitForUpdate() error {
	select {
	case a.quitNow <- struct{}{}:
	case <-a.ctx.Done():
	}
	return nil
}

// ticks returns the channel the settings' dialog is told anew on, or
// nil while it is closed.
func (a *app) ticks() <-chan time.Time {
	if a.settingsTick == nil {
		return nil
	}
	return a.settingsTick.C
}

// handleSettings takes what the settings' dialog sends.
func (a *app) handleSettings(in gunim.Intent) {
	switch in := in.(type) {
	case OpenSettings:
		a.openSettings(true)
	case SettingsClosed:
		a.openSettings(false)
	case SetOutput:
		a.setOutput(in.Output)
	case OpenControlPanel:
		// The driver's settings show until closed: the studio plays on.
		go func() {
			if err := a.d.controlPanel(); err != nil {
				log.Print(err)
			}
		}()
	case ChooseTheme:
		a.theme = themeNamed(in.Name)
		a.writeSettings()
		if a.c != nil {
			_ = a.c.SetTheme(a.theme)
		}
		for _, w := range a.plugWins {
			_ = w.c.SetTheme(themeNamed(a.theme))
		}
	case SaveThemeEdits:
		a.saveThemeEdits(in)
	case CheckForUpdates:
		a.checkForUpdates()
	case UseSystemSound:
		o := a.output
		o.Driver = ""
		a.handleSettings(SetOutput{Output: o})
	case SetUpdates:
		if err := install.SetUpdates(installer(), install.UpdateMode(in.Mode)); err != nil {
			a.Note = err.Error()
		}
		a.installed, _ = install.Find(installer())
	}
}
