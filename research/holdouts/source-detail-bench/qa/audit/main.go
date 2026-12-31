package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

type MeshInfo struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Bytes     int    `json:"bytes"`
	Triangles int    `json:"triangles"`
	Vertices  int    `json:"vertices"`
}

type SelfReport struct {
	Mesh      MeshInfo       `json:"mesh"`
	Topology  TopologyReport `json:"topology"`
	Conflicts ConflictReport `json:"crossingsAndContacts"`
	SelfValid bool           `json:"selfValid"`
	SelfReasons []string     `json:"selfValidityReasons,omitempty"`
}

type ComparisonReport struct {
	Reference            MeshInfo          `json:"reference"`
	RelativeGoal         float64           `json:"relativeGoal"`
	GoalSourceUnits      float64           `json:"goalSourceUnits"`
	Axis                 AxisReport        `json:"axisExtremaAndSpans"`
	Errors               ErrorReport       `json:"errors"`
	Volume               VolumeCompareReport `json:"volume"`
	Regions              []RegionReport    `json:"regions,omitempty"`
	FitPass              bool              `json:"fitPass"`
	AxisPass             bool              `json:"axisPass"`
	VolumePassOrNA       bool              `json:"volumePassOrNotApplicable"`
	GeometryPass         bool              `json:"geometryPassReferenceComparison"`
}

type RepairChecks struct {
	ReportVerified              bool     `json:"reportVerified"`
	IndependentTopologyValid    bool     `json:"independentTopologyValid"`
	IndependentCrossingsClear   bool     `json:"independentCrossingsClear"`
	ComponentsPreserved         bool     `json:"componentsPreserved"`
	ShellVolumesFiniteNonzero   bool     `json:"shellVolumesFiniteNonzero"`
	AxesPassVsRaw               bool     `json:"axesPassVsRaw"`
	VolumeEquivalentWithinGoal  bool     `json:"volumeEquivalentWithinGoal"`
	RepairPass                  bool     `json:"repairPass"`
	Reasons                     []string `json:"reasons,omitempty"`
}

type QAOut struct {
	Role               string            `json:"role"`
	QAProtocol         string            `json:"qaProtocol"`
	Self               SelfReport        `json:"outputSelf"`
	Reference          *SelfReport       `json:"referenceSelf,omitempty"`
	AuxReference       *MeshInfo         `json:"auxReference,omitempty"`
	Comparison         *ComparisonReport `json:"comparison,omitempty"`
	AuxComparison      *ComparisonReport `json:"auxComparison,omitempty"`
	RepairChecks       *RepairChecks     `json:"repairChecks,omitempty"`
	OutputValid        bool              `json:"outputValid"`
	OutputValidReasons []string          `json:"outputValidReasons,omitempty"`
}

func shaBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func loadMeshInfo(path string, m *Mesh) (MeshInfo, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return MeshInfo{}, err
	}
	return MeshInfo{Path: path, SHA256: shaBytes(b), Bytes: len(b), Triangles: m.Triangles, Vertices: len(m.Pos) / 3}, nil
}

func selfReport(path string, m *Mesh) SelfReport {
	info, _ := loadMeshInfo(path, m)
	top, conf := computeSelf(m, true)
	r := SelfReport{Mesh: info, Topology: top, Conflicts: conf}
	var why []string
	if top.Boundary != 0 {
		why = append(why, fmt.Sprintf("boundary_edges=%d", top.Boundary))
	}
	if top.NonManifold != 0 {
		why = append(why, fmt.Sprintf("nonmanifold_edges=%d", top.NonManifold))
	}
	if top.Degenerate != 0 {
		why = append(why, fmt.Sprintf("degenerate_faces=%d", top.Degenerate))
	}
	if top.DuplicateFaces != 0 {
		why = append(why, fmt.Sprintf("duplicate_faces=%d", top.DuplicateFaces))
	}
	if top.PinchedVertices != 0 {
		why = append(why, fmt.Sprintf("pinched_vertices=%d", top.PinchedVertices))
	}
	if top.WindingErrors != 0 {
		why = append(why, fmt.Sprintf("winding_errors=%d", top.WindingErrors))
	}
	if conf.ProperCrossings != 0 {
		why = append(why, fmt.Sprintf("proper_crossings=%d", conf.ProperCrossings))
	}
	if conf.IllegalContactPairs != 0 {
		why = append(why, fmt.Sprintf("illegal_contacts=%d", conf.IllegalContactPairs))
	}
	r.SelfValid = len(why) == 0
	r.SelfReasons = why
	return r
}

