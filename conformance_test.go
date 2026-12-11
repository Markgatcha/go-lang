package golang_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// TestConformance runs the vendored upstream OpenUI 1.0 conformance
// fixtures (testdata/conformance/1.0, MIT, from thesysdev/openui
// spec/fixtures) at level 1 (program cases): batch parse, streaming
// chunks, editing merges, and validation rules. Level 2 interaction
// cases (interactions.json) are counted and skipped.
func TestConformance(t *testing.T) {
	root := "testdata/conformance/1.0"
	libData, err := os.ReadFile(filepath.Join(root, "library.json"))
	if err != nil {
		t.Fatal(err)
	}
	lib, err := golang.LoadLibrary(libData)
	if err != nil {
		t.Fatal(err)
	}
	opts := []golang.Option{
		golang.WithFunctions(map[string]golang.Function{
			"Upper": func(args *golang.Object) any {
				v, _ := args.Get("text")
				s, _ := v.(string)
				return strings.ToUpper(s)
			},
		}),
	}
	areas, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	passed, failed, level2 := 0, 0, 0
	for _, area := range areas {
		if !area.IsDir() {
			continue
		}
		cases, err := os.ReadDir(filepath.Join(root, area.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if !c.IsDir() {
				continue
			}
			dir := filepath.Join(root, area.Name(), c.Name())
			name := area.Name() + "/" + c.Name()
			if _, err := os.Stat(filepath.Join(dir, "interactions.json")); err == nil {
				level2++
			}
			if _, err := os.Stat(filepath.Join(dir, "validation.json")); err == nil {
				if runValidationCases(t, dir, lib, opts, name) {
					passed++
				} else {
					failed++
				}
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, "expected.json")); err != nil {
				continue
			}
			ok := runProgramCase(t, dir, lib, opts, name)
			if ok {
				passed++
			} else {
				failed++
			}
		}
	}
	t.Logf("conformance level1: %d passed, %d failed, %d cases also have level2 interactions (skipped)", passed, failed, level2)
	if failed > 0 {
		t.Errorf("conformance: %d case(s) failing (see subtests)", failed)
	}
}

func runProgramCase(t *testing.T, dir string, lib *golang.Library, opts []golang.Option, name string) bool {
	t.Helper()
	expData, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if err := json.Unmarshal(expData, &expected); err != nil {
		t.Fatal(err)
	}
	ok := true
	check := func(label string, result *golang.Result) {
		if detail := compareExpected(t, expected, result); detail != "" {
			t.Errorf("%s (%s): %s", name, label, detail)
			ok = false
		}
	}
	if chunksData, err := os.ReadFile(filepath.Join(dir, "chunks.json")); err == nil {
		var chunks []string
		if err := json.Unmarshal(chunksData, &chunks); err != nil {
			t.Fatal(err)
		}
		p := golang.NewParser(lib, opts...)
		var result *golang.Result
		for _, chunk := range chunks {
			result = p.Feed(chunk)
		}
		result = p.Finish()
		check("streamed", result)
		check("batch", golang.Parse(strings.Join(chunks, ""), lib, opts...))
		return ok
	}
	if patchData, err := os.ReadFile(filepath.Join(dir, "patch.oui")); err == nil {
		baseData, err := os.ReadFile(filepath.Join(dir, "input.oui"))
		if err != nil {
			t.Fatal(err)
		}
		merged := golang.MergeStatements(string(baseData), string(patchData))
		if expStmts, present := expected["statements"]; present {
			want, _ := expStmts.([]any)
			got := statementNames(merged)
			if !reflect.DeepEqual(normalizeJSON(want), normalizeJSON(got)) {
				t.Errorf("%s (editing): statements = %v, want %v", name, got, want)
				ok = false
			}
		}
		check("merged", golang.Parse(merged, lib, opts...))
		return ok
	}
	inputData, err := os.ReadFile(filepath.Join(dir, "input.oui"))
	if err != nil {
		t.Fatal(err)
	}
	check("batch", golang.Parse(string(inputData), lib, opts...))
	return ok
}

