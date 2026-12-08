package issuefeed

import (
	"strings"
	"testing"
)

// row is a projection of the feed's row, as a reader declares one.
type row struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Body   string `json:"body"`
}

// TestDecodeEmpty pins [Decode]'s empty-input rule over no bytes and over
// whitespace alone.
func TestDecodeEmpty(t *testing.T) {
	for _, in := range []string{"", "\n", " \t\r\n "} {
		rows, fed, err := Decode[row](strings.NewReader(in), "state")
		if err != nil || fed || rows != nil {
			t.Errorf("Decode(%q) = %v, %v, %v; want nil, false, nil", in, rows, fed, err)
		}
	}
}

// TestDecode reads a feed, an empty list included, and carries a `null`
// required value as its field's zero value.
func TestDecode(t *testing.T) {
	rows, fed, err := Decode[row](strings.NewReader(`[{"number":1,"state":"open","body":null,"title":"t"}]`+"\n"), "state", "body")
	if err != nil || !fed {
		t.Fatalf("Decode = %v, %v; want fed, nil", fed, err)
	}
	if len(rows) != 1 || rows[0] != (row{Number: 1, State: "open"}) {
		t.Errorf("rows = %+v", rows)
	}

	rows, fed, err = Decode[row](strings.NewReader(`[]`), "state")
	if err != nil || !fed || len(rows) != 0 {
		t.Errorf("Decode([]) = %v, %v, %v; want empty, fed, nil", rows, fed, err)
	}
}

// TestDecodeErrors pins each refusal's message.
func TestDecodeErrors(t *testing.T) {
	cases := []struct {
		name, in string
		want     string
	}{
		{"not JSON", `not json`, "parsing issue JSON from stdin: invalid character 'o' in literal null (expecting 'u')"},
		{"not an array", `{"number":1}`, "parsing issue JSON from stdin: json: cannot unmarshal object into Go value of type []json.RawMessage"},
		{"trailing input", `[] x`, "parsing issue JSON from stdin: input continues after the issue array"},
		{"row not an object", `[1]`, "parsing issue JSON from stdin: row 1: json: cannot unmarshal number into Go value of type map[string]json.RawMessage"},
		{"field of the wrong type", `[{"number":1,"state":2,"body":""}]`, "parsing issue JSON from stdin: row 1: json: cannot unmarshal number into Go struct field row.state of type string"},
		{
			"no row carries the field", `[{"number":4,"body":""},{"number":5,"body":""}]`,
			`no row of the fed issue list carries a "state" field (first: #4) — reshape the input per docs/ROUTINES.md's "Survey input"`,
		},
		{
			"some rows lack the field", `[{"number":4,"state":"open","body":""},{"number":5,"body":""},{"number":6}]`,
			`issue #5 is the first of 2 of 3 fed rows carrying no "state" field — reshape the input per docs/ROUTINES.md's "Survey input"`,
		},
		{
			"first required field reported first", `[{"number":4,"state":"open"},{"number":5}]`,
			`issue #5 is the first of 1 of 2 fed rows carrying no "state" field — reshape the input per docs/ROUTINES.md's "Survey input"`,
		},
		{
			"row with no number", `[{"state":"open"}]`,
			`no row of the fed issue list carries a "body" field (first: #0) — reshape the input per docs/ROUTINES.md's "Survey input"`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, fed, err := Decode[row](strings.NewReader(c.in), "state", "body")
			if err == nil || fed {
				t.Fatalf("Decode = fed %v, err %v; want an error", fed, err)
			}
			if err.Error() != c.want {
				t.Errorf("error =\n%s\nwant\n%s", err, c.want)
			}
		})
	}
}
