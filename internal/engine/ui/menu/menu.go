package menu

import (
	"image/color"

	"github.com/boilerplate/ebiten-template/internal/engine/assets/font"
	"github.com/boilerplate/ebiten-template/internal/engine/input"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// MenuItem represents a single option in the menu.
type MenuItem struct {
	Label    string
	OnSelect func()
	// OnAdjust, when non-nil, is invoked on left/right input while the item
	// is selected (e.g. volume stepping). The delta is -1 (left) or +1
	// (right); semantics belong to the item's owner.
	OnAdjust func(delta int)
}

// Menu is a reusable vertical list menu with keyboard navigation.
type Menu struct {
	items       []MenuItem
	selected    int
	visible     bool
	fontSize    float64
	itemSpacing float64
	color       color.Color
	selectColor color.Color
	onNavigate  func()
	onSelect    func()
	onCancel    func()
	prevUp      bool
	prevDown    bool
	prevLeft    bool
	prevRight   bool
	prevConfirm bool
	prevCancel  bool
}

// NewMenu creates a new menu with default settings.
func NewMenu() *Menu {
	return &Menu{
		fontSize:    24,
		itemSpacing: 4,
		color:       color.Gray{Y: 128},
		selectColor: color.White,
	}
}

// AddItem adds a menu item with the given label and callback.
func (m *Menu) AddItem(label string, callback func()) {
	m.items = append(m.items, MenuItem{Label: label, OnSelect: callback})
}

// SetItems replaces the menu's items with the given slice and resets the
// selection to the first item.
func (m *Menu) SetItems(items []MenuItem) {
	m.items = items
	m.selected = 0
}

// SetVisible sets the visibility of the menu.
func (m *Menu) SetVisible(visible bool) {
	m.visible = visible
}

// Visible returns whether the menu is visible.
func (m *Menu) Visible() bool {
	return m.visible
}

// SetFontSize sets the font size for menu items.
func (m *Menu) SetFontSize(size float64) {
	m.fontSize = size
}

// FontSize returns the font size used for menu items.
func (m *Menu) FontSize() float64 {
	return m.fontSize
}

// SetItemSpacing sets the spacing between menu items.
func (m *Menu) SetItemSpacing(spacing float64) {
	m.itemSpacing = spacing
}

// ItemSpacing returns the spacing between menu items.
func (m *Menu) ItemSpacing() float64 {
	return m.itemSpacing
}

// UpdateItemLabel updates the label of a menu item at the given index.
func (m *Menu) UpdateItemLabel(index int, label string) {
	if index < 0 || index >= len(m.items) {
		return
	}
	m.items[index].Label = label
}

// SetColor sets the color for unselected items.
func (m *Menu) SetColor(c color.Color) {
	m.color = c
}

// SetSelectColor sets the color for the selected item.
func (m *Menu) SetSelectColor(c color.Color) {
	m.selectColor = c
}

// SetOnNavigate sets a callback for when navigation occurs (e.g., play sound).
func (m *Menu) SetOnNavigate(fn func()) {
	m.onNavigate = fn
}

// SetOnSelect sets a callback for when an item is selected (e.g., play sound).
func (m *Menu) SetOnSelect(fn func()) {
	m.onSelect = fn
}

// SetOnCancel sets a callback for when cancel is pressed.
func (m *Menu) SetOnCancel(fn func()) {
	m.onCancel = fn
}

// SetItemAdjust installs the left/right adjust handler for the item at the
// given index. The delta passed to fn is -1 for left, +1 for right.
func (m *Menu) SetItemAdjust(index int, fn func(delta int)) {
	if index < 0 || index >= len(m.items) {
		return
	}
	m.items[index].OnAdjust = fn
}

// SelectedIndex returns the currently selected item index.
func (m *Menu) SelectedIndex() int {
	return m.selected
}

// Len returns the number of items in the menu.
func (m *Menu) Len() int {
	return len(m.items)
}

// Label returns the label of the item at the given index (empty if out of
// range).
func (m *Menu) Label(i int) string {
	if i < 0 || i >= len(m.items) {
		return ""
	}
	return m.items[i].Label
}

// SetSelected moves the selection highlight to the given index (clamped to
// the valid range).
func (m *Menu) SetSelected(i int) {
	if len(m.items) == 0 {
		return
	}
	if i < 0 {
		i = 0
	}
	if i >= len(m.items) {
		i = len(m.items) - 1
	}
	m.selected = i
}

// Update handles input for menu navigation.
func (m *Menu) Update() {
	if !m.visible {
		return
	}

	cmds := input.CommandsReader()

	// Navigate up
	if cmds.Up && !m.prevUp {
		m.NavigateUp()
	}
	m.prevUp = cmds.Up

	// Navigate down
	if cmds.Down && !m.prevDown {
		m.NavigateDown()
	}
	m.prevDown = cmds.Down

	// Adjust the selected item on left/right (volume-style options). Only
	// items with an OnAdjust handler respond; the rest ignore the keys.
	if len(m.items) > 0 && m.selected >= 0 && m.selected < len(m.items) {
		if fn := m.items[m.selected].OnAdjust; fn != nil {
			if cmds.Left && !m.prevLeft {
				fn(-1)
			}
			if cmds.Right && !m.prevRight {
				fn(+1)
			}
		}
	}
	m.prevLeft = cmds.Left
	m.prevRight = cmds.Right

	// Select
	if cmds.Confirm && !m.prevConfirm {
		m.Select()
	}
	m.prevConfirm = cmds.Confirm

	// Cancel
	if cmds.Cancel && !m.prevCancel {
		m.Cancel()
	}
	m.prevCancel = cmds.Cancel
}

// NavigateUp moves selection up with wrap-around.
func (m *Menu) NavigateUp() {
	if len(m.items) == 0 {
		return
	}
	m.selected--
	if m.selected < 0 {
		m.selected = len(m.items) - 1
	}
	if m.onNavigate != nil {
		m.onNavigate()
	}
}

// NavigateDown moves selection down with wrap-around.
func (m *Menu) NavigateDown() {
	if len(m.items) == 0 {
		return
	}
	m.selected++
	if m.selected >= len(m.items) {
		m.selected = 0
	}
	if m.onNavigate != nil {
		m.onNavigate()
	}
}

// Select triggers the selected item's callback.
func (m *Menu) Select() {
	if len(m.items) == 0 || m.selected < 0 || m.selected >= len(m.items) {
		return
	}
	if m.onSelect != nil {
		m.onSelect()
	}
	if m.items[m.selected].OnSelect != nil {
		m.items[m.selected].OnSelect()
	}
}

// Cancel triggers the cancel callback.
func (m *Menu) Cancel() {
	if m.onCancel != nil {
		m.onCancel()
	}
}

// Draw renders the menu centered at the given position.
func (m *Menu) Draw(screen *ebiten.Image, font *font.FontText, centerX, centerY int) {
	if !m.visible || font == nil || len(m.items) == 0 {
		return
	}

	// Calculate total height to center vertically
	itemHeight := int(m.fontSize + m.itemSpacing)
	totalHeight := len(m.items)*itemHeight - int(m.itemSpacing)
	startY := centerY - totalHeight/2

	for i, item := range m.items {
		y := startY + i*itemHeight

		op := &text.DrawOptions{}
		if i == m.selected {
			op.ColorScale.ScaleWithColor(m.selectColor)
		} else {
			op.ColorScale.ScaleWithColor(m.color)
		}

		// Measure text width for precise centering
		face := font.NewFace(m.fontSize)
		textWidth, _ := text.Measure(item.Label, face, 0)
		op.GeoM.Translate(float64(centerX)-textWidth/2, float64(y))

		font.Draw(screen, item.Label, m.fontSize, op)
	}
}
