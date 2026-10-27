package run

import "math/rand"

// RunState is the engine-side view of session-scoped run state: a seeded RNG,
// an ordered opponent ladder with a stage cursor, champion defense pool, and
// champion/defense progression. game/run implements it; the engine never
// imports game.
type RunState interface {
	Seed() int64                    // persisted seed
	RNG() *rand.Rand                // deterministic source derived from Seed
	Reset()                         // re-derive RNG from Seed; clear ladder/stage/champion/defenses
	SetLadder(opponents []int)      // ordered encounter IDs
	SetDefensePool(opponents []int) // champion defense draw pool
	Stage() int                     // current cursor index
	StageCount() int                // len(ladder)
	CurrentOpponent() (int, bool)   // ladder[stage]; ok=false when empty or past terminal
	AdvanceStage() bool             // stage++; false (no-op) at/past terminal
	SetChampion(champion bool)
	IsChampion() bool
	AddDefense() int // increment defenses; return new count
	Defenses() int
	Rating() int         // session-only; defenses-derived for now
	IsCurrentBoss() bool // true when the stage cursor sits on a boss rung (never in champion)
	Cycle() int          // completed boss-cycle count (session-only)
	NewCycle() bool      // regenerate ladder from run RNG, reset cursor, bump cycle; true on success

	// Dojo training bucket (story 134): bitmask over the QTE roster indexes
	// (0=Mash, 1=Balance, 2=NoteLane). Int-based so the engine never imports
	// the game/qte phase. Invalid kinds read false and never mark.
	MarkTrainKind(kind int) // set the bit + record (kind,true); idempotent
	IsTrainKindDone(kind int) bool
	TrainDoneCount() int
	IsBucketFull() bool
	DojoDay() int // fresh-hub day counter, bumped per praised win
	BumpDojoDay()
	FirstDuelDone() bool // first master duel unified into the train flow
	SetFirstDuelDone(done bool)
	LastTrainKind() int // consumed roster index of the last verdict; -1 default
	LastTrainWon() bool
	SetLastTrainResult(kind int, won bool) // records verdict without touching the mask
	ResetTrainBucket()                     // clear mask + last result; day/duel untouched
	FinalDuelUnlocked() bool               // all training requirements satisfied
	SetFinalDuelUnlocked(unlocked bool)
	FinalDuelCompleted() bool // final duel won this cycle
	SetFinalDuelCompleted(completed bool)

	// Intent sight (story 159): Meditation wins grant vision over upcoming
	// enemy intents. Uncapped stack, floored at 0, cleared by Reset. Int
	// values keep the engine from importing game models.
	IntentSight() int
	GrantIntentSight(n int)
}
