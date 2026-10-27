package mocks

import (
	"math/rand"

	runcontracts "github.com/boilerplate/ebiten-template/internal/engine/contracts/run"
)

var _ runcontracts.RunState = (*MockRunState)(nil)

// MockRunState is a shared mock for the runcontracts.RunState interface.
// Seed, RNG, and Reset record call counts; every method supports a stub func.
type MockRunState struct {
	SeedCalls           int
	RNGCalls            int
	ResetCalls          int
	SetDefensePoolCalls int
	// GrantCardIDCalls records the IDs passed to GrantCardID (story 140).
	GrantCardIDCalls []string
	// GrantIntentSightCalls records the amounts passed to GrantIntentSight (story 159).
	GrantIntentSightCalls []int

	SeedFunc            func() int64
	RNGFunc             func() *rand.Rand
	GrantedCardIDsFunc  func() []string
	IntentSightFunc     func() int
	ResetFunc           func()
	SetLadderFunc       func(opponents []int)
	SetDefensePoolFunc  func(opponents []int)
	StageFunc           func() int
	StageCountFunc      func() int
	CurrentOpponentFunc func() (int, bool)
	AdvanceStageFunc    func() bool
	SetChampionFunc     func(champion bool)
	IsChampionFunc      func() bool
	AddDefenseFunc      func() int
	DefensesFunc        func() int
	RatingFunc          func() int
	IsCurrentBossFunc   func() bool
	CycleFunc           func() int
	NewCycleFunc        func() bool

	CurrentEncounterPurposeFunc func() string
	MarkCampaignCompleteFunc    func()

	MarkTrainKindFunc         func(kind int)
	IsTrainKindDoneFunc       func(kind int) bool
	TrainDoneCountFunc        func() int
	IsBucketFullFunc          func() bool
	DojoDayFunc               func() int
	BumpDojoDayFunc           func()
	FirstDuelDoneFunc         func() bool
	SetFirstDuelDoneFunc      func(done bool)
	LastTrainKindFunc         func() int
	LastTrainWonFunc          func() bool
	SetLastTrainResultFunc    func(kind int, won bool)
	ResetTrainBucketFunc      func()
	FinalDuelUnlockedFunc     func() bool
	SetFinalDuelUnlockedFunc  func(unlocked bool)
	FinalDuelCompletedFunc    func() bool
	SetFinalDuelCompletedFunc func(completed bool)
}

func (m *MockRunState) GrantCardID(id string) {
	m.GrantCardIDCalls = append(m.GrantCardIDCalls, id)
}

func (m *MockRunState) GrantedCardIDs() []string {
	if m.GrantedCardIDsFunc != nil {
		return m.GrantedCardIDsFunc()
	}
	return nil
}

func (m *MockRunState) GrantIntentSight(n int) {
	m.GrantIntentSightCalls = append(m.GrantIntentSightCalls, n)
}

func (m *MockRunState) IntentSight() int {
	if m.IntentSightFunc != nil {
		return m.IntentSightFunc()
	}
	return 0
}

func (m *MockRunState) Seed() int64 {
	m.SeedCalls++
	if m.SeedFunc != nil {
		return m.SeedFunc()
	}
	return 0
}

func (m *MockRunState) RNG() *rand.Rand {
	m.RNGCalls++
	if m.RNGFunc != nil {
		return m.RNGFunc()
	}
	return nil
}

func (m *MockRunState) Reset() {
	m.ResetCalls++
	if m.ResetFunc != nil {
		m.ResetFunc()
	}
}

func (m *MockRunState) SetLadder(opponents []int) {
	if m.SetLadderFunc != nil {
		m.SetLadderFunc(opponents)
	}
}

func (m *MockRunState) SetDefensePool(opponents []int) {
	m.SetDefensePoolCalls++
	if m.SetDefensePoolFunc != nil {
		m.SetDefensePoolFunc(opponents)
	}
}

func (m *MockRunState) Stage() int {
	if m.StageFunc != nil {
		return m.StageFunc()
	}
	return 0
}

func (m *MockRunState) StageCount() int {
	if m.StageCountFunc != nil {
		return m.StageCountFunc()
	}
	return 0
}

func (m *MockRunState) CurrentOpponent() (int, bool) {
	if m.CurrentOpponentFunc != nil {
		return m.CurrentOpponentFunc()
	}
	return 0, false
}

func (m *MockRunState) AdvanceStage() bool {
	if m.AdvanceStageFunc != nil {
		return m.AdvanceStageFunc()
	}
	return false
}

func (m *MockRunState) SetChampion(champion bool) {
	if m.SetChampionFunc != nil {
		m.SetChampionFunc(champion)
	}
}

