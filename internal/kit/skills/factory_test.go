package kitskills

import (
	"testing"

	"github.com/boilerplate/ebiten-template/internal/engine/contracts/combat"
	"github.com/boilerplate/ebiten-template/internal/engine/data/schemas"
	"github.com/boilerplate/ebiten-template/internal/engine/entity/actors"
	"github.com/boilerplate/ebiten-template/internal/engine/skill"
)

func ptrBool(b bool) *bool {
	return &b
}

type mockInventory struct {
	activeWeaponFunc func() combat.Weapon
}

func (m *mockInventory) AddWeapon(weapon combat.Weapon)          {}
func (m *mockInventory) ActiveWeapon() combat.Weapon             { return m.activeWeaponFunc() }
func (m *mockInventory) SwitchNext()                             {}
func (m *mockInventory) SwitchPrev()                             {}
func (m *mockInventory) SwitchTo(index int)                      {}
func (m *mockInventory) HasAmmo(weaponID string) bool            { return false }
func (m *mockInventory) ConsumeAmmo(weaponID string, amount int) {}
func (m *mockInventory) SetAmmo(weaponID string, amount int)     {}
func (m *mockInventory) Update()                                 {}

func TestFromConfig_AllSkillsEnabled(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Movement: &schemas.MovementConfig{Enabled: ptrBool(true)},
		Jump:     &schemas.JumpConfig{Enabled: ptrBool(true), JumpCutMultiplier: 0.4},
		Dash:     &schemas.DashConfig{Enabled: ptrBool(true)},
		Shooting: &schemas.ShootingConfig{Enabled: ptrBool(true), CooldownFrames: 15},
	}

	mockInv := &mockInventory{
		activeWeaponFunc: func() combat.Weapon { return nil },
	}

	deps := SkillDeps{Inventory: mockInv}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 4 {
		t.Errorf("expected 4 skills, got %d", len(skills))
	}

	// Verify Jump skill has correct cut multiplier
	var jumpSkill *JumpSkill
	for _, s := range skills {
		if js, ok := s.(*JumpSkill); ok {
			jumpSkill = js
			break
		}
	}
	if jumpSkill == nil {
		t.Fatal("jump skill not found")
	}
	if jumpSkill.jumpCutMultiplier != 0.4 {
		t.Errorf("expected jump cut multiplier 0.4, got %f", jumpSkill.jumpCutMultiplier)
	}

	// Verify Shooting skill exists
	var shootingSkill *ShootingSkill
	for _, s := range skills {
		if ss, ok := s.(*ShootingSkill); ok {
			shootingSkill = ss
			break
		}
	}
	if shootingSkill == nil {
		t.Fatal("shooting skill not found")
	}
}

func TestFromConfig_NilConfig(t *testing.T) {
	deps := SkillDeps{}
	skills := FromConfig(nil, nil, deps)

	if len(skills) != 0 {
		t.Errorf("expected empty slice for nil config, got %d skills", len(skills))
	}
}

func TestFromConfig_DisabledSkills(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Movement: &schemas.MovementConfig{Enabled: ptrBool(false)},
		Jump:     &schemas.JumpConfig{Enabled: ptrBool(false)},
		Dash:     &schemas.DashConfig{Enabled: ptrBool(false)},
		Shooting: &schemas.ShootingConfig{Enabled: ptrBool(false)},
	}

	mockInv := &mockInventory{
		activeWeaponFunc: func() combat.Weapon { return nil },
	}

	deps := SkillDeps{Inventory: mockInv}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 0 {
		t.Errorf("expected 0 skills when all disabled, got %d", len(skills))
	}
}

func TestFromConfig_MissingInventory(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Movement: &schemas.MovementConfig{Enabled: ptrBool(true)},
		Jump:     &schemas.JumpConfig{Enabled: ptrBool(true)},
		Dash:     &schemas.DashConfig{Enabled: ptrBool(true)},
		Shooting: &schemas.ShootingConfig{Enabled: ptrBool(true)},
	}
	deps := SkillDeps{Inventory: nil}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 3 {
		t.Errorf("expected 3 skills (shooting skipped), got %d", len(skills))
	}

	// Verify shooting skill is not present
	for _, s := range skills {
		if _, ok := s.(*ShootingSkill); ok {
			t.Fatal("shooting skill should not be present when Inventory is nil")
		}
	}
}

func TestFromConfig_PartialConfig(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Jump: &schemas.JumpConfig{Enabled: ptrBool(true)},
		Dash: &schemas.DashConfig{Enabled: ptrBool(true)},
	}
	deps := SkillDeps{}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 2 {
		t.Errorf("expected 2 skills, got %d", len(skills))
	}
}

