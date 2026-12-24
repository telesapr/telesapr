package sketch_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/telesapr/telesapr/pkg/core"
	"github.com/telesapr/telesapr/pkg/sketch"
)

// TestDeleteTakesWhatGoes deletes each group and each request of the
// drawings here in turn, and what goes with it is what DeleteTakes said
// would.
func TestDeleteTakesWhatGoes(t *testing.T) {
	t.Parallel()
	took := 0
	for _, file := range corpus(t) {
		if !strings.HasSuffix(file, "/normal.tlspr") {
			continue
		}
		sk := loadFixture(t, file)
		if sk == nil {
			continue
		}
		groups, requests := deletable(sk)
		for _, h := range groups {
			took += checkTakes(t, file, []core.HGroup{h}, nil)
		}
		for _, h := range requests {
			took += checkTakes(t, file, nil, []core.HRequest{h})
		}
	}
	if took < 50 {
		t.Errorf("only %d things went with the deletes: the drawings test nothing", took)
	}
}

// deletable is the groups and requests of sk but the references.
func deletable(sk *sketch.Sketch) (groups []core.HGroup, requests []core.HRequest) {
	for i := range sk.Groups {
		if h := sk.Groups[i].H; h.V != core.HGroupReferences {
			groups = append(groups, h)
		}
	}
	for i := range sk.Requests {
		if h := sk.Requests[i].H; !h.IsFromReferences() {
			requests = append(requests, h)
		}
	}
	return groups, requests
}

// checkTakes deletes groups and requests from a fresh copy of file, and
// checks what else went against DeleteTakes. It gives how much did.
func checkTakes(t *testing.T, file string, groups []core.HGroup, requests []core.HRequest) int {
	t.Helper()
	sk := loadFixture(t, file)
	sk.GenerateAllTyped(sketch.GenerateAll)
	takes := sk.DeleteTakes(groups, requests)
	wereGroups, wereRequests := deletable(sk)
	was, wasIn := slices.Clone(sk.Constraints), make(map[core.HRequest]core.HGroup)
	for i := range sk.Requests {
		wasIn[sk.Requests[i].H] = sk.Requests[i].Group
	}

	if len(groups) > 0 {
		sk.Groups = slices.DeleteFunc(sk.Groups, func(g sketch.Group) bool { return slices.Contains(groups, g.H) })
		sk.GenerateAllTyped(sketch.GenerateAll)
	} else {
		var sel []sketch.Selection
		for _, h := range requests {
			sel = append(sel, sketch.Selection{Entity: h.Entity(0)})
		}
		sk.DeleteSelection(sel)
	}

	var went sketch.Taken
	for _, h := range wereGroups {
		if sk.Group(h) == nil && !slices.Contains(groups, h) {
			went.Groups = append(went.Groups, h)
		}
	}
	for _, h := range wereRequests {
		// One of a group that went is told by the group.
		if sk.Request(h) == nil && !slices.Contains(requests, h) && sk.Group(wasIn[h]) != nil {
			went.Requests = append(went.Requests, h)
		}
	}
	for i := range was {
		c := &was[i]
		trivial := c.Type == core.ConstraintPointsCoincident || c.Type == core.ConstraintHorizontal || c.Type == core.ConstraintVertical
		if sk.Constraint(c.H) == nil && !trivial && sk.Group(c.Group) != nil {
			went.Constraints = append(went.Constraints, c.H)
		}
	}
	slices.SortFunc(went.Groups, func(a, b core.HGroup) int { return int(a.V) - int(b.V) })
	slices.SortFunc(takes.Groups, func(a, b core.HGroup) int { return int(a.V) - int(b.V) })
	if !slices.Equal(went.Groups, takes.Groups) || !slices.Equal(went.Requests, takes.Requests) || !slices.Equal(went.Constraints, takes.Constraints) {
		t.Errorf("%s: deleting %v %v took %v, not %v as said", file, groups, requests, went, takes)
	}
	return len(went.Groups) + len(went.Requests) + len(went.Constraints)
}
