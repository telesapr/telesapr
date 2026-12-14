// Package link loads what a sketch links: the files of its link groups
// and the pictures of its image requests. It knows no document format
// of its own: a format registers a Loader for its extension, as
// pkg/persist/tlspr does for .tlspr. IDF boards (.emn), STL and OBJ
// meshes (.stl, .obj) and STEP files (.step, .stp, through pkg/persist/step) are
// built in.
//
// It ports the linking half of solvespace/src/file.cpp:
// ReloadAllLinked, ReloadLinkedImage and LocateImportedFile.
package link

import (
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
	"github.com/telesapr/telesapr/pkg/srf"
)

// Loader reads the mesh and shell of a linked file at path into m and
// sh, returning its entities, and may add the file's styles to sk. It
// is false when the file can't be read.
type Loader func(path string, sk *sketch.Sketch, m *srf.SMesh, sh *srf.SShell) ([]core.Entity, bool)

// Report is what a loader says about a file it read, for the group
// that links it (sketch.Group.LinkInfo and LinkProblem).
type Report struct {
	Info    []string
	Problem string
	// Flat counts the triangles in the shell in place of the surfaces of
	// what could not be read exactly (sketch.Group.LinkFlat).
	Flat int
	// Model is set for a file that is a model, with parameters it was
	// regenerated with or saved with, and configurations.
	Model          bool
	Parameters     []sketch.Parameter
	Configurations []string
	Datums         []sketch.Datum
	Threads        []sketch.LinkedThread
	// Material is what the model weighs by (sketch.Group.LinkMaterial).
	Material sketch.FileMaterial
	// Sources are the files a model's solid was made from, as its file
	// records them, or as its regeneration read them (SourcesOf).
	Sources []Source
}

// AddFlat says of a model that n flat triangles stand in its solid for
// parts of the STEP files it links, itself or through its links, that
// could not be read exactly; nothing for none.
func (r *Report) AddFlat(n int) {
	if n == 0 {
		return
	}
	r.Flat += n
	r.Info = append(r.Info, fmt.Sprintf("%s in it for parts of a linked STEP file that could not be read exactly", plural(n, "flat triangle")))
}

// clone is a copy of r that shares nothing with it.
func (r Report) clone() Report {
	r.Info = slices.Clone(r.Info)
	r.Parameters = slices.Clone(r.Parameters)
	r.Configurations = slices.Clone(r.Configurations)
	r.Datums = slices.Clone(r.Datums)
	r.Threads = slices.Clone(r.Threads)
	r.Sources = slices.Clone(r.Sources)
	return r
}

// ReportingLoader is a Loader that also describes the file, and says
// what of it it could not read.
type ReportingLoader func(path string, sk *sketch.Sketch, m *srf.SMesh, sh *srf.SShell, rep *Report) ([]core.Entity, bool)

var (
	loadersMu sync.RWMutex
	loaders   = map[string]ReportingLoader{
		"emn": quiet(linkIDF),
		"stl": func(path string, sk *sketch.Sketch, m *srf.SMesh, _ *srf.SShell, _ *Report) ([]core.Entity, bool) {
			return linkStl(path, sk, m)
		},
		"obj": func(path string, sk *sketch.Sketch, m *srf.SMesh, _ *srf.SShell, _ *Report) ([]core.Entity, bool) {
			return linkObj(path, sk, m)
		},
		"step": linkStep,
		"stp":  linkStep,
	}
)

// quiet makes a Loader a ReportingLoader that reports nothing.
func quiet(l Loader) ReportingLoader {
	if l == nil {
		return nil
	}
	return func(path string, sk *sketch.Sketch, m *srf.SMesh, sh *srf.SShell, _ *Report) ([]core.Entity, bool) {
		return l(path, sk, m, sh)
	}
}

// Register makes l the loader of linked files with extension ext,
// given without its dot and matched ignoring case.
func Register(ext string, l Loader) {
	RegisterReporting(ext, quiet(l))
}

