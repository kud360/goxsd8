// Package issuefeed reads the issue list `go tool issuefeed` writes, the
// survey feed: a JSON array of issue rows, each projected by its reader onto
// the fields that reader needs. It is the one home of the feed decode, the
// empty-input rule, the required-field check and the label shape for `go tool
// queueaudit` (STYLE T4). `go tool gapaudit` and `go tool wipsurvey` still
// carry their own copies, and #1735 moves them here.
//
// Empty input — no bytes, or whitespace only — is a supported mode and not an
// error: [Decode] reports it as no feed at all, which its caller prints as
// such. A row is checked for each required field by key presence, so a key
// whose value is JSON `null` is carried and decodes to its field's zero value,
// while an absent key is an error naming the first row that lacks it.
package issuefeed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Label is one entry of a row's `labels` array, `{name}` in the feed; a row
// projection declares its labels as a slice of it. Other keys a channel
// emits beside the name decode away.
type Label struct {
	Name string `json:"name"`
}

// Decode reads the feed from r into rows of T, after checking that every row
// carries each key in required. It returns fed false, and no error, when r
// holds nothing but whitespace. It returns an error for input that is not one
// JSON array of objects decoding into T, for anything after that array but
// whitespace, and for the first required key, in required's order, that some
// row lacks; the error names the first such row, in fed order, by its
// `number`.
func Decode[T any](r io.Reader, required ...string) (rows []T, fed bool, err error) {
	dec := json.NewDecoder(r)
	var raw []json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("parsing issue JSON from stdin: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false, errors.New("parsing issue JSON from stdin: input continues after the issue array")
	}
	keys := make([]map[string]json.RawMessage, len(raw))
	rows = make([]T, len(raw))
	for i, msg := range raw {
		if err := json.Unmarshal(msg, &keys[i]); err != nil {
			return nil, false, fmt.Errorf("parsing issue JSON from stdin: row %d: %w", i+1, err)
		}
		if err := json.Unmarshal(msg, &rows[i]); err != nil {
			return nil, false, fmt.Errorf("parsing issue JSON from stdin: row %d: %w", i+1, err)
		}
	}
	for _, field := range required {
		if err := missing(keys, field); err != nil {
			return nil, false, err
		}
	}
	return rows, true, nil
}

// missing returns an error naming the first row, in fed order, whose keys lack
// field, or nil when every row carries it. It words a feed where no row has
// the key apart from one where only some do: the first is a reshape that never
// asked for the field, the second a join or merge that lost it for part of the
// list.
func missing(keys []map[string]json.RawMessage, field string) error {
	count := 0
	first := 0
	for _, row := range keys {
		if _, ok := row[field]; ok {
			continue
		}
		if count == 0 {
			first = number(row)
		}
		count++
	}
	if count == 0 {
		return nil
	}
	if count == len(keys) {
		return fmt.Errorf("no row of the fed issue list carries a %q field (first: #%d)"+
			" — reshape the input per docs/ROUTINES.md's \"Survey input\"", field, first)
	}
	return fmt.Errorf("issue #%d is the first of %d of %d fed rows carrying no %q field"+
		" — reshape the input per docs/ROUTINES.md's \"Survey input\"", first, count, len(keys), field)
}

// number is a row's `number`, or 0 when the row carries none that decodes as
// an integer: it only names the row in an error.
func number(row map[string]json.RawMessage) int {
	var n int
	if err := json.Unmarshal(row["number"], &n); err != nil {
		return 0
	}
	return n
}
