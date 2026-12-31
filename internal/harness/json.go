package harness

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

// encoding/json otherwise keeps the last duplicate and folds input member names.
// At least reject duplicate JSON members everywhere, including embedded expectations.
func unambiguous(b []byte) error {
	if !utf8.Valid(b) {
		return errors.New("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e := scanValue(d, 0); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}
func scanValue(d *json.Decoder, depth int) error {
	if depth > 256 {
		return errors.New("JSON nesting exceeds 256")
	}
	token, e := d.Token()
	if e != nil {
		return e
	}
	switch token {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			t, e := d.Token()
			if e != nil {
				return e
			}
			s, ok := t.(string)
			if !ok {
				return errors.New("non-string key")
			}
			if seen[s] {
				return fmt.Errorf("duplicate JSON member %q", s)
			}
			seen[s] = true
			if e = scanValue(d, depth+1); e != nil {
				return e
			}
		}
		_, e = d.Token()
		return e
	case json.Delim('['):
		for d.More() {
			if e = scanValue(d, depth+1); e != nil {
				return e
			}
		}
		_, e = d.Token()
		return e
	}
	return nil
}
