package main

import (
	"cmp"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"gorex/internal/layout"
	"gorex/internal/rex"
	"gorex/locales"
)

// Timings and shader parameters for the agent-driven pane highlight
// (docs/DSK-016-agent-pane-highlight.md).
const (
	agentHighlightWindow = 60 * time.Second
	agentPulsePeriod     = 2400 * time.Millisecond
	agentFadeDuration    = 3 * time.Second

	agentGlowFPS       = 30
	agentGlowSteadyFPS = 15
	agentGlowSpeed1    = 300.0
	agentGlowSpeed2    = -400.0
	agentGlowStroke1   = float32(265)
	agentGlowRadius1   = float32(198)
	agentGlowStroke2   = float32(80)
	agentGlowBlur2     = float32(20)
)

var agentGlowEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// agentBorderGlow composites two counter-scrolling rounded-rectangle inner-glow
// layers in a single GPU pass: a wide ambient glow (Layer 1) and a tighter
// 15-tap rotated Poisson-disk blurred edge glow (Layer 2), each modulated by a
// looping vertical alpha ramp (0.8 -> 0.0 -> 0.8). Accent arrives not
// premultiplied and Fragment returns premultiplied RGBA for source-over
// compositing.
var agentBorderGlow = shader.MustCompile(`package main

var Accent vec4
var Stroke1, Radius1, Scroll1 float
var Stroke2, Blur2, Radius2, Scroll2 float
var Fade float

func hash21(p vec2) float {
	q := fract(p*vec2(0.3183099, 0.3678794)) + 0.1
	q = q + dot(q, q+19.19)
	return fract(q.x * q.y)
}

func ringDist(p, size vec2, radius float) float {
	halfRes := size * 0.5
	r := clamp(radius, 0.0, min(halfRes.x, halfRes.y))
	q := abs(p-halfRes) - (halfRes - vec2(r))
	outside := length(max(q, vec2(0.0)))
	inside := min(max(q.x, q.y), 0.0)
	return -(outside + inside - r)
}

func hardStroke(p, size vec2, radius, stroke float) float {
	d := ringDist(p, size, radius)
	halfS := max(stroke*0.5, 1.0)
	return smoothstep(halfS, 0.0, abs(d))
}

func sampleStroke(p, size vec2, radius, stroke, blur, cs, sn float, off vec2) float {
	rot := vec2(off.x*cs-off.y*sn, off.x*sn+off.y*cs)
	return hardStroke(p+rot*blur, size, radius, stroke)
}

func rampAlpha(y, tile, scroll float) float {
	s := mod(scroll, tile)
	if s < 0.0 {
		s += tile
	}
	t := fract((y + s) / tile)
	if t < 0.5 {
		return mix(0.8, 0.0, smoothstep(0.0, 0.5, t))
	}
	return mix(0.0, 0.8, smoothstep(0.5, 1.0, t))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	fade := clamp(Fade, 0.0, 1.0)
	if fade <= 0.0 {
		return vec4(0.0)
	}

	tile := max(size.y, 1.0)
	y := size.y - pos.y

	// Layer 1: wide ambient rounded-rect glow.
	s1 := hardStroke(pos, size, Radius1, Stroke1)
	a1 := 0.0
	if s1 > 0.0 {
		a1 = s1 * fade * rampAlpha(y, tile, Scroll1)
	}

	// Layer 2: tighter edge glow with 15-tap stochastic Poisson-disk blur.
	// Skip the blur across the interior: ringDist is 1-Lipschitz and every tap
	// offset has length < 1.0, so pixels beyond halfS2+blur evaluate to 0.
	blur := max(Blur2, 0.5)
	halfS2 := max(Stroke2*0.5, 1.0)
	d2 := ringDist(pos, size, Radius2)
	a2 := 0.0
	if abs(d2) < halfS2+blur {
		theta := hash21(pos) * 6.2831853
		cs := cos(theta)
		sn := sin(theta)

		sum := smoothstep(halfS2, 0.0, abs(d2)) * 1.00000000
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.5253, -0.1547)) * 0.54895195
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.4254, -0.3611)) * 0.53648497
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.0840, 0.6276)) * 0.44848703
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.6783, 0.2515)) * 0.35109927
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.2049, -0.8231)) * 0.23717542
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.7975, 0.4521)) * 0.18622469
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.8654, -0.1832)) * 0.20909663
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.1521, -0.5736)) * 0.49445322
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.5612, 0.2138)) * 0.48611417
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.1834, 0.3015)) * 0.77952102
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.4421, 0.7531)) * 0.21757231
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.8123, -0.4986)) * 0.16253425
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(-0.7211, -0.6173)) * 0.16495394
		sum += sampleStroke(pos, size, Radius2, Stroke2, blur, cs, sn, vec2(0.2412, -0.9012)) * 0.17540148
		// 6.22071317 matches the reference shader's exact blur normalization.
		a2 = (sum / 6.22071317) * fade * rampAlpha(y, tile, Scroll2)
	}

	// Plain source-over compositing of Layer 2 over Layer 1 (same Accent RGB).
	alpha := clamp(a2+a1*(1.0-a2), 0.0, 1.0)
	return vec4(Accent.rgb*alpha, alpha)
}
`)

