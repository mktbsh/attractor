package evidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxJSONDepth  = 64
	maxJSONTokens = 128 * 1024
)

// The v1 canonical payload format is compact UTF-8 with object keys sorted
// by their UTF-8 strings, Go JSON string escaping, and exact decimal numbers.
// Unlike RFC 8785 it does not round numbers through binary64. Array order is
// significant. Duplicate decoded keys, invalid UTF-8 and lone UTF-16 surrogates
// are errors, not inputs to a lossy repair step.
func canonicalPayload(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) > maxNodeBytes || !utf8.Valid(raw) || !json.Valid(raw) || !pairedSurrogates(raw) {
		return nil, errors.New("invalid or oversized JSON")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	left := maxJSONTokens
	var value func(int) (any, error)
	value = func(depth int) (any, error) {
		if depth > maxJSONDepth {
			return nil, errors.New("JSON too deep")
		}
		left--
		if left < 0 {
			return nil, errors.New("too many JSON tokens")
		}
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch x := t.(type) {
		case json.Delim:
			switch x {
			case '{':
				m := map[string]any{}
				for d.More() {
					key, err := d.Token()
					if err != nil {
						return nil, err
					}
					k, ok := key.(string)
					if !ok {
						return nil, errors.New("non-string object key")
					}
					if _, found := m[k]; found {
						return nil, errors.New("duplicate JSON key")
					}
					v, err := value(depth + 1)
					if err != nil {
						return nil, err
					}
					m[k] = v
				}
				_, err = d.Token()
				return m, err
			case '[':
				a := []any{}
				for d.More() {
					v, err := value(depth + 1)
					if err != nil {
						return nil, err
					}
					a = append(a, v)
				}
				_, err = d.Token()
				return a, err
			default:
				return nil, errors.New("unexpected JSON delimiter")
			}
		case json.Number:
			return decimal(string(x))
		default:
			return x, nil
		}
	}
	v, err := value(1)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// json.Valid already checked syntax. Every backslash is in a string; skip
// escaped backslashes so a literal "\\ud800" is not mistaken for a surrogate.
func pairedSurrogates(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		i++
		if b[i] != 'u' {
			continue
		}
		w, _ := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
		i += 4
		switch {
		case w >= 0xdc00 && w <= 0xdfff:
			return false
		case w >= 0xd800 && w <= 0xdbff:
			if len(b)-i-1 < 6 || b[i+1] != '\\' || b[i+2] != 'u' {
				return false
			}
			lo, err := strconv.ParseUint(string(b[i+3:i+7]), 16, 16)
			if err != nil || lo < 0xdc00 || lo > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

// decimal strips insignificant zeroes without changing precision. Conventional
// fixed point is used for adjusted exponents in [-6,20], scientific otherwise.
// Limit input exponents before arithmetic; never allocate based on one.
func decimal(s string) (json.Number, error) {
	sign := ""
	if s[0] == '-' {
		sign = "-"
		s = s[1:]
	}
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		n, err := strconv.ParseInt(s[i+1:], 10, 32)
		if err != nil || n < -1000000 || n > 1000000 {
			return "", errors.New("JSON exponent out of range")
		}
		exp = int(n)
		s = s[:i]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		exp -= len(s) - i - 1
		s = s[:i] + s[i+1:]
	}
	s = strings.TrimLeft(s, "0")
	if len(s) == 0 {
		return "0", nil
	}
	end := len(strings.TrimRight(s, "0"))
	exp += len(s) - end
	s = s[:end]
	adj := exp + len(s) - 1
	if adj < -1000000 || adj > 1000000 {
		return "", errors.New("normalized JSON exponent out of range")
	}
	var out string
	switch {
	case adj >= 21 || adj < -6:
		out = s[:1]
		if len(s) > 1 {
			out += "." + s[1:]
		}
		out += "e" + strconv.Itoa(adj)
	case exp >= 0:
		out = s + strings.Repeat("0", exp)
	case adj < 0:
		out = "0." + strings.Repeat("0", -adj-1) + s
	default:
		out = s[:adj+1] + "." + s[adj+1:]
	}
	return json.Number(sign + out), nil
}

// ValidateJSON is the v1 input-validation extension for callers that must reject
// ambiguous source documents before decoding them into typed contracts. It
// applies the same strict, bounded JSON rules as a node payload; the input
// need not already be in canonical form. It does not validate contract fields.
func ValidateJSON(raw []byte) error {
	_, err := canonicalPayload(raw)
	return err
}
