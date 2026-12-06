package loader

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// readAll drains and closes a resolved reader for assertions. Tests may read
// fully; the package itself never buffers (P4).
func readAll(t *testing.T, rc io.ReadCloser) string {
	t.Helper()
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("reading resolved body: %v", err)
	}
	return string(b)
}

// TestMapResolve pins, among the rest, Map's doc promise that it hands back
// the resolved location as given: the key is one that case-folding or path
// cleaning would respell.
func TestMapResolve(t *testing.T) {
	const key = "Sub/./A.xsd"
	r := Map(map[string]string{key: "<a/>"})

	rc, resolved, err := r.Resolve("urn:ns", key)
	if err != nil {
		t.Fatalf("Resolve(%q): %v", key, err)
	}
	if resolved != key {
		t.Errorf("resolved location = %q, want %q as given", resolved, key)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q, want <a/>", got)
	}

	_, _, err = r.Resolve("", "missing.xsd")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Resolve(missing) err = %v, want ErrNotFound", err)
	}
}

func TestMapCopiesInput(t *testing.T) {
	src := map[string]string{"a.xsd": "<a/>"}
	r := Map(src)
	src["a.xsd"] = "<mutated/>"
	delete(src, "a.xsd")

	rc, _, err := r.Resolve("", "a.xsd")
	if err != nil {
		t.Fatalf("Resolve after mutating source map: %v", err)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q, want <a/> (source mutation must not leak)", got)
	}
}

func TestFSResolve(t *testing.T) {
	fsys := fstest.MapFS{"schemas/a.xsd": {Data: []byte("<a/>")}}
	r := FS(fsys)

	rc, resolved, err := r.Resolve("", "schemas/a.xsd")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved != "schemas/a.xsd" {
		t.Errorf("resolved = %q", resolved)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q", got)
	}

	_, _, err = r.Resolve("", "schemas/missing.xsd")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("missing entry err = %v, want ErrNotFound", err)
	}
}

// TestFSRejectsInvalidPath pins the refusal FS's doc describes. The os.DirFS
// row is the one that needs the check before fsys.Open: os.DirFS answers
// these paths with fs.ErrInvalid, not fs.ErrNotExist.
func TestFSRejectsInvalidPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.xsd"), []byte("<m/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	mapFS := fstest.MapFS{"m.xsd": {Data: []byte("<m/>")}}
	for _, tc := range []struct {
		name string
		fsys fs.FS
		loc  string
	}{
		{"MapFS", mapFS, "./m.xsd"},
		{"MapFS", mapFS, "/m.xsd"},
		{"DirFS", os.DirFS(dir), "./m.xsd"},
	} {
		_, _, err := FS(tc.fsys).Resolve("", tc.loc)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s Resolve(%q) err = %v, want ErrNotFound", tc.name, tc.loc, err)
		}
		want := `loader: "` + tc.loc + `" is not a valid fs.FS path (fs.ValidPath)`
		if err == nil || err.Error() != want {
			t.Errorf("%s Resolve(%q) err = %v, want %s", tc.name, tc.loc, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "not found") {
			t.Errorf("%s Resolve(%q) err = %q, names \"not found\"", tc.name, tc.loc, err)
		}
	}

	// Guards: a valid, absent path keeps the not-found text; a valid present
	// one resolves.
	_, _, err := FS(mapFS).Resolve("", "missing.xsd")
	want := `loader: "missing.xsd" not found in fs: loader: schema document not found`
	if err == nil || err.Error() != want {
		t.Errorf("Resolve(missing.xsd) err = %v, want %s", err, want)
	}
	for _, fsys := range []fs.FS{mapFS, os.DirFS(dir)} {
		rc, _, err := FS(fsys).Resolve("", "m.xsd")
		if err != nil {
			t.Fatalf("Resolve(m.xsd): %v", err)
		}
		if got := readAll(t, rc); got != "<m/>" {
			t.Errorf("Resolve(m.xsd) body = %q, want <m/>", got)
		}
	}
}

func TestDirResolve(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.xsd"), []byte("<a/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.xsd"), []byte("<b/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := Dir(root)

	rc, resolved, err := r.Resolve("", "a.xsd")
	if err != nil {
		t.Fatalf("Resolve(a.xsd): %v", err)
	}
	if resolved != filepath.Join(root, "a.xsd") {
		t.Errorf("resolved = %q", resolved)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q", got)
	}

	// Legitimate nested relative path.
	rc, _, err = r.Resolve("", "sub/b.xsd")
	if err != nil {
		t.Fatalf("Resolve(sub/b.xsd): %v", err)
	}
	if got := readAll(t, rc); got != "<b/>" {
		t.Errorf("nested body = %q", got)
	}

	_, _, err = r.Resolve("", "missing.xsd")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("missing err = %v, want ErrNotFound", err)
	}
	// A relative miss names the location and the root, nothing else (#4077).
	if got, want := err.Error(), `loader: "missing.xsd" not found under "`+root+`": loader: schema document not found`; got != want {
		t.Errorf("missing err = %q, want %q", got, want)
	}
}

