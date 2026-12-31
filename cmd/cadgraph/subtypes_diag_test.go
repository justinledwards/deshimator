//go:build neonqual

// This end-to-end test requires Neon's qualification-fixture harness
// (buildCadgraphBinary, generateQualificationFixtures, seededTransformMesh),
// which is not present on the DSH local-composition branch. Build with
// -tags neonqual once that harness is ported; the production subtype
// diagnostics and the 44-case synthetic suite run without this tag.
package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"deshimator/research/cad/solve"
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

// TestBRepJSFreeformSubtypeDiagnostics verifies end-to-end freeform surface
// subtype diagnostics emitted in report.json by the compiled `cadgraph discover`
// CLI on native BRepJS-generated curved solids (canonical & transformed) and
// the smooth organic unresolved negative.
func TestBRepJSFreeformSubtypeDiagnostics(t *testing.T) {
	modules := os.Getenv("CADIR_BREPJS_NODE_MODULES")
	if modules == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES to run native BRepJS subtype CLI verification")
	}
	bin := buildCadgraphBinary(t)
	fixtures := generateQualificationFixtures(t, modules)

	runDiscover := func(t *testing.T, stlPath string) solve.Report {
		t.Helper()
		outDir := filepath.Join(t.TempDir(), "out")
		cmd := exec.Command(bin, "discover", "-in", stlPath, "-out", outDir, "-modules", modules)
		out, _ := cmd.CombinedOutput() // discover may exit 2 on unresolved freeform parts
		raw, err := os.ReadFile(filepath.Join(outDir, "report.json"))
		if err != nil {
			t.Fatalf("missing report.json after cadgraph discover: %v\n%s", err, out)
		}
		var rep solve.Report
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatalf("decode report.json: %v", err)
		}
		return rep
	}

	// 1. Native BRepJS smooth-curved-loft (canonical & rigid-transformed+scaled+reordered).
	for _, variant := range []string{"canonical", "transformed"} {
		t.Run("smooth-curved-loft/"+variant, func(t *testing.T) {
			stlPath := fixtures["smooth-curved-loft"]
			if variant == "transformed" {
				m, err := audit.Load(stlPath)
				if err != nil {
					t.Fatal(err)
				}
				xm, _ := seededTransformMesh(m, 20261231, "smooth-curved-loft-subtypes")
				stlPath = filepath.Join(t.TempDir(), "xform.stl")
				save(t, stlPath, xm)
			}
			rep := runDiscover(t, stlPath)
			if len(rep.Parts) == 0 || rep.Parts[0].Patterns == nil {
				t.Fatalf("missing PatternDiagnostic in report.json")
			}
			pd := rep.Parts[0].Patterns
			t.Logf("smooth-curved-loft/%s: ffClassified=%.4f subpatches=%d subtypes=%v",
				variant, pd.FreeformClassifiedFrac, pd.SubpatchCount, pd.SubtypeAreaFraction)
			if pd.FreeformClassifiedFrac < 0.80 {
				t.Errorf("expected >=80%% classified freeform on native BRepJS curved loft, got %.4f", pd.FreeformClassifiedFrac)
			}
			hasValidModel := false
			for _, h := range pd.TopRegions {
				if h.Surface == "freeform" && h.Subtype != "" && h.Subtype != "unresolved_freeform" {
					t.Logf("  TopFF R%d: subtype=%s conf=%.3f cov=%.3f p95Rel=%.6f subs=%d coefs=%d hyps=%d",
						h.ID, h.Subtype, h.SubtypeConfidence, h.SubtypeCoveredFrac, h.SubtypeHeldOutP95Rel,
						h.SubtypeSubpatches, len(h.SubtypeCoefficients), len(h.SubtypeHypotheses))
					if h.SubtypeFrame != nil && len(h.SubtypeCoefficients) > 0 && h.SubtypeHeldOutP95Rel <= 0.00086 {
						hasValidModel = true
					}
				}
			}
			if !hasValidModel {
				t.Errorf("expected compact local frame, coefficients, and held-out P95Rel <= 0.00085 on curved loft top region")
			}
		})
	}

	// 2. Smooth organic negative must NOT be overfit or promoted to analytic.
	t.Run("unsupported-freeform", func(t *testing.T) {
		rep := runDiscover(t, fixtures["unsupported-freeform"])
		if len(rep.Parts) == 0 || rep.Parts[0].Patterns == nil {
			t.Fatalf("missing PatternDiagnostic on unsupported-freeform")
		}
		pd := rep.Parts[0].Patterns
		t.Logf("unsupported-freeform: ffClassified=%.4f subpatches=%d subtypes=%v",
			pd.FreeformClassifiedFrac, pd.SubpatchCount, pd.SubtypeAreaFraction)
		if pd.SurfaceAreaFraction["freeform"] < 0.90 {
			t.Errorf("expected >=90%% freeform on smooth negative, got %.4f", pd.SurfaceAreaFraction["freeform"])
		}
		if pd.FreeformClassifiedFrac > 0.25 {
			t.Errorf("overfit on unsupported-freeform negative: classified %.4f > 0.25", pd.FreeformClassifiedFrac)
		}
	})
}
