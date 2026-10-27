package app

import (
	"github.com/boilerplate/ebiten-template/internal/engine/ui/actionmenu"
)

// SequenceSkipper aborts the live Sequence behind the engine-global F7
// "Skip sequence" row. Scenes register a stopper while a Sequence plays and
// clear it when the sequence ends or the scene finishes.
type SequenceSkipper interface {
	HasSkippableSequence() bool
	SkipSequence()
}

// skipPlayer is the minimal player surface PlayerSkipper needs: abort the
// run and report whether it is still live.
type skipPlayer interface {
	IsPlaying() bool
	IsOver() bool
	Stop()
}

// PlayerSkipper adapts a sequence player to SequenceSkipper. Abort is Stop()
// (current + background commands dropped, movement unblocked, bubble/backdrop
// cleared); the scene tail then converges naturally on the next frame.
// OnSkip runs once after a successful abort for scenes needing extra restore
// (e.g. dojo latch + camera + overlay); nil = no extra cleanup.
type PlayerSkipper struct {
	Player skipPlayer
	OnSkip func()
}

// HasSkippableSequence reports whether there is a live sequence to abort.
func (s *PlayerSkipper) HasSkippableSequence() bool {
	return s != nil && s.Player != nil && s.Player.IsPlaying()
}

// SkipSequence aborts the live sequence exactly once. Stale or idle skippers
// are a safe no-op.
func (s *PlayerSkipper) SkipSequence() {
	if !s.HasSkippableSequence() {
		return
	}
	s.Player.Stop()
	if s.OnSkip != nil {
		s.OnSkip()
	}
}

// ClearSequenceSkipper drops the registered stopper slot. Nil-safe.
func ClearSequenceSkipper(ctx *AppContext) {
	if ctx == nil {
		return
	}
	ctx.SequenceSkipper = nil
}

// compositeSkipMenu prepends the global Skip row over the scene menu rows.
type compositeSkipMenu struct {
	title string
	note  string
	rows  []actionmenu.Action
}

func (m *compositeSkipMenu) Title() string                { return m.title }
func (m *compositeSkipMenu) EmptyNote() string            { return m.note }
func (m *compositeSkipMenu) Actions() []actionmenu.Action { return m.rows }

// compositeMenu builds the F7 overlay menu: a single global "Skip sequence"
// row at index 0 while the registered stopper reports a live sequence,
// followed by the scene menu rows unchanged.
func compositeMenu(ctx *AppContext) actionmenu.Menu {
	title := "--- ACTIONS (F7) ---"
	note := "nothing to do"
	var rows []actionmenu.Action
	if ctx != nil && ctx.SequenceSkipper != nil && ctx.SequenceSkipper.HasSkippableSequence() {
		skipper := ctx.SequenceSkipper
		rows = append(rows, actionmenu.Action{
			Text: func() string { return "Skip sequence" },
			Run:  func() { skipper.SkipSequence() },
		})
	}
	if ctx != nil && ctx.ActionMenu != nil {
		if t := ctx.ActionMenu.Title(); t != "" {
			title = t
		}
		if n := ctx.ActionMenu.EmptyNote(); n != "" {
			note = n
		}
		rows = append(rows, ctx.ActionMenu.Actions()...)
	}
	return &compositeSkipMenu{title: title, note: note, rows: rows}
}