var (
	agentGlowAccentU  = agentBorderGlow.Uniform("Accent")
	agentGlowStroke1U = agentBorderGlow.Uniform("Stroke1")
	agentGlowRadius1U = agentBorderGlow.Uniform("Radius1")
	agentGlowScroll1U = agentBorderGlow.Uniform("Scroll1")
	agentGlowStroke2U = agentBorderGlow.Uniform("Stroke2")
	agentGlowBlur2U   = agentBorderGlow.Uniform("Blur2")
	agentGlowRadius2U = agentBorderGlow.Uniform("Radius2")
	agentGlowScroll2U = agentBorderGlow.Uniform("Scroll2")
	agentGlowFadeU    = agentBorderGlow.Uniform("Fade")
	agentGlowPool     = sync.Pool{New: func() any { return agentBorderGlow.NewValues() }}
)

// agentHighlightOn reports whether settings.json leaves agent pane highlighting
// enabled (absent or true).
func agentHighlightOn() bool {
	return prefs.AgentHighlight == nil || *prefs.AgentHighlight
}

// clearAgentLocal clears the pane's agent mark immediately on the UI thread
// when the user types or pastes in the pane, and suppresses stale polls until
// the server records the takeover or receives newer CLI input.
func (p *Pane) clearAgentLocal() {
	if p == nil {
		return
	}
	now := time.Now()
	p.agentCleared = true
	p.agentClearedAt = p.info.AgentActor.LastCLIInputAt
	p.info.AgentActor.Active = false
	if p.info.AgentActor.TookOverAt.IsZero() {
		p.info.AgentActor.TookOverAt = now
	}
}

// reconcileAgent updates the pane's local takeover latch against a fresh
// SessionInfo poll from the server.
func (p *Pane) reconcileAgent(in rex.SessionInfo) {
	if !in.AgentActor.Active || !in.AgentActor.TookOverAt.IsZero() {
		p.agentCleared = false
		return
	}
	if !p.agentCleared {
		return
	}
	if !in.AgentActor.LastCLIInputAt.IsZero() && in.AgentActor.LastCLIInputAt.After(p.agentClearedAt) {
		p.agentCleared = false
		return
	}
	p.info.AgentActor.Active = false
	if p.info.AgentActor.TookOverAt.IsZero() {
		p.info.AgentActor.TookOverAt = time.Now()
	}
}

func isAgentCreatedActor(createdBy string) bool {
	return createdBy == rex.ActorCLI || createdBy == rex.ActorDelegate
}

// agentStateAt reports whether pane p should display the agent border and tab
// badge at now, returning the badge label, fade factor (0..1), and time left
// (0 when the highlight is persistent on an agent-created pane).
func (p *Pane) agentStateAt(now time.Time) (label string, fade float32, rem time.Duration, ok bool) {
	if !agentHighlightOn() || p == nil || p.closed || p.ext != nil || p.agentCleared {
		return "", 0, 0, false
	}
	return agentInfoStateAt(p.info, now)
}

func agentInfoStateAt(in rex.SessionInfo, now time.Time) (label string, fade float32, rem time.Duration, ok bool) {
	act := in.AgentActor
	if !act.Active || !act.TookOverAt.IsZero() || in.Exited {
		return "", 0, 0, false
	}
	label = cmp.Or(
		rex.NormalizeAgentName(act.Agent),
		rex.NormalizeAgentName(in.DelegatedAgent),
		rex.ActorCLI,
	)
	// Agent-created panes (createdBy = "cli" or "delegate") stay highlighted
	// permanently while tookOverAt is empty and the session has not exited.
	if isAgentCreatedActor(act.CreatedBy) {
		return label, 1, 0, true
	}
	// Human-created panes touched by a script use the 60 s CLI idle fade window.
	if act.LastCLIInputAt.IsZero() {
		return "", 0, 0, false
	}
	age := max(now.Sub(act.LastCLIInputAt), 0)
	if age >= agentHighlightWindow {
		return "", 0, 0, false
	}
	rem = agentHighlightWindow - age
	fade = 1
	if rem < agentFadeDuration {
		fade = float32(rem) / float32(agentFadeDuration)
	}
	return label, fade, rem, true
}

