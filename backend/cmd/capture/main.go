// Command capture reads every case in backend/domain/testdata/cases.json with
// this build's own engine and writes what it made of each one as JSON.
//
// It is one half of scripts/capture_fixtures.sh. The other half runs the same
// cases through python3 and sqlite3, and the script writes down only what the
// engines agreed on. Nothing here decides anything: it reads and it prints.
//
// It is a development tool, not part of the product. The shipped binary is
// backend/cmd/server, and nothing in the app calls this.
package main

import (
	"encoding/json"
	"log/slog"
	"os"

	"github.com/Sreenivas-Sadhu-Prabhakara/crossread/backend/domain"
)

const casesPath = "backend/domain/testdata/cases.json"

type caseFile struct {
	Value    map[string][]string `json:"value"`
	Equality [][2]string         `json:"equality"`
	Order    []string            `json:"order"`
}

type valueReading struct {
	In     string `json:"in"`
	Out    string `json:"out"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

type equality struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Same bool   `json:"same"`
}

type output struct {
	Value    map[string][]valueReading `json:"value"`
	Identity map[string][]equality     `json:"identity"`
	Order    map[string][]string       `json:"order"`
}

func main() {
	os.Exit(run())
}

func run() int {
	raw, err := os.ReadFile(casesPath)
	if err != nil {
		slog.Error("read cases", "path", casesPath, "err", err)
		return 1
	}
	var cases caseFile
	if err := json.Unmarshal(raw, &cases); err != nil {
		slog.Error("parse cases", "path", casesPath, "err", err)
		return 1
	}

	out := output{
		Value:    map[string][]valueReading{},
		Identity: map[string][]equality{},
		Order:    map[string][]string{},
	}

	for regime, inputs := range cases.Value {
		readings := make([]valueReading, 0, len(inputs))
		for _, in := range inputs {
			r := domain.ReadCell(domain.ValueRegime(regime), in)
			readings = append(readings, valueReading{In: in, Out: r.Canonical, OK: r.Ok, Reason: r.Reason})
		}
		out.Value[regime] = readings
	}

	for _, rule := range []domain.IdentityRegime{domain.IdentityExact, domain.IdentityASCIIFold} {
		pairs := make([]equality, 0, len(cases.Equality))
		for _, p := range cases.Equality {
			ia, okA := domain.Identity(rule, domain.ReadCell(domain.ValueText, p[0]))
			ib, okB := domain.Identity(rule, domain.ReadCell(domain.ValueText, p[1]))
			pairs = append(pairs, equality{A: p[0], B: p[1], Same: okA && okB && ia == ib})
		}
		out.Identity[string(rule)] = pairs
	}

	for _, rule := range []domain.OrderRegime{domain.OrderBytes, domain.OrderASCIIFold} {
		out.Order[string(rule)] = domain.SortKeysUnder(rule, cases.Order)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		slog.Error("write", "err", err)
		return 1
	}
	return 0
}
