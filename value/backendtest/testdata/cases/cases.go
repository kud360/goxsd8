// Package cases is a package whose name a package-level name of Run's
// driver would collide with, imported by TestCertifyEmissions' doctored
// Emitter.
package cases

// True reports whether lexical is "true" or "1".
func True(lexical []byte) bool {
	return string(lexical) == "true" || string(lexical) == "1"
}
