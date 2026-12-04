package sketch

import (
	"slices"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/geom"
	"github.com/telesapr/telesapr/pkg/srf"
)

// TestGroupSketchAccessorsViaSketchPackage verifies accessors work.
func TestGroupSketchAccessorsViaSketchPackage(t *testing.T) {
	t.Parallel()
	g := &Group{H: core.HGroup{V: 1}}
	if g.IsMeshGroup() {
		t.Errorf("default group should not be mesh group")
	}
	if g.IsVisible() {
		t.Errorf("default group should not be visible")
	}
}

// TestGroupIsMeshGroupTrueForAllMeshTypes verifies all mesh group types.
func TestGroupIsMeshGroupTrueForAllMeshTypes(t *testing.T) {
	t.Parallel()
	for _, gt := range []GroupType{
		GroupExtrude, GroupLathe, GroupRevolve, GroupHelix,
		GroupRotate, GroupTranslate,
	} {
		g := &Group{Type: gt}
		if !g.IsMeshGroup() {
			t.Errorf("%v should be a mesh group", gt)
		}
	}
}

// TestGroupIsMeshGroupFalseForNonMeshTypes verifies drawing groups
// are not mesh groups.
func TestGroupIsMeshGroupFalseForNonMeshTypes(t *testing.T) {
	t.Parallel()
	for _, gt := range []GroupType{
		GroupDrawing3D, GroupDrawingWorkplane, GroupLinked,
	} {
		g := &Group{Type: gt}
		if g.IsMeshGroup() {
			t.Errorf("%v should not be a mesh group", gt)
		}
	}
}

// TestGroupIsTriangleMeshAssemblyBasic checks SolveSpace's rule: a linked
// group whose file brought a mesh and no shell.
func TestGroupIsTriangleMeshAssemblyBasic(t *testing.T) {
	t.Parallel()
	g := &Group{Type: GroupLinked}
	g.ImpMesh.AddTriangle3(srf.STriMeta{}, geom.Vector{}, geom.Vector{X: 1}, geom.Vector{Y: 1})
	if !g.IsTriangleMeshAssembly() {
		t.Errorf("linked group with only a mesh should be a triangle mesh assembly")
	}
	g.ImpShell.Surface = append(g.ImpShell.Surface, srf.SSurface{})
	if g.IsTriangleMeshAssembly() {
		t.Errorf("linked group with a shell should not be a triangle mesh assembly")
	}
	g = &Group{Type: GroupExtrude, ForceToMesh: true, MeshCombine: CombineAssemble}
	if g.IsTriangleMeshAssembly() {
		t.Errorf("only linked groups are triangle mesh assemblies")
	}
}

// forcedBySourceByScan is IsForcedToMeshBySource as it was before the
// group index: Sketch.Group and RunningMeshGroup at each step.
func forcedBySourceByScan(sk *Sketch, g *Group) bool {
	srcg := g
	if g.IsCopyGroup() {
		srcg = sk.Group(g.OpA)
		if srcg.ForceToMesh {
			return true
		}
	}
	rg := srcg.RunningMeshGroup(sk)
	if rg == nil {
		return false
	}
	return rg.ForceToMesh || forcedBySourceByScan(sk, rg)
}

// TestIsForcedToMeshBySourceMatchesScan checks the indexed walk against
// the scan it replaced, over a chain of solids and copies with each group
// in turn forced to a mesh.
func TestIsForcedToMeshBySourceMatchesScan(t *testing.T) {
	t.Parallel()
	types := []GroupType{
		GroupDrawing3D, GroupExtrude, GroupDrawingWorkplane, GroupExtrude,
		GroupTranslate, GroupRotate, GroupMirror, GroupPathPattern,
		GroupLathe, GroupTranslate, GroupExtrude,
	}
	// A copy's operand: the group two before, or the copy before it.
	opA := map[int]int{4: 3, 5: 4, 6: 1, 7: 5, 9: 7}
	for forced := -1; forced < len(types); forced++ {
		sk := &Sketch{}
		for i, ty := range types {
			h := core.HGroup{V: uint32(i+1) << 16}
			g := Group{H: h, Type: ty, ForceToMesh: i == forced}
			if a, ok := opA[i]; ok {
				g.OpA = core.HGroup{V: uint32(a+1) << 16}
			}
			sk.Groups = append(sk.Groups, g)
			sk.GroupOrder = append(sk.GroupOrder, h)
		}
		for i := range sk.Groups {
			g := &sk.Groups[i]
			if got, want := g.IsForcedToMeshBySource(sk), forcedBySourceByScan(sk, g); got != want {
				t.Errorf("forced %d, group %d (%v): got %v, want %v", forced, i, g.Type, got, want)
			}
		}
	}
}

// TestGroupIndexStale changes the groups after the index Group finds
// them by was made: moved, added and removed, each is still found as a
// search of the groups finds it.
func TestGroupIndexStale(t *testing.T) {
	t.Parallel()
	sk := &Sketch{}
	for i := range 5 {
		sk.Groups = append(sk.Groups, Group{H: core.HGroup{V: uint32(i+1) << 16}, Order: i})
	}
	sk.orderGroups()
	sk.Groups[0], sk.Groups[3] = sk.Groups[3], sk.Groups[0]
	sk.Groups = append(sk.Groups, Group{H: core.HGroup{V: 9 << 16}})
	sk.Groups = slices.Delete(sk.Groups, 1, 2) // the group of handle 2
	for _, v := range []uint32{1, 2, 3, 4, 5, 9, 7} {
		h := core.HGroup{V: v << 16}
		var want *Group
		for i := range sk.Groups {
			if sk.Groups[i].H == h {
				want = &sk.Groups[i]
				break
			}
		}
		if got := sk.Group(h); got != want {
			t.Errorf("group %d: found %p, want %p", v, got, want)
		}
	}
}
