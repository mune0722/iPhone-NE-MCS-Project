package mob

// PathType は pathfinder.PathType(26.3 の名前)。
type PathType int

const (
	PathBlocked PathType = iota
	PathOpen
	PathWalkable
	PathWalkableDoor
	PathTrapdoor
	PathPowderSnow
	PathOnTopOfPowderSnow
	PathFence
	PathLava
	PathWater
	PathWaterBorder
	PathRail
	PathUnpassableRail
	PathFireInNeighbor
	PathFire
	PathDamagingInNeighbor
	PathDamaging
	PathDoorOpen
	PathDoorWoodClosed
	PathDoorIronClosed
	PathBreach
	PathLeaves
	PathStickyHoney
	PathCocoa
	PathDamageCautious
	PathOnTopOfTrapdoor
	PathBigMobsCloseToDanger
)

// Malus は PathType.getMalus(既定の通りにくさ)。
var pathMalus = [...]float32{-1, 0, 0, 0, 0, -1, 0, -1, -1, 8, 8, 0, -1, 8, 16, 8, -1, 0, -1, -1, 4, -1, 8, 0, 0, 0, 4}

// Navigation は PathNavigation(経路の追従)。経路探索の本体は pathfinder.go。
type Navigation struct {
	m    *Mob
	Eval Evaluator
}

// Evaluator は NodeEvaluator のうちモブの MoveControl から見える所。
type Evaluator interface {
	PathTypeAt(m *Mob, x, y, z int) PathType
}

func newNavigation(m *Mob) *Navigation { return &Navigation{m: m} }

// IsDone は PathNavigation.isDone。
func (n *Navigation) IsDone() bool { return true }

// Tick は PathNavigation.tick。
func (n *Navigation) Tick() {}
