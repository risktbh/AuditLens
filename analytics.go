package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

func benford(rows []Row) Module {
	m := Module{Name: "Benford", Columns: []string{"Orders", "Observed (%)", "Expected (%)", "Gap (pp)"}}
	counts := [10]int{}
	lo, hi, n := math.MaxInt, 0, 0
	for _, r := range rows {
		a := r.Amount
		if a <= 0 {
			continue
		}
		lo = min(lo, a)
		hi = max(hi, a)
		n++
		for a >= 10 {
			a /= 10
		}
		counts[a]++
	}
	if n == 0 {
		m.Missing = "No positive order amounts."
		return m
	}
	var mad float64
	for d := 1; d <= 9; d++ {
		observed := float64(counts[d]) / float64(n)
		expected := math.Log10(1 + 1/float64(d))
		gap := observed - expected
		mad += math.Abs(gap) / 9
		m.Checks = append(m.Checks, Check{ID: fmt.Sprint(d), Values: []string{fmt.Sprint(counts[d]), fmt.Sprintf("%.3f", 100*observed), fmt.Sprintf("%.3f", 100*expected), fmt.Sprintf("%+.3f", 100*gap)}})
	}
	m.Note = fmt.Sprintf("Mean absolute deviation %.5f · %d positive PO amounts · IDR %d to %d.", mad, n, lo, hi)
	if n < 500 {
		m.Note += " Small sample (<500)."
	}
	if hi/lo < 100 {
		m.Note += " Narrow range (<100×)."
	}
	m.Note += " Descriptive only. Fixed prices, approval limits and synthetic data can distort this comparison."
	return m
}

const trees = 128

type point [5]float64
type isolationNode struct {
	axis              int
	split, correction float64
	left, right       *isolationNode
}

// Expected path length of an unsuccessful search in a random binary search tree.
func pathAdjustment(n int) float64 {
	h := 0.0
	for i := 2; i <= n; i++ {
		h += 2 / float64(i)
	}
	return h
}
func grow(sample []point, depth int, rng *rand.Rand) *isolationNode {
	leaf := func() *isolationNode { return &isolationNode{correction: pathAdjustment(len(sample))} }
	if len(sample) < 2 || depth == 0 {
		return leaf()
	}
	lo, hi := sample[0], sample[0]
	for _, p := range sample[1:] {
		for j, v := range p {
			lo[j] = min(lo[j], v)
			hi[j] = max(hi[j], v)
		}
	}
	axes := make([]int, 0, len(lo))
	for j := range lo {
		if lo[j] < hi[j] {
			axes = append(axes, j)
		}
	}
	if len(axes) == 0 {
		return leaf()
	}
	j := axes[rng.Intn(len(axes))]
	split := lo[j] + rng.Float64()*(hi[j]-lo[j])
	if split >= hi[j] {
		split = lo[j]
	}
	mid := 0
	for i, p := range sample {
		if p[j] <= split {
			sample[i], sample[mid] = sample[mid], sample[i]
			mid++
		}
	}
	return &isolationNode{axis: j, split: split, left: grow(sample[:mid], depth-1, rng), right: grow(sample[mid:], depth-1, rng)}
}
func (t *isolationNode) path(p point) float64 {
	length := 0.0
	for t.left != nil {
		length++
		if p[t.axis] <= t.split {
			t = t.left
		} else {
			t = t.right
		}
	}
	return length + t.correction
}
func forestScores(points []point) []float64 {
	size := min(256, len(points))
	depth := int(math.Ceil(math.Log2(float64(size))))
	rng := rand.New(rand.NewSource(2026))
	scores := make([]float64, len(points))
	sample := make([]point, size)
	for k := 0; k < trees; k++ {
		for i, j := range rng.Perm(len(points))[:size] {
			sample[i] = points[j]
		}
		tree := grow(sample, depth, rng)
		for i, p := range points {
			scores[i] += tree.path(p)
		}
	}
	for i := range scores {
		scores[i] = math.Exp2(-scores[i] / (trees * pathAdjustment(size)))
	}
	return scores
}
func anomalies(rows []Row) Module {
	m := Module{Name: "Isolation Forest", Columns: []string{"Score", "Amount (IDR)", "Qty"}}
	if len(rows) < 32 {
		m.Missing = "Isolation Forest requires at least 32 orders in this demo. Upload a larger workbook."
		return m
	}
	prices := map[string][]int{}
	vendors := map[string]int{}
	for _, r := range rows {
		keyM := key(r.Material)
		prices[keyM] = append(prices[keyM], r.Price)
		vendors[key(r.Vendor)]++
	}
	for _, a := range prices {
		sort.Ints(a)
	}
	pts := make([]point, len(rows))
	medians := make([]float64, len(rows))
	for i, r := range rows {
		a := prices[key(r.Material)]
		n := len(a)
		medians[i] = float64(a[n/2]+a[(n-1)/2]) / 2
		pts[i] = point{float64(r.Amount), float64(r.Qty), float64(r.Price), float64(r.Price) / medians[i], float64(vendors[key(r.Vendor)])}
	}
	scores := forestScores(pts)
	order := make([]int, len(rows))
	for i := range rows {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	m.Note = fmt.Sprintf("128 trees · %d orders per sample · trained locally on this scan. Review ≥ 0.60, High ≥ 0.70. Scores measure isolation, not fraud probability.", min(len(rows), 256))
	for _, i := range order {
		r := rows[i]
		p := pts[i]
		score := math.Round(scores[i]*10000) / 10000
		status := "Typical"
		if score >= 0.7 {
			status = "High"
		} else if score >= 0.6 {
			status = "Review"
		}
		detail := []string{fmt.Sprintf("%s · Unit price Rp %d · Material median Rp %.1f (%d orders)", r.Material, r.Price, medians[i], len(prices[key(r.Material)])), fmt.Sprintf("Price / median %.3f× · Vendor frequency %d orders", p[3], int(p[4])), fmt.Sprintf("Mean isolation path %.2f · Reference path %.2f", -math.Log2(scores[i])*pathAdjustment(min(len(rows), 256)), pathAdjustment(min(len(rows), 256)))}
		m.Checks = append(m.Checks, Check{ID: r.PO, Subject: r.Vendor, Status: status, Reason: strings.Join([]string{r.Material, fmt.Sprintf("%.2f× median", p[3])}, " · "), Values: []string{fmt.Sprintf("%.4f", score), fmt.Sprint(r.Amount), fmt.Sprint(r.Qty)}, Detail: detail})
	}
	return m
}
