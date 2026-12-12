package sketch

import (
	"cmp"
	"encoding/csv"
	"io"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/srf"
)

// The bill of materials (roadmap 16.7, G2) counts the parts the model
// places by linking files: each link group places one, and a step and
// repeat, a mirror or a pattern of a link group places its copies too,
// but for a copy where the part already is, and a mirror that leaves
// the original out none more. A repeat of a repeat counts
// the copies of what it repeats. Groups left out of the model count
// none. A linked model counts as a part, and the parts it places in
// turn (Group.LinkParts, roadmap 29.3) count too, once for each place
// the model is. A step and repeat or a pattern of a group that is not a
// link copies that group's own solid only, which holds no linked part,
// so it counts none.

// BOMItem is a line of the bill of materials: the parts from one file
// at one size, configuration and set of passed values.
type BOMItem struct {
	// Part is the file's name without its folder and extension.
	Part string
	// File is the file relative to the folder of the model's file, as
	// the model's file stores a link (RelativePath); absolute while the
	// model is unsaved, or where no relative path reaches it. A file
	// reached by two paths, as through a symbolic link, is one part,
	// named by the path of the first link that places it.
	File string
	// Scale, Configuration and Params are what the links placing these
	// parts give the file: the scale it comes in at, 1 (or 0) for its
	// own size; the configuration passed to a model, "" for none; and
	// the values passed to its parameters. One file linked with
	// different ones is a line for each (Variant).
	Scale         float64
	Configuration string
	Params        []LinkParam
	// Count is how many the model places.
	Count int
	// Groups are the groups that place them, by name.
	Groups []string
	// Mass is one part's mass in g, from the first link group that
	// places it and has a density, its own or its file's (mass.go); 0
	// when none has, or not for all of the part, or when the model was
	// not generated. A part a linked model places takes the density set
	// on its link in that model, or its file's.
	Mass float64
}

// Variant says what sets the line apart from the other lines of the
// same file: "scale 2, configuration long, L = 80", or "" for a file
// linked as it is.
func (it BOMItem) Variant() string {
	var parts []string
	if it.Scale != 0 && it.Scale != 1 {
		parts = append(parts, "scale "+strconv.FormatFloat(it.Scale, 'g', -1, 64))
	}
	if it.Configuration != "" {
		parts = append(parts, "configuration "+it.Configuration)
	}
	ps := slices.Clone(it.Params)
	slices.SortFunc(ps, func(a, b LinkParam) int { return strings.Compare(a.Name, b.Name) })
	for _, p := range ps {
		parts = append(parts, p.Name+" = "+strconv.FormatFloat(p.Value, 'g', -1, 64))
	}
	return strings.Join(parts, ", ")
}

// BillOfMaterials is the model's parts, by file and variant, in the
// order of the first group that places each, with the files named
// relative to saveFile, the file the model is saved in or "" for none
// (RelativePath). A file one link names absolute and another relative,
// or that two paths reach, is one part.
func (sk *Sketch) BillOfMaterials(saveFile string) []BOMItem {
	return sk.billOfMaterials(saveFile, linkMass)
}