// RegisterReporting makes l the loader of linked files with extension
// ext, as Register does.
func RegisterReporting(ext string, l ReportingLoader) {
	loadersMu.Lock()
	defer loadersMu.Unlock()
	loaders[strings.ToLower(ext)] = l
}

// loaderFor is the registered loader of path's extension, or nil.
func loaderFor(path string) ReportingLoader {
	loadersMu.RLock()
	defer loadersMu.RUnlock()
	return loaders[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]
}

// Path resolves a link, which the file holding it names relative to
// itself.
func Path(saveFile, link string) string {
	if filepath.IsAbs(link) {
		return link
	}
	return filepath.Join(filepath.Dir(saveFile), filepath.FromSlash(link))
}

// LocateResponse is what the user answered when a linked file was
// missing.
type LocateResponse int

const (
	// LocateNo: the file stays missing; what depends on it is pruned.
	LocateNo LocateResponse = iota
	// LocateYes: the file was found at the path returned with it.
	LocateYes
	// LocateCancel: stop loading.
	LocateCancel
	// LocateGaveUp: the user wanted to find the file but chose none,
	// where cancelling isn't allowed; nothing is remembered about it.
	LocateGaveUp
)

// LocateFunc asks the user to find a linked file or image that couldn't
// be read, named relative to the sketch's file, and returns where it is
// now. canCancel says whether loading can be given up; it can when a
// file is being opened, not when the sketch is regenerated or undone.
type LocateFunc func(name string, isImage, canCancel bool) (path string, resp LocateResponse)

// ErrCancelled is a loader's error when the user cancelled loading at
// a missing linked file.
var ErrCancelled = errors.New("loading cancelled")

