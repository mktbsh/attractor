// Package harness evaluates immutable candidate trees against one shared contract.
package harness

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
)

const Schema = 1
const limit = 1 << 20

var idRE = regexp.MustCompile("^[a-z][a-z0-9-]{0,62}$")
var oidRE = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")

type Check struct {
	ID      string          `json:"id"`
	Path    string          `json:"path"`
	Pointer string          `json:"pointer"`
	Equals  json.RawMessage `json:"equals"`
}
type Concept struct {
	ID            string `json:"id"`
	Version       int    `json:"version"`
	Definition    string `json:"definition"`
	Check         string `json:"check"`
	MinStrategies int    `json:"min_strategies"`
	Refutation    string `json:"refutation"`
}
type Candidate struct {
	Strategy     string        `json:"strategy"`
	Commit       string        `json:"commit"`
	Intervention *Intervention `json:"intervention,omitempty"`
}
type Intervention struct {
	Control    string `json:"control"`
	Path       string `json:"path"`
	Hypothesis string `json:"hypothesis"`
}
type Manifest struct {
	External   *External   `json:"external,omitempty"`
	Schema     int         `json:"schema"`
	Task       string      `json:"task"`
	Base       string      `json:"base"`
	Checks     []Check     `json:"checks"`
	Concepts   []Concept   `json:"concepts"`
	Candidates []Candidate `json:"candidates"`
}

func digest(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func readLimited(r io.Reader) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, limit+1))
	if len(b) > limit {
		return nil, errors.New("input exceeds 1 MiB")
	}
	return b, e
}
func Load(name string, v any) ([]byte, error) {
	f, e := os.Open(name)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := readLimited(f)
	if e != nil {
		return nil, e
	}
	return b, decode(b, v)
}
func decode(b []byte, v any) error {
	if err := unambiguous(b); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	d.UseNumber()
	if e := d.Decode(v); e != nil {
		return e
	}
	var tail any
	if e := d.Decode(&tail); e != io.EOF {
		return errors.New("expected exactly one JSON value")
	}
	return nil
}
func validPath(p string) bool {
	return p != "" && p != "." && len(p) <= 512 && !strings.ContainsAny(p, "\\:\x00\r\n") && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "../") && p != ".." && path.Clean(p) == p && !strings.Contains("/"+strings.ToLower(p)+"/", "/.git/")
}
func unique(m map[string]bool, id string) bool {
	if !idRE.MatchString(id) || m[id] {
		return false
	}
	m[id] = true
	return true
}

// An explicit no-result binding is distinct from a missing slot and never votes.
func noResult(v string) bool {
	switch v {
	case "unavailable:no-commit", "unavailable:timeout", "unavailable:worker-error":
		return true
	}
	return false
}
func (m Manifest) Validate() error {
	if m.External != nil {
		if e := m.External.Validate(); e != nil {
			return e
		}
	}
	if m.Schema != Schema || strings.TrimSpace(m.Task) == "" || !oidRE.MatchString(m.Base) {
		return errors.New("expected schema 1, task and full base SHA")
	}
	if len(m.Checks) == 0 || len(m.Checks) > 64 || len(m.Concepts) == 0 || len(m.Concepts) > 64 || len(m.Candidates) == 0 || len(m.Candidates) > 32 {
		return errors.New("need 1..64 checks/concepts and 1..32 candidates")
	}
	checks := map[string]bool{}
	for _, c := range m.Checks {
		if !unique(checks, c.ID) || !validPath(c.Path) || !validPointer(c.Pointer) || !json.Valid(c.Equals) || unambiguous(c.Equals) != nil {
			return fmt.Errorf("invalid check %q", c.ID)
		}
	}
	concepts := map[string]bool{}
	for _, c := range m.Concepts {
		if !unique(concepts, c.ID) || c.Version < 1 || !checks[c.Check] || c.MinStrategies < 2 || c.MinStrategies > 32 || strings.TrimSpace(c.Definition) == "" || strings.TrimSpace(c.Refutation) == "" {
			return fmt.Errorf("invalid concept %q", c.ID)
		}
	}
	ids, commits := map[string]bool{}, map[string]bool{}
	for _, c := range m.Candidates {
		if !unique(ids, c.Strategy) || (!noResult(c.Commit) && (!oidRE.MatchString(c.Commit) || commits[c.Commit])) {
			return fmt.Errorf("duplicate/invalid candidate %q", c.Strategy)
		}
		commits[c.Commit] = true
		if i := c.Intervention; i != nil && (!validPath(i.Path) || strings.TrimSpace(i.Hypothesis) == "" || !idRE.MatchString(i.Control)) {
			return fmt.Errorf("invalid intervention %q", c.Strategy)
		}
	}
	for _, c := range m.Candidates {
		if i := c.Intervention; i != nil {
			if !ids[i.Control] || i.Control == c.Strategy {
				return fmt.Errorf("invalid control %q", i.Control)
			}
			for _, x := range m.Candidates {
				if x.Strategy == i.Control && x.Intervention != nil {
					return errors.New("nested interventions unsupported")
				}
			}
		}
	}
	return nil
}
func validPointer(p string) bool {
	if p != "" && !strings.HasPrefix(p, "/") {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] == '~' {
			i++
			if i >= len(p) || (p[i] != '0' && p[i] != '1') {
				return false
			}
		}
	}
	return true
}