func TestFromConfig_JumpCallbackAttached(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Jump: &schemas.JumpConfig{Enabled: ptrBool(true)},
	}
	deps := SkillDeps{
		OnJump: func(b interface{}) {},
	}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(skills))
	}

	jumpSkill, ok := skills[0].(*JumpSkill)
	if !ok {
		t.Fatal("expected JumpSkill")
	}

	if jumpSkill.OnJump == nil {
		t.Fatal("OnJump callback not attached")
	}
}

func TestFromConfig_NilSubConfigs(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Movement: nil,
		Jump:     nil,
		Dash:     nil,
		Shooting: nil,
	}
	deps := SkillDeps{}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 0 {
		t.Errorf("expected 0 skills for all nil sub-configs, got %d", len(skills))
	}
}

// --- GameSkills hook (game-layer extension point) ---

type stubSkill struct{ skill.SkillBase }

func TestFromConfig_GameSkillsHook_AppendsReturnedSkills(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Jump: &schemas.JumpConfig{Enabled: ptrBool(true)},
	}
	custom := &stubSkill{}
	deps := SkillDeps{
		GameSkills: func(_ *actors.Character) []skill.Skill {
			return []skill.Skill{custom}
		},
	}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 2 {
		t.Fatalf("expected 2 skills (jump + hook), got %d", len(skills))
	}
	if skills[1] != custom {
		t.Errorf("expected hook skill appended last, got %T", skills[1])
	}
}

func TestFromConfig_GameSkillsHook_NilHookIsNoOp(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Jump: &schemas.JumpConfig{Enabled: ptrBool(true)},
	}
	deps := SkillDeps{} // GameSkills nil

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill when hook nil, got %d", len(skills))
	}
}

func TestFromConfig_GameSkillsHook_EmptyReturnIsNoOp(t *testing.T) {
	cfg := &schemas.SkillsConfig{
		Jump: &schemas.JumpConfig{Enabled: ptrBool(true)},
	}
	deps := SkillDeps{
		GameSkills: func(_ *actors.Character) []skill.Skill { return nil },
	}

	skills := FromConfig(nil, cfg, deps)

	if len(skills) != 1 {
		t.Fatalf("expected 1 skill when hook returns nil, got %d", len(skills))
	}
}

func TestFromConfig_GameSkillsHook_InvokedWithChar(t *testing.T) {
	cfg := &schemas.SkillsConfig{}
	var received *actors.Character
	char := &actors.Character{}
	deps := SkillDeps{
		GameSkills: func(c *actors.Character) []skill.Skill {
			received = c
			return nil
		},
	}

	FromConfig(char, cfg, deps)

	if received != char {
		t.Fatal("GameSkills hook was not invoked with the character")
	}
}

// --- Story 058: Movement Mode discriminator (T-F1..T-F4) ---

// TestFromConfig_MovementMode covers all Mode discriminator cases in one table-driven test.
// T-F1: "eight_dir" -> EightDirectionalMovementSkill
// T-F2: "horizontal" -> HorizontalMovementSkill
// T-F3: "" (empty) -> HorizontalMovementSkill (backward-compatible default)
// T-F4: unknown mode -> HorizontalMovementSkill (fallback, no panic)
func TestFromConfig_MovementMode(t *testing.T) {
	type wantType int
	const (
		wantHorizontal wantType = iota
		wantEightDir
	)

	tests := []struct {
		name     string
		mode     string
		wantKind wantType
	}{
		{name: "eight_dir produces EightDirectionalMovementSkill", mode: "eight_dir", wantKind: wantEightDir},
		{name: "horizontal produces HorizontalMovementSkill", mode: "horizontal", wantKind: wantHorizontal},
		{name: "empty mode defaults to HorizontalMovementSkill", mode: "", wantKind: wantHorizontal},
		{name: "unknown mode falls back to HorizontalMovementSkill without panic", mode: "jetpack", wantKind: wantHorizontal},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &schemas.SkillsConfig{
				Movement: &schemas.MovementConfig{Enabled: ptrBool(true), Mode: tc.mode},
			}

			skills := FromConfig(nil, cfg, SkillDeps{})

			if len(skills) != 1 {
				t.Fatalf("expected exactly 1 movement skill, got %d", len(skills))
			}

			switch tc.wantKind {
			case wantEightDir:
				if _, ok := skills[0].(*EightDirectionalMovementSkill); !ok {
					t.Fatalf("expected *EightDirectionalMovementSkill for mode=%q, got %T", tc.mode, skills[0])
				}
			case wantHorizontal:
				if _, ok := skills[0].(*HorizontalMovementSkill); !ok {
					t.Fatalf("expected *HorizontalMovementSkill for mode=%q, got %T", tc.mode, skills[0])
				}
			}
		})
	}
}
