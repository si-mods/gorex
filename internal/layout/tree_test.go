package layout

import (
	"math"
	"testing"
)

func leafWidths(n *Node, x, w float64, out map[string]float64) {
	if n == nil {
		return
	}
	if n.IsLeaf() {
		out[n.SID] = w
		return
	}
	if n.Vertical {
		leafWidths(n.A, x, w, out)
		leafWidths(n.B, x, w, out)
		return
	}
	r := float64(n.Ratio)
	leafWidths(n.A, x, w*r, out)
	leafWidths(n.B, x+w*r, w*(1-r), out)
}

func assertApprox(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.005 {
		t.Errorf("%s = %.4f, want %.4f", label, got, want)
	}
}

func TestEqualizeHorizontalChainRepeatedSplits(t *testing.T) {
	a := &Node{SID: "a"}
	tab := &Tab{Root: a}

	splitRight := func(target *Node, sid string) *Node {
		next := &Node{SID: sid}
		sp := &Node{Ratio: 0.5, A: target, B: next}
		tab.Replace(target, sp)
		EqualizeHorizontalChain(tab.Root, sp)
		return next
	}

	b := splitRight(a, "b")
	w := map[string]float64{}
	leafWidths(tab.Root, 0, 1, w)
	assertApprox(t, "2-col a", w["a"], 0.5)
	assertApprox(t, "2-col b", w["b"], 0.5)

	c := splitRight(b, "c")
	w = map[string]float64{}
	leafWidths(tab.Root, 0, 1, w)
	for _, sid := range []string{"a", "b", "c"} {
		assertApprox(t, "3-col "+sid, w[sid], 1.0/3.0)
	}

	_ = splitRight(c, "d")
	w = map[string]float64{}
	leafWidths(tab.Root, 0, 1, w)
	for _, sid := range []string{"a", "b", "c", "d"} {
		assertApprox(t, "4-col "+sid, w[sid], 0.25)
	}

	// Splitting the leftmost column keeps all 5 columns equal.
	_ = splitRight(a, "e")
	w = map[string]float64{}
	leafWidths(tab.Root, 0, 1, w)
	for _, sid := range []string{"a", "e", "b", "c", "d"} {
		assertApprox(t, "5-col "+sid, w[sid], 0.2)
	}
}

func TestEqualizeHorizontalChainPreservesVerticalAndCustomAncestors(t *testing.T) {
	a := &Node{SID: "a"}
	b1 := &Node{SID: "b1"}
	b2 := &Node{SID: "b2"}
	vSplit := &Node{Vertical: true, Ratio: 0.7, A: b1, B: b2}
	c := &Node{SID: "c"}
	// Custom 0.30 / 0.70 outer split; right side is equalized 0.50 / 0.50.
	right := &Node{Ratio: 0.5, A: vSplit, B: c}
	tab := &Tab{Root: &Node{Ratio: 0.3, A: a, B: right}}

	d := &Node{SID: "d"}
	sp := &Node{Ratio: 0.5, A: c, B: d}
	tab.Replace(c, sp)
	EqualizeHorizontalChain(tab.Root, sp)

	assertApprox(t, "custom outer ratio", float64(tab.Root.Ratio), 0.3)
	assertApprox(t, "vertical ratio", float64(vSplit.Ratio), 0.7)

	w := map[string]float64{}
	leafWidths(tab.Root, 0, 1, w)
	assertApprox(t, "a", w["a"], 0.3)
	assertApprox(t, "b1", w["b1"], 0.7/3.0)
	assertApprox(t, "b2", w["b2"], 0.7/3.0)
	assertApprox(t, "c", w["c"], 0.7/3.0)
	assertApprox(t, "d", w["d"], 0.7/3.0)
}

func TestRemoveRebalancesEqualizedHorizontalChain(t *testing.T) {
	a, b, c := &Node{SID: "a"}, &Node{SID: "b"}, &Node{SID: "c"}
	tab := &Tab{Root: &Node{Ratio: float32(1.0 / 3.0), A: a, B: &Node{Ratio: 0.5, A: b, B: c}}}

	tab.Remove(c)
	assertApprox(t, "after removing c from equalized 3-col", float64(tab.Root.Ratio), 0.5)

	// Custom ancestor ratio stays untouched on Remove.
	x, y, z := &Node{SID: "x"}, &Node{SID: "y"}, &Node{SID: "z"}
	custom := &Tab{Root: &Node{Ratio: 0.3, A: x, B: &Node{Ratio: 0.5, A: y, B: z}}}
	custom.Remove(z)
	assertApprox(t, "custom ratio kept on remove", float64(custom.Root.Ratio), 0.3)
}
