package fastdecline

import (
	"strconv"
	"testing"
)

// TestLabelsNameEachCondition holds labels to the constants: one label per
// Condition from 1 up to conditionEnd, the table's length equal to that
// count, each non-empty and none another's, and the zero Condition and one
// past the last rendering as Condition(n). It fails with a constant added
// and no label, a label emptied or duplicated, or String's range test
// dropped.
func TestLabelsNameEachCondition(t *testing.T) {
	if len(labels) != int(conditionEnd) {
		t.Fatalf("labels holds %d entries, want %d, one past each Condition", len(labels), conditionEnd)
	}
	seen := map[string]Condition{}
	for c := Condition(1); c < conditionEnd; c++ {
		label := c.String()
		if labels[c] == "" {
			t.Errorf("Condition %d has no label", c)
			continue
		}
		if prev, dup := seen[label]; dup {
			t.Errorf("Conditions %d and %d share the label %q", prev, c, label)
		}
		seen[label] = c
	}
	for _, c := range []Condition{0, conditionEnd} {
		if got, want := c.String(), "Condition("+strconv.Itoa(int(c))+")"; got != want {
			t.Errorf("Condition(%d).String() = %q, want %q", c, got, want)
		}
	}
}