func doCompare(ref, out *Mesh, refPath, refSHA string, relGoal, goal float64, fwdN, revN int, refTopo, outTopo TopologyReport, regions *RegionsConfig, regionSamples int) ComparisonReport {
	axis := axisCompare(ref, out, goal)
	errs := errorCompare(ref, out, refPath, refSHA, goal, relGoal, fwdN, revN)
	vol := volumeCompare(ref, out, goal, refTopo, outTopo)
	var regs []RegionReport
	if regions != nil {
		regs = regionCompare(ref, out, newBVH(ref), newBVH(out), goal, *regions, regionSamples)
	}
	volPass := !vol.Applicable || vol.Passed
	geomPass := axis.Passed && errs.FitPass && volPass
	return ComparisonReport{
		Reference: MeshInfo{Path: refPath, SHA256: refSHA, Triangles: ref.Triangles, Vertices: len(ref.Pos) / 3},
		RelativeGoal: relGoal, GoalSourceUnits: goal,
		Axis: axis, Errors: errs, Volume: vol, Regions: regs,
		FitPass: errs.FitPass, AxisPass: axis.Passed, VolumePassOrNA: volPass, GeometryPass: geomPass,
	}
}

func RunCLI() {
	selfPath := flag.String("self", "", "self-only QA of one STL (source reference self metrics)")
	refPath := flag.String("ref", "", "primary reference STL (raw source)")
	outPath := flag.String("out", "", "written output STL to QA")
	auxRefPath := flag.String("aux-ref", "", "optional secondary reference STL (repaired reference)")
	regionsPath := flag.String("regions", "", "optional regions JSON config")
	role := flag.String("role", "output", "output | repair | source")
	relGoal := flag.Float64("relative-goal", 0.00277, "absolute goal = relative-goal * intrinsic extent of primary reference")
	fwdSamples := flag.Int("forward-samples", 25000, "forward source->output area samples")
	revSamples := flag.Int("reverse-samples", 12500, "reverse output->source area samples")
	regionSamples := flag.Int("region-samples", 4000, "area samples per region direction")
	reportVerified := flag.Bool("report-verified", false, "for role=repair: standalone repair report folds.verified flag")
	flag.Parse()

	protocol := "Independent separate-process QA recomputed from written STL bytes: own binary/ASCII STL parser with exact float32 position welding; own topology/fans/winding/component/shell-volume code; robust orientation predicates with big.Rat exact fallback for seamConflict-based proper-crossing/coplanar/contact audit; own BVH bidirectional area-weighted Halton sampling; no pack report is read by this tool."
	qo := QAOut{Role: *role, QAProtocol: protocol}

	var regions *RegionsConfig
	if *regionsPath != "" {
		b, err := os.ReadFile(*regionsPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "regions:", err)
			os.Exit(1)
		}
		var rc RegionsConfig
		if err := json.Unmarshal(b, &rc); err != nil {
			fmt.Fprintln(os.Stderr, "regions JSON:", err)
			os.Exit(1)
		}
		regions = &rc
	}

	if *selfPath != "" {
		m, err := loadSTL(*selfPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "self:", err)
			os.Exit(1)
		}
		qo.Role = "source"
		qo.Self = selfReport(*selfPath, m)
		qo.OutputValid = qo.Self.SelfValid
		qo.OutputValidReasons = qo.Self.SelfReasons
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		if err := enc.Encode(qo); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *refPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "-ref and -out are required (or use -self)")
		os.Exit(2)
	}
	ref, err := loadSTL(*refPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ref:", err)
		os.Exit(1)
	}
	out, err := loadSTL(*outPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "out:", err)
		os.Exit(1)
	}
	refInfo, _ := loadMeshInfo(*refPath, ref)
	set := false
	qo.Self = selfReport(*outPath, out)
	// goal computed from primary reference (raw source) intrinsic extent
	goal := *relGoal * ref.intrinsicExtent()
	if goal <= 0 {
		fmt.Fprintln(os.Stderr, "invalid primary reference intrinsic extent")
		os.Exit(1)
	}
	refSelf := selfReport(*refPath, ref)
	qo.Reference = &refSelf
	primary := doCompare(ref, out, *refPath, refInfo.SHA256, *relGoal, goal, *fwdSamples, *revSamples, refSelf.Topology, qo.Self.Topology, regions, *regionSamples)
	qo.Comparison = &primary
	if *auxRefPath != "" {
		aux, err := loadSTL(*auxRefPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "aux-ref:", err)
			os.Exit(1)
		}
		auxInfo, _ := loadMeshInfo(*auxRefPath, aux)
		auxSelf := selfReport(*auxRefPath, aux)
		qo.AuxReference = &auxInfo
		auxComp := doCompare(aux, out, *auxRefPath, auxInfo.SHA256, *relGoal, goal, *fwdSamples, *revSamples, auxSelf.Topology, qo.Self.Topology, regions, *regionSamples)
		qo.AuxComparison = &auxComp
	}
	// output validity is independent of comparison fit.
	qo.OutputValid = qo.Self.SelfValid
	qo.OutputValidReasons = qo.Self.SelfReasons
	if *role == "repair" {
		rc := &RepairChecks{ReportVerified: *reportVerified}
		rc.IndependentTopologyValid = qo.Self.Topology.Closed && qo.Self.Topology.ClosedManifold
		rc.IndependentCrossingsClear = qo.Self.Conflicts.CrossingsAndIllegalContactsOK
		rc.ComponentsPreserved = qo.Self.Topology.Components == qo.Reference.Topology.Components
		rc.ShellVolumesFiniteNonzero = true
		for _, c := range qo.Self.Topology.ComponentReports {
			if !finite64(c.SignedVolume) || c.SignedVolume == 0 {
				rc.ShellVolumesFiniteNonzero = false
			}
		}
		rc.AxesPassVsRaw = primary.Axis.Passed
		rc.VolumeEquivalentWithinGoal = primary.Volume.EquivalentWithinGoal
		rc.RepairPass = rc.ReportVerified && rc.IndependentTopologyValid && rc.IndependentCrossingsClear && rc.ComponentsPreserved && rc.ShellVolumesFiniteNonzero && rc.AxesPassVsRaw && rc.VolumeEquivalentWithinGoal
		if !rc.ReportVerified {
			rc.Reasons = append(rc.Reasons, "standalone report folds.verified=false")
		}
		if !rc.IndependentTopologyValid {
			rc.Reasons = append(rc.Reasons, "output not closed manifold (or pinched/winding/degenerate/duplicate)")
		}
		if !rc.IndependentCrossingsClear {
			rc.Reasons = append(rc.Reasons, "proper crossings or illegal contacts present")
		}
		if !rc.ComponentsPreserved {
			rc.Reasons = append(rc.Reasons, fmt.Sprintf("components %d != raw %d", qo.Self.Topology.Components, qo.Reference.Topology.Components))
		}
		if !rc.ShellVolumesFiniteNonzero {
			rc.Reasons = append(rc.Reasons, "shell volume zero/non-finite")
		}
		if !rc.AxesPassVsRaw {
			rc.Reasons = append(rc.Reasons, "axis extrema/spans exceed goal vs raw")
		}
		if !rc.VolumeEquivalentWithinGoal {
			rc.Reasons = append(rc.Reasons, "volume equivalent displacement exceeds goal vs raw")
		}
		qo.RepairChecks = rc
	}
	_ = set
	_ = filepath.Base
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(qo); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