func betterAgentRemaining(cand, cur time.Duration) bool {
	if cand == 0 {
		return cur != 0
	}
	if cur == 0 {
		return false
	}
	return cand > cur
}

// agentBadgeAt returns the active agent badge for tab t at now, preferring the
// focused pane when active and otherwise a persistent or freshest pane in t.
func (t *Tab) agentBadgeAt(now time.Time) (label string, fade float32, rem time.Duration, ok bool) {
	if !agentHighlightOn() || t == nil {
		return "", 0, 0, false
	}
	if t.Focus != nil {
		if l, f, r, active := t.Focus.agentStateAt(now); active {
			return l, f, r, true
		}
	}
	for _, p := range t.allPanes() {
		l, f, r, active := p.agentStateAt(now)
		if active && (!ok || betterAgentRemaining(r, rem)) {
			label, fade, rem, ok = l, f, r, true
		}
	}
	return label, fade, rem, ok
}

// tabAccessLabel formats a tab's accessibility label, appending the localized
// agent-operated suffix when agentActive is true.
func tabAccessLabel(name, detail string, agentActive bool) string {
	if !agentActive {
		return name + " " + detail
	}
	return locales.TabAgentOperated(strings.TrimSpace(name + " " + detail))
}

// savedTabAgentBadgeAt returns the active agent badge for an unmounted tab in
// another workspace shown in the sidebar.
func savedTabAgentBadgeAt(now time.Time, t savedTab, hostID string, infos map[string]rex.SessionInfo) (label string, fade float32, rem time.Duration, ok bool) {
	if !agentHighlightOn() || len(infos) == 0 {
		return "", 0, 0, false
	}
	focus := focusedLeaf(t)
	if focus.Host == hostID && focus.SID != "" {
		if in, found := infos[focus.SID]; found {
			if l, f, r, active := agentInfoStateAt(in, now); active {
				return l, f, r, true
			}
		}
	}
	for _, root := range t.Roots() {
		for _, leaf := range layout.Leaves(root) {
			if leaf.Host != hostID || leaf.SID == "" {
				continue
			}
			in, found := infos[leaf.SID]
			if !found {
				continue
			}
			l, f, r, active := agentInfoStateAt(in, now)
			if active && (!ok || betterAgentRemaining(r, rem)) {
				label, fade, rem, ok = l, f, r, true
			}
		}
	}
	return label, fade, rem, ok
}

// agentPulseWave returns a smooth 0..1..0 cosine wave with period
// agentPulsePeriod (2.4 s).
func agentPulseWave(now time.Time) float32 {
	phase := float64(now.UnixNano()) / float64(agentPulsePeriod)
	return float32(0.5 - 0.5*math.Cos(2*math.Pi*phase))
}

// agentGlowScroll returns a wrapped scroll offset in [0, tile) for a layer
// moving at speed DIP/s. When animates is false it returns staticOffset.
func agentGlowScroll(now time.Time, tile, speed, staticOffset float64, animates bool) float32 {
	if tile <= 1 {
		tile = 1
	}
	if !animates {
		return float32(staticOffset)
	}
	s := math.Mod(now.Sub(agentGlowEpoch).Seconds()*speed, tile)
	if s < 0 {
		s += tile
	}
	return float32(s)
}

// paintAgentBorderGlowShader draws the two-layer counter-scrolling border glow
// shader on r. Callers use it on GPU painters; CPU tests may call it directly
// on a small rect to verify shader pixels.
func paintAgentBorderGlowShader(pt *ui.Painter, r ui.Rect, col style.Color, cardR, fade float32, now time.Time, animates bool) {
	minDim := min(r.W, r.H)
	stroke1 := min(agentGlowStroke1, minDim*0.35)
	radius1 := max(cardR, min(agentGlowRadius1, minDim*0.25))
	stroke2 := min(agentGlowStroke2, minDim*0.18)
	blur2 := max(float32(0.5), min(agentGlowBlur2, minDim*0.06))
	tile := max(float64(r.H), 1.0)
	scroll1 := agentGlowScroll(now, tile, agentGlowSpeed1, 0, animates)
	scroll2 := agentGlowScroll(now, tile, agentGlowSpeed2, tile*0.5, animates)

	vals := agentGlowPool.Get().(*shader.Values)
	vals.Color(agentGlowAccentU, col).
		Float(agentGlowStroke1U, stroke1).
		Float(agentGlowRadius1U, radius1).
		Float(agentGlowScroll1U, scroll1).
		Float(agentGlowStroke2U, stroke2).
		Float(agentGlowBlur2U, blur2).
		Float(agentGlowRadius2U, cardR).
		Float(agentGlowScroll2U, scroll2).
		Float(agentGlowFadeU, fade)
	agentBorderGlow.Draw(pt, r, shader.Options{
		Values: vals,
		Radius: cardR,
	})
	agentGlowPool.Put(vals)
}

