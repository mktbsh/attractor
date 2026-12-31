package capsule

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mktbsh/attractor/internal/evidence"
	"path/filepath"
	"regexp"
	"strings"
)

const Schema = 1

var hexRE = regexp.MustCompile("^[0-9a-f]{64}$")
var oidRE = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")

type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}
type Limits struct {
	WallSeconds       int   `json:"wall_seconds"`
	OutputBytes       int   `json:"output_bytes"`
	CPUSeconds        int   `json:"cpu_seconds"`
	AddressSpaceBytes int64 `json:"address_space_bytes"`
	FileBytes         int64 `json:"file_bytes"`
	OpenFiles         int   `json:"open_files"`
}
type Capsule struct {
	Schema        int      `json:"schema"`
	Task          string   `json:"task"`
	Commit        string   `json:"commit"`
	Mode          string   `json:"mode"`
	ProgramSHA256 string   `json:"program_sha256"`
	RuntimeSHA256 string   `json:"runtime_sha256"`
	RuntimeArgv   []string `json:"runtime_argv"`
	Dependencies  []File   `json:"dependencies"`
	Capabilities  []string `json:"capabilities"`
	Limits        Limits   `json:"limits"`
}
type Grant struct {
	Capsule      evidence.Digest `json:"capsule"`
	Operator     string          `json:"operator"`
	Capabilities []string        `json:"capabilities"`
	Approved     bool            `json:"approved"`
}
type Runtime struct {
	Program, Runtime, DependencyDir string
	Allow                           bool
}
type Receipt struct {
	Capsule      evidence.Digest `json:"capsule"`
	Grant        evidence.Digest `json:"grant"`
	Commit       string          `json:"commit"`
	Tree         string          `json:"tree"`
	Status       string          `json:"status"`
	Reason       string          `json:"reason,omitempty"`
	Mode         string          `json:"mode"`
	Isolation    string          `json:"isolation"`
	Started      string          `json:"started_at"`
	Finished     string          `json:"finished_at"`
	OutputSHA256 string          `json:"output_sha256,omitempty"`
	OutputBytes  int             `json:"output_bytes"`
	ExitCode     int             `json:"exit_code"`
	RunNonce     string          `json:"run_nonce"`
}

func (c Capsule) Validate() error {
	if c.Schema != Schema || strings.TrimSpace(c.Task) == "" || len(c.Task) > 4096 || !oidRE.MatchString(c.Commit) || !hexRE.MatchString(c.ProgramSHA256) || !hexRE.MatchString(c.RuntimeSHA256) {
		return errors.New("invalid capsule identity")
	}
	// The runtime is a pinned external interpreter or launcher. This first slice
	// permits trusted local native execution only: untrusted modes fail closed.
	if c.Mode != "trusted-local" && c.Mode != "untrusted" {
		return errors.New("invalid execution mode")
	}
	if len(c.RuntimeArgv) > 16 {
		return errors.New("runtime argv exceeds bound")
	}
	for _, a := range c.RuntimeArgv {
		if len(a) > 256 || strings.ContainsRune(a, 0) {
			return errors.New("invalid runtime argv")
		}
	}
	if len(c.Dependencies) > 32 {
		return errors.New("too many dependencies")
	}
	seen := map[string]bool{}
	for _, d := range c.Dependencies {
		if d.Path == "" || len(d.Path) > 128 || filepath.Base(d.Path) != d.Path || d.Path == "." || d.Path == ".." || strings.ContainsAny(d.Path, "\\/\x00\r\n") || !hexRE.MatchString(d.SHA256) || seen[d.Path] {
			return errors.New("invalid dependency identity")
		}
		seen[d.Path] = true
	}
	if len(c.Capabilities) != 3 || c.Capabilities[0] != "trusted-native" || c.Capabilities[1] != "snapshot-read" || c.Capabilities[2] != "scratch-write" {
		return errors.New("requires exact ordered capabilities trusted-native, snapshot-read, scratch-write")
	}
	l := c.Limits
	if l.WallSeconds < 1 || l.WallSeconds > 60 || l.OutputBytes < 1 || l.OutputBytes > 1<<20 || l.CPUSeconds < 1 || l.CPUSeconds > 60 || l.AddressSpaceBytes < 16<<20 || l.AddressSpaceBytes > 8<<30 || l.FileBytes < 1 || l.FileBytes > 256<<20 || l.OpenFiles < 8 || l.OpenFiles > 256 {
		return errors.New("invalid bounded resources")
	}
	return nil
}
func put(s evidence.Store, kind string, parents []evidence.Digest, v any) (evidence.Digest, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return s.Put(evidence.Node{Schema: Schema, Kind: kind, Parents: parents, Payload: b})
}
func get(s evidence.Store, id evidence.Digest, kind string, v any) (evidence.Node, error) {
	n, e := s.Get(id)
	if e != nil {
		return n, e
	}
	if n.Kind != kind || n.Schema != Schema {
		return n, fmt.Errorf("expected %s evidence", kind)
	}
	if e = decode(n.Payload, v); e != nil {
		return n, e
	}
	return n, nil
}
func Seal(s evidence.Store, c Capsule) (evidence.Digest, error) {
	if e := c.Validate(); e != nil {
		return "", e
	}
	return put(s, "capsule", nil, c)
}