// TestDirResolveAbsoluteMiss pins that an absolute location's not-found error
// names the path Dir opened beneath the root beside the location as given, and
// names it once where the two coincide, under Dir("/") (#4077).
func TestDirResolveAbsoluteMiss(t *testing.T) {
	root := t.TempDir()
	absent := filepath.Join(t.TempDir(), "absent.xsd")
	joined := filepath.Join(root, absent)

	_, _, err := Dir(root).Resolve("", absent)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	want := `loader: "` + absent + `" not found under "` + root +
		`" (an absolute location is joined beneath the root: opened "` + joined + `"): loader: schema document not found`
	if got := err.Error(); got != want {
		t.Errorf("err = %q, want %q", got, want)
	}

	_, _, err = Dir("/").Resolve("", absent)
	if got, want := err.Error(), `loader: "`+absent+`" not found under "/": loader: schema document not found`; got != want {
		t.Errorf("Dir(\"/\") err = %q, want %q", got, want)
	}
}

// TestCanonicalCase exercises canonicalCase directly, so it is portable to any
// host: it depends on os.ReadDir and strings.EqualFold, never on whether the
// host's open(2) folds case.
func TestCanonicalCase(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "SubDir")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "schZ012_b.xsd"), []byte("<b/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Every segment's on-disk spelling is recovered, not just the last.
	wrong := filepath.Join("SUBDIR", "Schz012_B.xsd")
	if got, want := canonicalCase(root, wrong), filepath.Join(sub, "schZ012_b.xsd"); got != want {
		t.Errorf("canonicalCase(%q) = %q, want %q", wrong, got, want)
	}
	// Already-correct casing is a no-op.
	right := filepath.Join("SubDir", "schZ012_b.xsd")
	if got, want := canonicalCase(root, right), filepath.Join(sub, "schZ012_b.xsd"); got != want {
		t.Errorf("canonicalCase(%q) = %q, want %q", right, got, want)
	}
	// Degrade: no entry folds to the segment, so its casing survives as given.
	if got, want := canonicalCase(root, "Nope.xsd"), filepath.Join(root, "Nope.xsd"); got != want {
		t.Errorf("canonicalCase(no match) = %q, want %q", got, want)
	}
	// Degrade: the empty/dot relative path is root itself.
	for _, rel := range []string{"", "."} {
		if got := canonicalCase(root, rel); got != root {
			t.Errorf("canonicalCase(%q) = %q, want root %q", rel, got, root)
		}
	}
}

// TestMatchEntryNameExactWins pins the exact-match-before-fold-match order.
// It needs TWO on-disk entries that fold-equal, which only a case-SENSITIVE
// filesystem can hold, so the assertion is gated on the host actually keeping
// both apart.
func TestMatchEntryNameExactWins(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"A.xsd", "a.xsd"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("<x/>"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Skipf("host temp filesystem collapsed \"A.xsd\" and \"a.xsd\" into %d entry/entries; "+
			"exact-match-wins needs two fold-equal entries to exist", len(entries))
	}
	// os.ReadDir sorts, so "A.xsd" precedes "a.xsd": a fold-first scan would
	// answer "A.xsd" for want "a.xsd".
	if got := matchEntryName(entries, "a.xsd"); got != "a.xsd" {
		t.Errorf("matchEntryName(a.xsd) = %q, want exact match %q", got, "a.xsd")
	}
	if got := matchEntryName(entries, "A.xsd"); got != "A.xsd" {
		t.Errorf("matchEntryName(A.xsd) = %q, want exact match %q", got, "A.xsd")
	}
}

// TestDirResolveCanonicalIdentity is the end-to-end dedup property: on a
// case-insensitive host, two hints differing only in case return byte-identical
// resolved locations, so parser's docKey sees one document, not two (issue
// #417; the false reject it prevents is sch-props-correct clause 2).
//
// Capability is decided by a PROBE, never runtime.GOOS: a case-sensitive volume
// can be mounted on any OS and vice versa.
func TestDirResolveCanonicalIdentity(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "schZ012_b.xsd"), []byte("<b/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	probe, err := os.Open(filepath.Join(root, "Schz012_B.xsd"))
	if err != nil {
		t.Skipf("host filesystem is case-sensitive, cannot exercise the case-insensitive-open path: %v", err)
	}
	_ = probe.Close()

	r := Dir(root)
	rc, exact, err := r.Resolve("", "schZ012_b.xsd")
	if err != nil {
		t.Fatalf("Resolve(exact case): %v", err)
	}
	_ = rc.Close()
	rc, folded, err := r.Resolve("", "Schz012_B.xsd")
	if err != nil {
		t.Fatalf("Resolve(wrong case): %v", err)
	}
	_ = rc.Close()

	if exact != folded {
		t.Errorf("resolved identities differ: %q vs %q; the same file must dedup to one key", exact, folded)
	}
	if want := filepath.Join(root, "schZ012_b.xsd"); exact != want {
		t.Errorf("resolved = %q, want on-disk spelling %q", exact, want)
	}
}

func TestDirRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	// A secret sitting beside (outside) the root.
	outside := filepath.Join(filepath.Dir(root), "secret.txt")
	if err := os.WriteFile(outside, []byte("SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	r := Dir(root)
	for _, loc := range []string{
		"../secret.txt",
		"../../etc/passwd",
		"sub/../../secret.txt",
	} {
		_, _, err := r.Resolve("", loc)
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("Resolve(%q) err = %v, want ErrNotFound (traversal must be refused)", loc, err)
		}
	}
}

func TestHTTPResolve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/a.xsd":
			_, _ = w.Write([]byte("<a/>"))
		case "/gone.xsd":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	r := HTTP(srv.Client())

	rc, resolved, err := r.Resolve("", srv.URL+"/a.xsd")
	if err != nil {
		t.Fatalf("Resolve(a.xsd): %v", err)
	}
	if resolved != srv.URL+"/a.xsd" {
		t.Errorf("resolved = %q", resolved)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q", got)
	}

	// 404 → ErrNotFound.
	_, _, err = r.Resolve("", srv.URL+"/gone.xsd")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("404 err = %v, want ErrNotFound", err)
	}

	// Non-404 non-2xx → real error, NOT ErrNotFound.
	_, _, err = r.Resolve("", srv.URL+"/boom.xsd")
	if err == nil {
		t.Fatal("500 status: want error")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("500 err = %v, must NOT be ErrNotFound", err)
	}
}

func TestHTTPNilClientUsesDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte("<a/>"))
	}))
	defer srv.Close()

	r := HTTP(nil)
	rc, _, err := r.Resolve("", srv.URL+"/a.xsd")
	if err != nil {
		t.Fatalf("nil client Resolve: %v", err)
	}
	if got := readAll(t, rc); got != "<a/>" {
		t.Errorf("body = %q", got)
	}
}

func TestChainFirstHitWins(t *testing.T) {
	first := Map(map[string]string{"a.xsd": "<first/>"})
	second := Map(map[string]string{"a.xsd": "<second/>"})
	r := Chain(first, second)

	rc, _, err := r.Resolve("", "a.xsd")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := readAll(t, rc); got != "<first/>" {
		t.Errorf("body = %q, want <first/> (earliest resolver wins)", got)
	}
}

func TestChainFallsThroughNotFound(t *testing.T) {
	first := Map(map[string]string{"other.xsd": "<other/>"})
	second := Map(map[string]string{"a.xsd": "<second/>"})
	r := Chain(first, second)

	rc, resolved, err := r.Resolve("", "a.xsd")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved != "a.xsd" {
		t.Errorf("resolved = %q", resolved)
	}
	if got := readAll(t, rc); got != "<second/>" {
		t.Errorf("body = %q, want <second/>", got)
	}
}

func TestChainAllFailAggregates(t *testing.T) {
	r := Chain(
		Map(map[string]string{"x.xsd": "<x/>"}),
		Map(map[string]string{"y.xsd": "<y/>"}),
	)

	_, _, err := r.Resolve("urn:ns", "a.xsd")
	if err == nil {
		t.Fatal("all-fail: want error")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("aggregated err = %v, want errors.Is ErrNotFound", err)
	}
}

func TestChainEmpty(t *testing.T) {
	_, _, err := Chain().Resolve("", "a.xsd")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("empty chain err = %v, want ErrNotFound", err)
	}
}

// errResolver returns a fixed non-ErrNotFound error, standing in for a
// permission-denied-style real failure.
type errResolver struct{ err error }

func (e errResolver) Resolve(namespace, location string) (io.ReadCloser, string, error) {
	return nil, "", e.err
}

func TestChainRealErrorShortCircuits(t *testing.T) {
	realErr := os.ErrPermission
	reached := false
	sentinel := ResolverFunc(func(namespace, location string) (io.ReadCloser, string, error) {
		reached = true
		return Map(map[string]string{"a.xsd": "<a/>"}).Resolve(namespace, location)
	})

	r := Chain(errResolver{err: realErr}, sentinel)
	_, _, err := r.Resolve("", "a.xsd")

	if !errors.Is(err, realErr) {
		t.Errorf("err = %v, want the real permission error returned as-is", err)
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("real error must NOT be reported as ErrNotFound")
	}
	if reached {
		t.Errorf("Chain reached the second resolver after a real error; it must short-circuit")
	}
}

func TestResolverFuncAdapts(t *testing.T) {
	var r Resolver = ResolverFunc(func(namespace, location string) (io.ReadCloser, string, error) {
		return nil, "", ErrNotFound
	})
	_, _, err := r.Resolve("", "x")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}