// drawAgentPaneBorder overlays the electric-blue animated inner-glow border on
// card while p is agent-owned or within the 60 s CLI input window.
func drawAgentPaneBorder(card ui.Element, k *colors, p *Pane, cardR float32) {
	c := ui.Current()
	_, _, rem, ok := p.agentStateAt(c.Now())
	if !ok {
		return
	}
	col := k.agent
	if col.A == 0 {
		col = k.accent
	}
	animates := canAnimateFocused()
	if !animates && rem > 0 {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(rem + 20*time.Millisecond)
	}
	card.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 2 || r.H <= 2 {
			return
		}
		now := pt.Now()
		_, curFade, _, still := p.agentStateAt(now)
		if !still {
			return
		}
		if animates {
			fps := float32(agentGlowSteadyFPS)
			if curFade < 1 {
				fps = float32(agentGlowFPS)
			}
			pt.AnimationFrameRate(ambientFPS(fps))
		}
		if pt.Accelerated() {
			paintAgentBorderGlowShader(pt, r, col, cardR, curFade, now, animates)
			return
		}
		wave := float32(0.55)
		if animates {
			wave = agentPulseWave(now)
		}
		d := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
		rad := concentric(cardR, 1)
		glowAlpha := (0.10 + 0.18*wave) * curFade
		lineAlpha := (0.42 + 0.46*wave) * curFade
		pt.Border(d, col.Alpha(glowAlpha), 3.5, rad)
		pt.Border(d, col.Alpha(lineAlpha), 1.5, rad)
	})
}

// drawAgentTileMark draws the circular agent sparkles icon badge at the
// top-right corner of a program tile fr, framed with a cutout rim so it reads
// cleanly over any brand tile color without needing a text label.
func drawAgentTileMark(p *ui.Painter, fr ui.Rect, k *colors, fade float32) {
	if fade <= 0 {
		return
	}
	col := k.agent
	if col.A == 0 {
		col = k.accent
	}
	const markSize = float32(9)
	const rimPad = float32(1)
	r := ui.Rect{
		X: fr.X + fr.W + 2.5 - markSize,
		Y: fr.Y - 2.5,
		W: markSize,
		H: markSize,
	}
	rim := ui.Rect{
		X: r.X - rimPad,
		Y: r.Y - rimPad,
		W: r.W + 2*rimPad,
		H: r.H + 2*rimPad,
	}
	rimCol := k.panel.Alpha(0.92 * fade)
	inkCol := style.RGBA(255, 255, 255, fade)
	if int(col.R)+int(col.G)+int(col.B) > 450 {
		inkCol = k.panel.Alpha(fade)
	}
	p.Fill(rim, rimCol, rim.W/2)
	p.Fill(r, col.Alpha(fade), r.W/2)
	const iconSize = float32(6)
	ir := ui.Rect{
		X: r.X + (r.W-iconSize)/2,
		Y: r.Y + (r.H-iconSize)/2,
		W: iconSize,
		H: iconSize,
	}
	glyphIn(p, "sparkles", ir, inkCol)
}

// hasHumanInputBytes delegates to rex.HasHumanInputBytes so desktop UI streams
// and the session server share one exact human-input filter.
func hasHumanInputBytes(p []byte) bool {
	return rex.HasHumanInputBytes(p)
}

func isModifierOnlyKey(k ui.Key) bool {
	return k == ui.KeyUnknown || k == ui.KeyBack || k == ui.KeyForward
}

func isNonTypingTerminalShortcut(mods ui.Modifiers, k ui.Key) bool {
	switch mods {
	case ui.Shift:
		return k == ui.KeyPageUp || k == ui.KeyPageDown || k == ui.KeyHome || k == ui.KeyEnd
	case ui.Ctrl | ui.Shift:
		return k == ui.KeyPageUp || k == ui.KeyPageDown || k == ui.KeyHome || k == ui.KeyEnd ||
			k == ui.KeyC || k == ui.KeyA || k == ui.KeyEqual || k == ui.KeyMinus
	case ui.Ctrl:
		return k == ui.KeyInsert || k == ui.KeyEqual || k == ui.KeyMinus || k == ui.Key0
	}
	return false
}