func (m *MockRunState) IsChampion() bool {
	if m.IsChampionFunc != nil {
		return m.IsChampionFunc()
	}
	return false
}

func (m *MockRunState) AddDefense() int {
	if m.AddDefenseFunc != nil {
		return m.AddDefenseFunc()
	}
	return 0
}

func (m *MockRunState) Defenses() int {
	if m.DefensesFunc != nil {
		return m.DefensesFunc()
	}
	return 0
}

func (m *MockRunState) Rating() int {
	if m.RatingFunc != nil {
		return m.RatingFunc()
	}
	return 0
}

func (m *MockRunState) IsCurrentBoss() bool {
	if m.IsCurrentBossFunc != nil {
		return m.IsCurrentBossFunc()
	}
	return false
}

func (m *MockRunState) Cycle() int {
	if m.CycleFunc != nil {
		return m.CycleFunc()
	}
	return 0
}

func (m *MockRunState) NewCycle() bool {
	if m.NewCycleFunc != nil {
		return m.NewCycleFunc()
	}
	return false
}

func (m *MockRunState) MarkTrainKind(kind int) {
	if m.MarkTrainKindFunc != nil {
		m.MarkTrainKindFunc(kind)
	}
}

func (m *MockRunState) IsTrainKindDone(kind int) bool {
	if m.IsTrainKindDoneFunc != nil {
		return m.IsTrainKindDoneFunc(kind)
	}
	return false
}

func (m *MockRunState) TrainDoneCount() int {
	if m.TrainDoneCountFunc != nil {
		return m.TrainDoneCountFunc()
	}
	return 0
}

func (m *MockRunState) IsBucketFull() bool {
	if m.IsBucketFullFunc != nil {
		return m.IsBucketFullFunc()
	}
	return false
}

func (m *MockRunState) CurrentEncounterPurpose() string {
	if m.CurrentEncounterPurposeFunc != nil {
		return m.CurrentEncounterPurposeFunc()
	}
	return ""
}

func (m *MockRunState) MarkCampaignComplete() {
	if m.MarkCampaignCompleteFunc != nil {
		m.MarkCampaignCompleteFunc()
	}
}

func (m *MockRunState) DojoDay() int {
	if m.DojoDayFunc != nil {
		return m.DojoDayFunc()
	}
	return 0
}

func (m *MockRunState) BumpDojoDay() {
	if m.BumpDojoDayFunc != nil {
		m.BumpDojoDayFunc()
	}
}

func (m *MockRunState) FirstDuelDone() bool {
	if m.FirstDuelDoneFunc != nil {
		return m.FirstDuelDoneFunc()
	}
	// Default true (post-duel normal path): harnesses written before story
	// 134 never stub the latch and exercise the classic return flow, so an
	// unstubbed mock must not take the first-duel unify branch. First-duel
	// tests stub false explicitly.
	return true
}

func (m *MockRunState) SetFirstDuelDone(done bool) {
	if m.SetFirstDuelDoneFunc != nil {
		m.SetFirstDuelDoneFunc(done)
	}
}

func (m *MockRunState) LastTrainKind() int {
	if m.LastTrainKindFunc != nil {
		return m.LastTrainKindFunc()
	}
	return -1
}

func (m *MockRunState) LastTrainWon() bool {
	if m.LastTrainWonFunc != nil {
		return m.LastTrainWonFunc()
	}
	return false
}

func (m *MockRunState) SetLastTrainResult(kind int, won bool) {
	if m.SetLastTrainResultFunc != nil {
		m.SetLastTrainResultFunc(kind, won)
	}
}

func (m *MockRunState) ResetTrainBucket() {
	if m.ResetTrainBucketFunc != nil {
		m.ResetTrainBucketFunc()
	}
}

func (m *MockRunState) FinalDuelUnlocked() bool {
	if m.FinalDuelUnlockedFunc != nil {
		return m.FinalDuelUnlockedFunc()
	}
	// Preserve pre-Priority-5 fixtures that model completion only through the
	// training bucket while production RunState uses the explicit latch.
	return m.IsBucketFull()
}

func (m *MockRunState) SetFinalDuelUnlocked(unlocked bool) {
	if m.SetFinalDuelUnlockedFunc != nil {
		m.SetFinalDuelUnlockedFunc(unlocked)
	}
}

func (m *MockRunState) FinalDuelCompleted() bool {
	if m.FinalDuelCompletedFunc != nil {
		return m.FinalDuelCompletedFunc()
	}
	return false
}

func (m *MockRunState) SetFinalDuelCompleted(completed bool) {
	if m.SetFinalDuelCompletedFunc != nil {
		m.SetFinalDuelCompletedFunc(completed)
	}
}