func compareExpected(t *testing.T, expected map[string]any, result *golang.Result) string {
	t.Helper()
	if result == nil {
		return "nil result"
	}
	jb, err := result.JSON()
	if err != nil {
		return "result JSON: " + err.Error()
	}
	var actual map[string]any
	if err := json.Unmarshal(jb, &actual); err != nil {
		return "decode result JSON: " + err.Error()
	}
	var diffs []string
	if !reflect.DeepEqual(normalizeJSON(expected["root"]), normalizeJSON(actual["root"])) {
		diffs = append(diffs, "root mismatch: want "+truncStr(sprintAny(expected["root"]), 220)+" got "+truncStr(sprintAny(actual["root"]), 220))
	}
	if expErrs, _ := expected["errors"].([]any); !errorsMatch(expErrs, result.Errors) {
		diffs = append(diffs, fmtErrors(expErrs, result.Errors))
	}
	if expObjs, present := expected["errorObjects"]; present {
		expList, _ := expObjs.([]any)
		if !errorsMatch(expList, result.Errors) {
			diffs = append(diffs, "errorObjects mismatch: "+fmtErrors(expList, result.Errors))
		}
	}
	if !stringSetsEqual(expected["unresolved"], result.Unresolved) {
		diffs = append(diffs, "unresolved mismatch")
	}
	if !stringSetsEqual(expected["orphans"], result.Orphans) {
		diffs = append(diffs, "orphans mismatch")
	}
	if expInc, _ := expected["incomplete"].(bool); expInc != result.Incomplete {
		diffs = append(diffs, "incomplete mismatch")
	}
	if expState, present := expected["state"]; present {
		if !reflect.DeepEqual(normalizeJSON(expState), normalizeJSON(actual["state"])) {
			diffs = append(diffs, "state mismatch: want "+sprintAny(expState)+" got "+sprintAny(actual["state"]))
		}
	}
	return strings.Join(diffs, "; ")
}

func errorsMatch(expected []any, actual []golang.Error) bool {
	if len(expected) != len(actual) {
		return false
	}
	used := make([]bool, len(actual))
	for _, expAny := range expected {
		exp, _ := expAny.(map[string]any)
		found := false
		for i, a := range actual {
			if used[i] {
				continue
			}
			fields := map[string]string{
				"code": a.Code, "statementId": a.Statement, "component": a.Component,
				"path": a.Path, "source": a.Source,
			}
			match := true
			for k, wantAny := range exp {
				want, _ := wantAny.(string)
				if got, ok := fields[k]; !ok || got != want {
					match = false
					break
				}
			}
			if match {
				used[i] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func fmtErrors(expected []any, actual []golang.Error) string {
	var parts []string
	for _, e := range actual {
		parts = append(parts, e.Code+"@"+e.Statement)
	}
	return "errors mismatch: expected " + sprintAny(expected) + " actual [" + strings.Join(parts, " ") + "]"
}

func sprintAny(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func stringSetsEqual(expected any, actual []string) bool {
	expList, _ := expected.([]any)
	exp := make([]string, 0, len(expList))
	for _, v := range expList {
		if s, ok := v.(string); ok {
			exp = append(exp, s)
		}
	}
	got := append([]string(nil), actual...)
	sort.Strings(exp)
	sort.Strings(got)
	if len(exp) != len(got) {
		return false
	}
	for i := range exp {
		if exp[i] != got[i] {
			return false
		}
	}
	return true
}

func normalizeJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return v
	}
	return out
}

func statementNames(text string) []any {
	var names []any
	for _, line := range strings.Split(text, "\n") {
		if line == "" || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		eq := strings.Index(line, " = ")
		if eq <= 0 {
			continue
		}
		name := line[:eq]
		ok := true
		for i, r := range name {
			isLetter := r == '_' || r == '$' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
			isDigit := r >= '0' && r <= '9'
			if i == 0 {
				if !isLetter {
					ok = false
				}
			} else if !isLetter && !isDigit {
				ok = false
			}
		}
		if ok {
			names = append(names, name)
		}
	}
	return names
}

func runValidationCases(t *testing.T, dir string, lib *golang.Library, opts []golang.Option, name string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "validation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	cases, _ := doc["cases"].([]any)
	ok := true
	for i, caseAny := range cases {
		c, _ := caseAny.(map[string]any)
		rules := c["rules"]
		value := c["value"]
		wantValid, _ := c["valid"].(bool)
		rulesMap, _ := rules.(map[string]any)
		valid := golang.ValidateValue(rulesMap, value)
		if valid != wantValid {
			t.Errorf("%s case %d: valid=%v , want %v", name, i, valid, wantValid)
			ok = false
		}
	}
	return ok
}

func langLiteral(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, langLiteral(item))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			key := k
			if !isIdentText(k) {
				key = strconv.Quote(k)
			}
			parts = append(parts, key+": "+langLiteral(t[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return strconv.Quote("null")
	}
}

func isIdentText(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := c == '_' || c == '$' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func truncStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
