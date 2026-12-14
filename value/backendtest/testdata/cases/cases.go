// Package cases is named as the driver's case table once was: the doctored
// Emitter of TestCertifyEmissions' row importing it builds only while the
// driver declares no package-level name cases.
package cases

// True reports whether lexical is "true" or "1".
func True(lexical []byte) bool {
	return string(lexical) == "true" || string(lexical) == "1"
}
