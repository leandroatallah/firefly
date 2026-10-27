package sequences

import (
	"log"

	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/contracts/dialogue"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
)

// DialogueBackdropCommand adds one accumulating image panel behind dialogue.
type DialogueBackdropCommand struct {
	ImagePath  string
	Slot       string
	FadeFrames int

	handle dialogue.BackdropHandle
}

func (c *DialogueBackdropCommand) Init(appContext any) {
	// Skipped sequences show no backdrop panels.
	if config.Get().SkipSequences {
		c.handle = completedBackdropHandle{}
		return
	}
	ctx, ok := appContext.(*app.AppContext)
	if !ok || ctx == nil || ctx.DialogueBackdrop == nil {
		c.handle = completedBackdropHandle{}
		return
	}

	slot := normalizeBackdropSlot(c.Slot)
	c.handle = ctx.DialogueBackdrop.Add(dialogue.BackdropPanel{
		ImagePath:  c.ImagePath,
		Slot:       slot,
		FadeFrames: c.FadeFrames,
	})
	if c.handle == nil {
		log.Printf("dialogue backdrop %q returned a nil handle", c.ImagePath)
		c.handle = completedBackdropHandle{}
	}
}

func (c *DialogueBackdropCommand) Update() bool {
	if c.handle == nil {
		return true
	}
	return c.handle.Done()
}

// ClearDialogueBackdropsCommand removes every active dialogue backdrop.
type ClearDialogueBackdropsCommand struct{}

func (c *ClearDialogueBackdropsCommand) Init(appContext any) {
	ctx, ok := appContext.(*app.AppContext)
	if ok && ctx != nil && ctx.DialogueBackdrop != nil {
		ctx.DialogueBackdrop.Clear()
	}
}

func (c *ClearDialogueBackdropsCommand) Update() bool { return true }

type completedBackdropHandle struct{}

func (completedBackdropHandle) Done() bool { return true }

func normalizeBackdropSlot(slot string) dialogue.BackdropSlot {
	switch dialogue.BackdropSlot(slot) {
	case dialogue.BackdropLeft, dialogue.BackdropRight, dialogue.BackdropFullscreen:
		return dialogue.BackdropSlot(slot)
	default:
		return dialogue.BackdropCenter
	}
}
