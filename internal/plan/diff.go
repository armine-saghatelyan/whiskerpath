package plan

// Diff describes how a path changed between two plans.
type Diff struct {
	// Kept steps are in both plans in the same relative order.
	Kept []string `json:"kept"`
	// Dropped steps were only in the old plan.
	Dropped []string `json:"dropped"`
	// Added steps are only in the new plan.
	Added []string `json:"added"`
	// Reordered steps are in both plans but moved relative to the others.
	Reordered []string `json:"reordered"`
}

// Changed reports whether anything other than kept steps is present.
func (d Diff) Changed() bool {
	return len(d.Dropped) > 0 || len(d.Added) > 0 || len(d.Reordered) > 0
}

// Compare diffs two step ID lists. Steps in both lists that form their
// longest common subsequence are kept; the remaining shared steps are
// reordered. Kept, Added and Reordered follow the new order; Dropped
// follows the old order.
func Compare(old, cur []string) Diff {
	inOld, inCur := set(old), set(cur)
	var a, b []string
	var d Diff
	for _, id := range old {
		if inCur[id] {
			a = append(a, id)
		} else {
			d.Dropped = append(d.Dropped, id)
		}
	}
	for _, id := range cur {
		if inOld[id] {
			b = append(b, id)
		}
	}
	keep := set(lcs(a, b))
	for _, id := range cur {
		switch {
		case !inOld[id]:
			d.Added = append(d.Added, id)
		case keep[id]:
			d.Kept = append(d.Kept, id)
		default:
			d.Reordered = append(d.Reordered, id)
		}
	}
	return d
}

func set(ids []string) map[string]bool {
	m := make(map[string]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}

// lcs returns a longest common subsequence of a and b, choosing the same
// one every time for the same input.
func lcs(a, b []string) []string {
	n, m := len(a), len(b)
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out []string
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}
