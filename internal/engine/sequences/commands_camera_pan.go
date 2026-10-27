package sequences

import (
	"github.com/boilerplate/ebiten-template/internal/engine/app"
	"github.com/boilerplate/ebiten-template/internal/engine/data/config"
	"github.com/boilerplate/ebiten-template/internal/engine/render/camera"
	"github.com/boilerplate/ebiten-template/internal/engine/scene"
)

// CameraPanRightCommand pans the camera horizontally to the right clamp of its
// bounds (Bounds.Max.X - Width()/2), keeping Y frozen at the actual center
// snapshotted in Init. The target derives from Bounds at Init so no hardcoded
// world coordinates are needed in sequence JSON. SetCenter applies the
// controller's bounds clamping on every step.
type CameraPanRightCommand struct {
	Duration int // frames; <=0 = instant
	camera   *camera.Controller
	startX   float64
	startY   float64
	targetX  float64
	timer    int
}

func (c *CameraPanRightCommand) Init(appContext any) {
	if config.Get().SkipSequences {
		return
	}
	ctx, ok := appContext.(*app.AppContext)
	if !ok || ctx == nil || ctx.SceneManager == nil {
		return
	}
	currentScene := ctx.SceneManager.CurrentScene()
	if currentScene == nil {
		return
	}

	// Try to get camera from TilemapScene or scenes that embed it.
	var cam *camera.Controller
	if tilemapScene, ok := currentScene.(*scene.TilemapScene); ok {
		cam = tilemapScene.Camera()
	} else if provider, ok := currentScene.(interface{ Camera() *camera.Controller }); ok {
		// For scenes that embed TilemapScene like PhasesScene.
		cam = provider.Camera()
	}
	if cam == nil {
		return
	}

	c.camera = cam
	c.startX, c.startY = cam.GetActualCenter()
	c.targetX = c.startX
	b := cam.Bounds()
	if b == nil {
		c.camera = nil
		return
	}
	c.targetX = float64(b.Max.X) - cam.Width()/2
	c.timer = 0
}

func (c *CameraPanRightCommand) Update() bool {
	if config.Get().SkipSequences {
		return true
	}
	if c.camera == nil {
		return true
	}
	if c.Duration <= 0 {
		c.camera.SetCenter(c.targetX, c.startY)
		return true
	}
	c.timer++
	progress := float64(c.timer) / float64(c.Duration)
	if progress >= 1 {
		c.camera.SetCenter(c.targetX, c.startY)
		return true
	}
	c.camera.SetCenter(c.startX+(c.targetX-c.startX)*progress, c.startY)
	return false
}
