// Package calibration evaluates a positive and negative Go test control.
// It never invokes a process and does not authenticate the reporting operator.
package calibration

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/mktbsh/attractor/internal/evidence"
)

var hex64 = regexp.MustCompile(`^[a-f0-9]{64}$`)
var pkgID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~/+-]{0,199}$`)
var failureID = regexp.MustCompile(`^ATTRACTOR_NEGATIVE:[a-zA-Z0-9][a-zA-Z0-9._-]{0,95}$`)
var failureLine = regexp.MustCompile(`^.+\.go:[1-9][0-9]*: (ATTRACTOR_NEGATIVE:[a-zA-Z0-9][a-zA-Z0-9._-]{0,95})$`)
var testID = regexp.MustCompile(`^Test[A-Z0-9_][A-Za-z0-9_]{0,120}$`)

type Contract struct {
	Schema                 int    `json:"schema"`
	Plan                   string `json:"benchmark_plan"`
	CalibrationEnvironment string `json:"environment_sha256"`
	Task                   string `json:"task"`
	Checker                string `json:"checker_sha256"`
	Positive               string `json:"positive_source_sha256"`
	Negative               string `json:"negative_source_sha256"`
	Package                string `json:"package"`
	Test                   string `json:"test"`
	NegativeSignal         string `json:"negative_signal"`
}

func (c Contract) Validate() error {
	if c.Schema != 1 || !hex64.MatchString(c.Plan) || !hex64.MatchString(c.CalibrationEnvironment) || !hex64.MatchString(c.Checker) || !hex64.MatchString(c.Positive) || !hex64.MatchString(c.Negative) || c.Positive == c.Negative || !pkgID.MatchString(c.Task) || !pkgID.MatchString(c.Package) || !testID.MatchString(c.Test) {
		return errors.New("invalid calibration identity, reference hashes or single test/package")
	}
	if !failureID.MatchString(c.NegativeSignal) {
		return errors.New("invalid negative failure signal")
	}
	return nil
}

type Binding struct {
	Contract    string `json:"contract"`
	Environment string `json:"environment_sha256"`
	Checker     string `json:"checker_sha256"`
	Source      string `json:"source_sha256"`
	Exit        int    `json:"exit"`
}
type Control struct {
	Role     string `json:"role"`
	Source   string `json:"source_sha256"`
	Trace    string `json:"go_test_json_sha256"`
	Exit     int    `json:"exit"`
	Verified bool   `json:"verified"`
	Reason   string `json:"reason"`
}
type event struct {
	Action     string
	Package    string
	Test       string
	Output     string
	OutputType string
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func testStream(b []byte, c Contract, positive bool) (bool, string) {
	scan := bufio.NewScanner(bytes.NewReader(b))
	scan.Buffer(make([]byte, 1024), 1<<20)
	var start, run, end, last, signal, boolFail bool
	required := "fail"
	if positive {
		required = "pass"
	}
	for scan.Scan() {
		line := scan.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if evidence.ValidateJSON(line) != nil {
			return false, "invalid-go-test-stream"
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(line, &fields) != nil {
			return false, "invalid-go-test-stream"
		}
		// Native Go event names use exact case. Reject aliases rather than letting
		// encoding/json merge Action/action and silently change the interpretation.
		for k := range fields {
			for _, n := range []string{"Action", "Package", "Test", "Output", "OutputType"} {
				if k != n && strings.EqualFold(k, n) {
					return false, "invalid-go-test-stream"
				}
			}
		}
		var e event
		if json.Unmarshal(line, &e) != nil || e.Action == "" {
			return false, "invalid-go-test-stream"
		}
		if e.Package == "" {
			return false, "missing-package"
		}
		if e.Package != c.Package || last {
			return false, "unexpected-package-or-trailing-events"
		}
		switch {
		case e.Test == "":
			switch e.Action {
			case "start":
				if start {
					return false, "duplicate-package-start"
				}
				start = true
			case "output":
				if !start {
					return false, "missing-start"
				}
			case "pass", "fail":
				if !start || !end || e.Action != required {
					return false, "package-verdict"
				}
				last = true
			default:
				return false, "unsupported-package-action"
			}
		case e.Test == c.Test:
			if !start {
				return false, "missing-package-start"
			}
			switch e.Action {
			case "run":
				if run || end {
					return false, "duplicate-test-run"
				}
				run = true
			case "output":
				if !run || end {
					return false, "output-outside-test"
				}
				line := strings.TrimSpace(e.Output)
				m := failureLine.FindStringSubmatch(line)
				matches := len(m) == 2 && m[1] == c.NegativeSignal
				if positive && (matches || line == c.NegativeSignal) {
					return false, "negative-marker-present-in-positive"
				}
				if e.OutputType == "error" && matches {
					signal = true
				}
			case required:
				if !run || end {
					return false, "test-verdict"
				}
				end = true
			default:
				return false, "test-verdict"
			}
		default:
			// This gate is intentionally only for a single selected controller-owned
			// test (-run '^TestName$') with no subtests and one package.
			boolFail = true
		}
	}
	if scan.Err() != nil || boolFail || !start || !run || !end || !last {
		return false, "missing-required-test-events"
	}
	if !positive && !signal {
		return false, "missing-expected-negative-signal"
	}
	return true, "matched-test-body-and-verdict"
}
func Assess(c Contract, id string, b Binding, role string, raw []byte) (Control, error) {
	if e := c.Validate(); e != nil {
		return Control{}, e
	}
	if !hex64.MatchString(id) || b.Contract != id || b.Environment != c.CalibrationEnvironment || b.Checker != c.Checker || role != "positive" && role != "negative" || b.Exit < 0 || b.Exit > 255 {
		return Control{}, errors.New("mismatched calibration contract, checker, environment or status")
	}
	positive := role == "positive"
	expected := c.Negative
	if positive {
		expected = c.Positive
	}
	if b.Source != expected {
		return Control{}, errors.New("mismatched control source")
	}
	v := Control{Role: role, Source: b.Source, Exit: b.Exit, Trace: sum(raw), Reason: "unexpected-process-exit"}
	if !utf8.Valid(raw) {
		return v, errors.New("control log must be UTF-8")
	}
	if positive && b.Exit != 0 || !positive && b.Exit != 1 {
		return v, nil
	}
	v.Verified, v.Reason = testStream(raw, c, positive)
	return v, nil
}
