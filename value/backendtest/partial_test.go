package backendtest_test

import (
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/value/backendtest"
)

// TestRunCallerOwnedPartial certifies a backend whose xs:decimal mapping this
// package's caller owns, composed over builtin/strict for every other type:
// the first of the two partial-backend shapes backendtest.Absent's doc states,
// over the exactPartial that ExampleRun_capabilities defines and reads.
// Run fails it if the caller's Parse accepts a lexical the decimal vectors
// hold invalid, or if exact drops a capability a decimal facet requires.
func TestRunCallerOwnedPartial(t *testing.T) {
	backendtest.Run(t, value.Override(strict.New(), exactPartial()))
}

// TestExactCanonicalForeignValue holds exactPartial's Canonical to an error,
// not a panic, on a value its Parse did not produce.
func TestExactCanonicalForeignValue(t *testing.T) {
	if c, err := exactPartial().mapping.Canonical("10"); err == nil {
		t.Errorf("Canonical(%q) = %q, nil; want an error for a value that is not an exact", "10", c)
	}
}