// billOfMaterials is BillOfMaterials with massOf giving one part's mass
// in g for the link group that places it, or 0 for none.
func (sk *Sketch) billOfMaterials(saveFile string, massOf func(*Group) float64) []BOMItem {
	// What each group places: count by part, a part named by partKey.
	placed := map[core.HGroup]map[string]int{}
	var items []BOMItem
	var keys []string
	index := map[string]int{}
	add := func(proto BOMItem, n int, by string) string {
		proto.File = RelativePath(saveFile, proto.File)
		key := partKey(saveFile, proto)
		i, ok := index[key]
		if !ok {
			i = len(items)
			index[key] = i
			keys = append(keys, key)
			base := filepath.Base(proto.File)
			proto.Part = strings.TrimSuffix(base, filepath.Ext(base))
			proto.Count, proto.Groups = 0, nil
			items = append(items, proto)
		}
		items[i].Count += n
		items[i].Groups = append(items[i].Groups, by)
		if items[i].Mass == 0 {
			items[i].Mass = proto.Mass
		}
		return key
	}
	for _, hg := range sk.GroupOrder {
		g := sk.Group(hg)
		if g == nil || g.Suppress || g.SuppressAll || sk.SuppressedReason(hg) != "" {
			continue
		}
		var src map[string]int
		copies := 0 // copies placed where the source isn't
		all := 0    // copies made, the one at the source's place too
		switch g.Type {
		case GroupLinked:
			if g.LinkFile == "" {
				continue
			}
			scale := cmp.Or(g.Scale, 1)
			own := BOMItem{File: g.LinkFile, Scale: scale, Configuration: g.LinkConfiguration,
				Params: slices.Clone(g.LinkParams), Mass: massOf(g)}
			mine := map[string]int{add(own, 1, g.DescriptionString()): 1}
			// What the linked model places in turn, named by the group
			// here and the groups there, at the size this link gives
			// the model.
			for _, it := range g.LinkParts {
				it.Scale = cmp.Or(it.Scale, 1) * scale
				it.Mass *= math.Abs(scale * scale * scale)
				mine[add(it, it.Count, g.DescriptionString()+" > "+strings.Join(it.Groups, ", "))] += it.Count
			}
			placed[hg] = mine
			continue
		case GroupTranslate, GroupRotate:
			src = placed[g.OpA]
			n, a0 := int(g.ValA), 0
			if g.Subtype == GroupOneSided && g.SkipFirst {
				a0, n = 1, n+1
			}
			for a := a0; a < n; a++ {
				all++
				if a*2-stepOffset(g.Subtype, n) != 0 {
					copies++
				}
			}
		case GroupMirror:
			src = placed[g.OpA]
			if g.MirrorSolid {
				// The whole solid so far: every part placed before.
				src = map[string]int{}
				for i, k := range keys {
					src[k] += items[i].Count
				}
			}
			// With the original kept, the reflection is one more;
			// without, it takes the original's place.
			all, copies = 2, 1
			if g.SkipFirst {
				all, copies = 1, 0
			}
		case GroupPathPattern:
			src = placed[g.OpA]
			all = int(math.Round(g.ValA))
			copies = all - 1
		default:
			continue
		}
		if len(src) == 0 {
			continue
		}
		mine := map[string]int{}
		for _, k := range slices.Sorted(maps.Keys(src)) {
			mine[k] = src[k] * all
			if n := src[k] * copies; n > 0 {
				add(items[index[k]], n, g.DescriptionString())
			}
		}
		placed[hg] = mine
	}
	return items
}

// partKey is what makes two links place the same part: the file, as the
// file system finds it through symbolic links, and what the links give
// it (Variant). A relative file is taken from the folder of saveFile;
// where the file can't be found, its cleaned path stands for it.
func partKey(saveFile string, it BOMItem) string {
	path := it.File
	if !filepath.IsAbs(path) && saveFile != "" {
		path = filepath.Join(filepath.Dir(saveFile), path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if found, err := filepath.EvalSymlinks(path); err == nil {
		path = found
	}
	return filepath.Clean(path) + "\x00" + it.Variant()
}

// linkMass is the mass in g of the part link group g places
// (Group.LinkedMass), or 0 when it has no density or no solid yet.
func linkMass(g *Group) float64 {
	if g.Density <= 0 && !g.LinkMaterial.IsSet() {
		return 0
	}
	m := &g.ThisMesh
	if len(g.ThisShell.Surface) > 0 {
		m = &srf.SMesh{}
		g.ThisShell.TriangulateInto(m)
	}
	return g.LinkedMass(m.CalculateVolume())
}

// WriteBOMCSV writes the bill of materials as CSV: a header, then a line
// for each part with its count, its file, the groups that place it, one
// part's mass in g, empty where it is not known, and its variant, empty
// for a file linked as it is.
func WriteBOMCSV(w io.Writer, items []BOMItem) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"part", "count", "file", "groups", "mass_g", "variant"}); err != nil {
		return err
	}
	for _, it := range items {
		mass := ""
		if it.Mass > 0 {
			mass = strconv.FormatFloat(it.Mass, 'f', 3, 64)
		}
		if err := cw.Write([]string{it.Part, strconv.Itoa(it.Count), it.File, strings.Join(it.Groups, "; "), mass, it.Variant()}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// BillOfMaterialsAsRead is BillOfMaterials for a sketch read from a
// file and not regenerated, as a linked model's is when the bill of
// the model linking it counts what it places: which groups are left
// out is worked out first. The sketch has no solids to weigh, so massOf
// gives one part's mass in g for the link group that places it, or 0.
func (sk *Sketch) BillOfMaterialsAsRead(massOf func(*Group) float64) []BOMItem {
	sk.markSuppressed()
	return sk.billOfMaterials("", massOf)
}

// RelativePath names path, a linked file, as seen from the model saved
// in saveFile: relative to its folder, as the model's file stores a
// link, so that the name stays short and stays true when the model and
// its parts move together. A relative path is that already, written
// with the system's separators: the model's file stores a link with
// '/', and on Windows the same file linked by its absolute path comes
// back from filepath.Rel with '\', which must name the same part. With
// no saveFile, or where no relative path reaches path (another volume),
// path is kept absolute.
func RelativePath(saveFile, path string) string {
	if path == "" {
		return path
	}
	if !filepath.IsAbs(path) {
		return filepath.Clean(filepath.FromSlash(path))
	}
	if saveFile == "" {
		return path
	}
	dir, err := filepath.Abs(filepath.Dir(saveFile))
	if err != nil {
		return path
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return path
	}
	return rel
}
