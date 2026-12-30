package solver

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Opt-in instrumentation for source-detail and source-repair profiling.
// Counters are disabled by default so normal benchmark timings are unaffected.
// Enable with DESHIMATOR_STAGE_PROFILE=1 and read SnapshotStageProfile.
var stageProfileEnabled = os.Getenv("DESHIMATOR_STAGE_PROFILE") != ""

type stageCounter int

const (
	scBuildSourceDetail stageCounter = iota
	scBuildSourceDetailDirect
	scRepairSourceFolds
	scNormalize
	scCleanSource
	scTopology
	scMakeTree
	scMakeTreeTriangles
	scTreeCacheHits
	scTreeCacheMiss
	scValidate
	scValidateDetail
	scDetailSamples
	scCompareOccupancy
	scSimplify
	scSimplifyHeap
	scSimplifyRounds
	scSimplifyEdges
	scSimplifyCandidates
	scSimplifyAccepted
	scSimplifyFaceChecks
	scSeamCheck
	scSeamConflict
	scSeamNearChecks
	scSeamNearPlaneRejected
	scSeamSide
	scSeamSideRat
	scSeamOrient
	scSeamOrientRat
	scOrient3dRat
	scOrient2dRat
	scTriTriDist
	scSeamPairs
	scSeamPairsTriTests
	scSeamNeighborCalls
	scSeamNeighborVisits
	scSeamNeighborTriTests
	scSeamNeighborResults
	scSeamHaloFaces
	scSeamBestCalls
	scSeamAttemptCalls
	scSeamAttemptRejected
	scSeamMovePasses
	scSeamMoveSteps
	scSeamStarTriangles
	scSeamAcrossCalls
	scSourceDiagnose
	scSourceVerify
	scSourceCrossingAudit
	scSourceSeamCoverage
	numStageCounters
)

var stageCounterNames = [...]string{
	"build_source_detail",
	"build_source_detail_direct",
	"repair_source_folds",
	"normalize",
	"clean_source",
	"topology",
	"make_tree",
	"make_tree_triangles",
	"tree_cache_hits",
	"tree_cache_miss",
	"validate",
	"validate_detail",
	"detail_samples",
	"compare_occupancy",
	"simplify",
	"simplify_heap",
	"simplify_rounds",
	"simplify_edges",
	"simplify_candidates",
	"simplify_accepted",
	"simplify_face_checks",
	"seam_check",
	"seam_conflict",
	"seam_near_checks",
	"seam_near_plane_rejected",
	"seam_side",
	"seam_side_rat",
	"seam_orient",
	"seam_orient_rat",
	"orient3d_rat",
	"orient2d_rat",
	"tri_tri_dist",
	"seam_pairs",
	"seam_pairs_tri_tests",
	"seam_neighbor_calls",
	"seam_neighbor_visits",
	"seam_neighbor_tri_tests",
	"seam_neighbor_results",
	"seam_halo_faces",
	"seam_best_calls",
	"seam_attempt_calls",
	"seam_attempt_rejected",
	"seam_move_passes",
	"seam_move_steps",
	"seam_star_triangles",
	"seam_across_calls",
	"source_diagnose",
	"source_verify",
	"source_crossing_audit",
	"source_seam_coverage",
}

var stageCounts [numStageCounters]atomic.Int64

func stageAdd(c stageCounter, n int64) {
	if stageProfileEnabled {
		stageCounts[c].Add(n)
	}
}

func stageInc(c stageCounter) { stageAdd(c, 1) }

// ResetStageProfile clears counters. It is a no-op unless profiling is enabled.
func ResetStageProfile() {
	if !stageProfileEnabled {
		return
	}
	for i := range stageCounts {
		stageCounts[i].Store(0)
	}
}

// SnapshotStageProfile returns deterministic name=value lines for all nonzero counters.
func SnapshotStageProfile() string {
	if !stageProfileEnabled {
		return "stage_profile_disabled\n"
	}
	var b strings.Builder
	for i := range stageCounts {
		v := stageCounts[i].Load()
		if v == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s=%d\n", stageCounterNames[i], v)
	}
	return b.String()
}