// RelativeLink names a file the user chose as the sketch's file links
// it: relative to the sketch's folder when it can be; else absolute.
func RelativeLink(saveFile, chosen string) string {
	abs, err := filepath.Abs(chosen)
	if err != nil {
		return chosen
	}
	if saveFile == "" {
		return abs
	}
	dir, err := filepath.Abs(filepath.Dir(saveFile))
	if err != nil {
		return abs
	}
	rel, err := filepath.Rel(dir, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(rel)
}

// Options say how ReloadAll treats what it can't read.
type Options struct {
	// CanCancel lets the user give up loading at a missing file.
	CanCancel bool
	// Locate, when set, asks the user to find a missing file; without
	// it a missing file counts as declined, as a batch conversion and a
	// script must take it.
	Locate LocateFunc
	// Corrupted, when set, tells the user that an image they found
	// through Locate can't be read.
	Corrupted func(file string)
	// Fallback loads a link whose extension has no registered loader;
	// without one such a link counts as unreadable.
	Fallback Loader
	// Only, when set, are the link groups to read; the others keep what
	// they read before.
	Only []core.HGroup
}

// ReloadAll loads the entities, mesh and shell of every file the sketch
// links, and the pictures of its image requests, asking the user to
// find a missing one through o.Locate. It is false when the
// user cancelled.
func ReloadAll(sk *sketch.Sketch, saveFile string, o Options) bool {
	return reloadAll(sk, saveFile, o, &loadCtx{open: map[string]bool{}})
}

// loadCtx is what a reload passes down to the reloads of the models it
// regenerates: the files open above it, and the files what it read
// depends on.
type loadCtx struct {
	open map[string]bool
	deps *[]stamp
}

func reloadAll(sk *sketch.Sketch, saveFile string, o Options, ctx *loadCtx) bool {
	canCancel := o.CanCancel
	locate := o.Locate
	if locate == nil {
		locate = func(string, bool, bool) (string, LocateResponse) { return "", LocateNo }
	}
	// If we prompted for this specific file before, don't ask again.
	linkMap := make(map[string]string)

	for i := range sk.Groups {
		g := &sk.Groups[i]
		if g.Type != sketch.GroupLinked || (o.Only != nil && !slices.Contains(o.Only, g.H)) {
			continue
		}

		g.ImpEntity = nil
		g.ImpMesh.Clear()
		g.ImpShell.Clear()
		g.LinkInfo, g.LinkProblem, g.LinkParts = nil, "", nil
		g.LinkFlat = 0
		g.LinkModelRead, g.LinkPartParameters, g.LinkConfigurations, g.LinkDatums = false, nil, nil, nil
		g.LinkThreads, g.LinkStamps = nil, nil
		g.LinkMaterial = sketch.FileMaterial{}
		g.LinkSources, g.LinkOutOfDate = nil, nil
		g.LinkLoaded = g.LinkOverridesKey()

		if found, ok := linkMap[g.LinkFile]; ok {
			g.LinkFile = found
		}

		for {
			linkFile := Path(saveFile, g.LinkFile)
			load := loaderFor(linkFile)
			if load == nil {
				load = quiet(o.Fallback)
			}
			solid := g.LinkAsSolid && IsStep(linkFile)
			if solid {
				load = linkStepSolid
			}
			var rep Report
			loaded := false
			overrides := g.LinkOverridesKey()
			// The files this group's reading stands on, for the group
			// and for whatever reads the sketch holding it.
			var deps []stamp
			gctx := &loadCtx{open: ctx.open, deps: &deps}
			switch {
			case overrides != "" && readerFor(linkFile) != nil:
				g.ImpEntity, loaded = cachedLoadAs(regenerating(g, ctx), linkFile, solid, overrides, sk, &g.ImpMesh, &g.ImpShell, &rep, gctx)
			case load != nil:
				g.ImpEntity, loaded = cachedLoadAs(plain(load), linkFile, solid, "", sk, &g.ImpMesh, &g.ImpShell, &rep, gctx)
				switch {
				case loaded && g.IsParametricLink():
					rep.Problem = joinProblems(rep.Problem, "the file is not a model, so it takes no configuration or parameter values")
				case loaded && overrides != "":
					rep.Problem = joinProblems(rep.Problem, "the file is not a model, so it is read as it is, not regenerated")
				}
			}
			g.LinkStamps = linkStamps(linkFile, deps)
			if ctx.deps != nil {
				*ctx.deps = append(*ctx.deps, deps...)
			}
			if loaded {
				g.LinkInfo, g.LinkProblem, g.LinkFlat = rep.Info, rep.Problem, rep.Flat
				g.LinkModelRead, g.LinkPartParameters, g.LinkConfigurations = rep.Model, rep.Parameters, rep.Configurations
				g.LinkDatums = rep.Datums
				g.LinkThreads = rep.Threads
				g.LinkMaterial = rep.Material
				noteSources(g, linkFile, rep.Sources)
				g.LinkParts = LinkedParts(saveFile, linkFile)
				// We loaded the data, good. Now import its dependencies
				// as well.
				for j := range g.ImpEntity {
					e := &g.ImpEntity[j]
					if e.Type != core.EntityImage {
						continue
					}
					if !reloadLinkedImage(sk, linkFile, &e.File, canCancel, locate, o.Corrupted) {
						return false
					}
				}
				if g.IsTriangleMeshAssembly() {
					g.ForceToMesh = true
				}
				break
			}
			if _, asked := linkMap[g.LinkFile]; asked {
				// User was already asked to and refused to locate a
				// missing linked file.
				break
			}
			// The file was moved; prompt the user for its new location.
			path, resp := locate(g.LinkFile, false, canCancel)
			if resp == LocateYes {
				found := RelativeLink(saveFile, path)
				linkMap[g.LinkFile] = found
				g.LinkFile = found
				continue
			}
			if resp == LocateCancel {
				return false
			}
			if resp == LocateNo {
				// Geometry will be pruned by GenerateAll().
				linkMap[g.LinkFile] = ""
			}
			break
		}
	}

	for i := range sk.Requests {
		r := &sk.Requests[i]
		if r.Type != sketch.RequestImage {
			continue
		}
		if !reloadLinkedImage(sk, saveFile, &r.File, canCancel, locate, o.Corrupted) {
			return false
		}
	}
	return true
}

// ReloadAllLinked reloads the linked files and images of sk, relative
// to saveFile, the file the sketch is saved in or "", without the
// choice to cancel. Undo and regeneration call it.
func ReloadAllLinked(sk *sketch.Sketch, saveFile string) {
	ReloadAll(sk, saveFile, Options{})
}

// readImage reads a PNG image file, or nil if it can't.
func readImage(path string) *sketch.Image {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	pixels, err := png.Decode(f)
	if err != nil {
		return nil
	}
	b := pixels.Bounds()
	return &sketch.Image{Width: b.Dx(), Height: b.Dy(), Pixels: pixels}
}

// reloadLinkedImage loads the image *file, named relative to saveFile,
// into the sketch's images, asking the user to find it through locate
// when it can't be read, telling them through corrupted (when set) that
// the one they found can't be read either, and renaming *file to where
// it was found. It is false when the user cancelled, which canCancel
// allows.
func reloadLinkedImage(sk *sketch.Sketch, saveFile string, file *string, canCancel bool,
	locate LocateFunc, corrupted func(file string)) bool {
	if *file == "" {
		return true
	}
	if _, ok := sk.Images[*file]; ok {
		return true
	}
	if sk.Images == nil {
		sk.Images = make(map[string]*sketch.Image)
	}

	img := readImage(Path(saveFile, *file))
	if img == nil {
		// The file was moved; prompt the user for its new location.
		switch path, resp := locate(*file, true, canCancel); resp {
		case LocateYes:
			*file = RelativeLink(saveFile, path)
			if _, ok := sk.Images[*file]; ok {
				return true
			}
			img = readImage(Path(saveFile, *file))
			if img == nil && corrupted != nil {
				corrupted(*file)
			}
		case LocateCancel:
			return false
		case LocateGaveUp:
			if canCancel {
				return false
			}
		}
		// We don't know where the file is, record it as absent.
	}
	sk.Images[*file] = img
	return true
}

// LoadLinkedImage loads image file, named relative to saveFile, into
// the sketch's images unless it is there already, and reports whether
// the sketch now has its pixels.
func LoadLinkedImage(sk *sketch.Sketch, saveFile, file string) bool {
	if _, ok := sk.Images[file]; !ok {
		if sk.Images == nil {
			sk.Images = make(map[string]*sketch.Image)
		}
		sk.Images[file] = readImage(Path(saveFile, file))
	}
	return sk.Images[file] != nil
}

// RebaseLinks rewrites the linked files and images of sk, named
// relative to the file the sketch was in (from, or "" for a new
// sketch), relative to the file it is saved in next (to). It fails when
// a link can't be made relative, such as across Windows volumes, and
// then changes nothing.
func RebaseLinks(sk *sketch.Sketch, from, to string) (badLink string, err error) {
	rebase := func(link string) (string, error) {
		if link == "" {
			return "", nil
		}
		abs, err := filepath.Abs(Path(from, link))
		if err != nil {
			return "", err
		}
		dir, err := filepath.Abs(filepath.Dir(to))
		if err != nil {
			return "", err
		}
		rel, err := filepath.Rel(dir, abs)
		if err != nil {
			return "", err
		}
		return filepath.ToSlash(rel), nil
	}

	groups := make([]string, len(sk.Groups))
	for i := range sk.Groups {
		rel, err := rebase(sk.Groups[i].LinkFile)
		if err != nil {
			return sk.Groups[i].LinkFile, err
		}
		groups[i] = rel
	}
	requests := make([]string, len(sk.Requests))
	for i := range sk.Requests {
		rel, err := rebase(sk.Requests[i].File)
		if err != nil {
			return sk.Requests[i].File, err
		}
		requests[i] = rel
	}

	for i := range sk.Groups {
		sk.Groups[i].LinkFile = groups[i]
	}
	for i := range sk.Requests {
		old := sk.Requests[i].File
		if old == requests[i] {
			continue
		}
		sk.Requests[i].File = requests[i]
		if img, ok := sk.Images[old]; ok {
			sk.Images[requests[i]] = img
		}
		for j := range sk.Entities {
			if sk.Entities[j].File == old {
				sk.Entities[j].File = requests[i]
			}
		}
	}
	return "", nil
}
