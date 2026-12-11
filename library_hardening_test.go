package golang_test

// Adversarial hardening tests for LoadLibrary / ToSpec / Extend / Prompt.
//
// Philosophy: LoadLibrary must never panic on adversarial input, must
// reject structurally invalid documents with an error (not a half-built
// library), and any library it returns must survive Prompt(), ToSpec()
// and a ToSpec round trip. Hand-built zero-value libraries get the same
// no-panic treatment where reasonable. Every case runs under a recover
// guard so one panicking case reports its name instead of hiding the rest.

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

// hardeningSchema is a small but complete schema fragment: three
// components (one with a bindable prop via the top-level signature), one
// custom function and one action.
const hardeningSchema = `{"properties":{"Stack":{},"Text":{},"Input":{}},"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array","items":{"anyOf":[{"$ref":"#/$defs/Stack"},{"$ref":"#/$defs/Text"}]}},"direction":{"type":"string","enum":["column","row"]}},"required":["children"]},"Text":{"type":"object","properties":{"text":{"type":"string"},"variant":{"type":"string","enum":["body","heading"]}},"required":["text"]},"Input":{"type":"object","properties":{"value":{"type":"string"},"name":{"type":"string"}},"required":["name"]}},"functions":{"Shout":{"description":"shout it","params":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]},"returns":{"type":"string"}}},"actions":{"Ping":{"params":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}}}}`

const hardeningValidSpec = `{"id":"hardening","version":"1.0.0","root":"Stack","schema":` + hardeningSchema + `,"components":{"Text":{"description":"text desc","signature":"Text(text*)"},"Input":{"description":"input desc","signature":"Input(value?: $binding<string>, name*)"}},"functions":{"Shout":{"signature":"Shout(text*)","description":"shout it"}},"actions":{"Ping":{"signature":"Ping(id*)"}},"componentGroups":[{"name":"Layout","components":["Stack"],"notes":["stack things"]},{"name":"Basics","components":["Text","Input"]}]}`

// hardeningRun runs one case as a subtest, converting any panic into a
// test failure naming the case.
func hardeningRun(t *testing.T, name string, fn func(t *testing.T)) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("hardening case %q panicked: %v", name, r)
			}
		}()
		fn(t)
	})
}

func hardeningLoad(t *testing.T, doc string) *golang.Library {
	t.Helper()
	lib, err := golang.LoadLibrary([]byte(doc))
	if err != nil {
		t.Fatalf("LoadLibrary: %v", err)
	}
	if lib == nil {
		t.Fatal("LoadLibrary returned nil library with nil error")
	}
	return lib
}

// hardeningUsable asserts the invariants every loaded library must meet:
// resolvable names/root, and Prompt/ToSpec/round-trip without panic or
// error, with names preserved across the round trip.
func hardeningUsable(t *testing.T, lib *golang.Library) {
	t.Helper()
	if lib == nil {
		t.Fatal("nil library")
	}
	names := lib.Names()
	if len(names) != len(lib.Components) {
		t.Errorf("len(Names())=%d, len(Components)=%d", len(names), len(lib.Components))
	}
	for _, n := range names {
		if lib.Component(n) == nil {
			t.Errorf("Component(%q) is nil on a loaded library", n)
		}
	}
	if lib.Root != "" && lib.Component(lib.Root) == nil {
		t.Errorf("Root %q is not a component", lib.Root)
	}
	_ = lib.Prompt()
	spec, err := lib.ToSpec()
	if err != nil {
		t.Fatalf("ToSpec: %v", err)
	}
	lib2, err := golang.LoadLibrary(spec)
	if err != nil {
		t.Fatalf("LoadLibrary(ToSpec(lib)): %v", err)
	}
	if !slices.Equal(lib.Names(), lib2.Names()) {
		t.Errorf("round-trip names differ: %v vs %v", lib.Names(), lib2.Names())
	}
}

func hardeningSpec(schema string) string {
	return `{"schema":` + schema + `}`
}

func hardeningTextDef(props string, required string) string {
	return fmt.Sprintf(`{"type":"object","properties":{%s},"required":%s}`, props, required)
}

// specWithTextProps builds a minimal library with one component "Text"
// whose $defs entry carries the given raw properties object body and
// required fragment (both raw JSON).
func specWithTextProps(propsBody, required string) string {
	schema := fmt.Sprintf(
		`{"properties":{"Text":{}},"$defs":{"Text":%s}}`,
		hardeningTextDef(propsBody, required))
	return hardeningSpec(schema)
}

func TestLibraryHardeningLoadMalformed(t *testing.T) {
	cases := []struct{ name, doc string }{
		{"empty", ``},
		{"whitespace-only", "  \n\t "},
		{"truncated-after-colon", `{"schema":`},
		{"truncated-mid-string", `{"schema":{"properties":{"Stack":{"type":"ob`},
		{"lone-open-brace", `{`},
		{"not-json", `hello`},
		{"top-level-array", `[]`},
		{"top-level-string", `"spec"`},
		{"top-level-number", `42`},
		{"top-level-bool", `true`},
		{"top-level-null", `null`},
		{"trailing-document", hardeningValidSpec + ` {}`},
		{"trailing-garbage", hardeningValidSpec + `xyz`},
		{"missing-schema", `{"id":"x","version":"1"}`},
		{"schema-null", `{"schema":null}`},
		{"schema-string", `{"schema":"x"}`},
		{"schema-array", `{"schema":[]}`},
		{"schema-number", `{"schema":42}`},
		{"schema-bool", `{"schema":true}`},
		{"schema-truncated-array", `{"schema":[`},
		{"invalid-escape", `{"schema":"\x"}`},
		{"bom-prefix", "\ufeff" + hardeningValidSpec},
		{"root-unknown", strings.Replace(hardeningValidSpec, `"root":"Stack"`, `"root":"Nope"`, 1)},
		{"root-unknown-empty-schema", `{"root":"Stack","schema":{}}`},
		{"duplicate-schema-last-null", `{"schema":` + hardeningSchema + `,"schema":null}`},
	}
	for _, c := range cases {
		c := c
		hardeningRun(t, c.name, func(t *testing.T) {
			lib, err := golang.LoadLibrary([]byte(c.doc))
			if err == nil {
				t.Errorf("LoadLibrary succeeded (lib=%v), want clean error", lib)
			}
			if lib != nil {
				t.Errorf("LoadLibrary returned non-nil library alongside error: %v", lib.Names())
			}
		})
	}

	hardeningRun(t, "must-load-library-panics-on-invalid", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("MustLoadLibrary(invalid) did not panic")
			}
		}()
		_ = golang.MustLoadLibrary([]byte("{"))
	})
}

func TestLibraryHardeningLoadLenient(t *testing.T) {
	cases := []struct {
		name  string
		doc   string
		check func(t *testing.T, lib *golang.Library)
	}{
		{
			"valid-base", hardeningValidSpec,
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"Stack", "Text", "Input"}) {
					t.Errorf("names=%v", lib.Names())
				}
				if lib.Root != "Stack" || lib.ID != "hardening" || lib.Version != "1.0.0" {
					t.Errorf("Root/ID/Version = %q/%q/%q", lib.Root, lib.ID, lib.Version)
				}
				text := lib.Component("Text")
				if p := text.Prop("text"); p == nil || !p.Required {
					t.Errorf("Text.text = %+v, want required prop", p)
				}
				if p := text.Prop("variant"); p == nil || p.Required {
					t.Errorf("Text.variant = %+v, want optional prop", p)
				}
				if text.Description != "text desc" {
					t.Errorf("Text.Description=%q", text.Description)
				}
				input := lib.Component("Input")
				if p := input.Prop("value"); p == nil || !p.Bindable {
					t.Errorf("Input.value = %+v, want bindable", p)
				}
				if p := input.Prop("name"); p == nil || !p.Required {
					t.Errorf("Input.name = %+v, want required", p)
				}
				shout := lib.Functions["Shout"]
				if shout == nil || shout.Signature != "Shout(text*)" || len(shout.Params) != 1 {
					t.Errorf("Functions[Shout]=%+v", shout)
				}
				if lib.Actions["Ping"] == nil || lib.Actions["Ping"].Signature != "Ping(id*)" {
					t.Errorf("Actions[Ping]=%+v", lib.Actions["Ping"])
				}
				if len(lib.Groups) != 2 || lib.Groups[0].Name != "Layout" {
					t.Errorf("Groups=%+v", lib.Groups)
				}
				if !strings.Contains(lib.Prompt(), "- Layout: Stack") {
					t.Errorf("Prompt missing group line")
				}
			},
		},
		{"unknown-top-level-fields",
			`{"bogus":1,"zzz":{"a":[1,{"b":2}]},"schema":` + hardeningSchema + `}`,
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Names()) != 3 {
					t.Errorf("names=%v", lib.Names())
				}
			}},
		{"unknown-schema-fields",
			hardeningSpec(strings.TrimSuffix(hardeningSchema, "}") + `,"extra":true,"more":[1,2,3]}`),
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Names()) != 3 {
					t.Errorf("names=%v", lib.Names())
				}
			}},
		{"wrong-typed-id-version",
			`{"id":7,"version":null,"schema":` + hardeningSchema + `}`,
			func(t *testing.T, lib *golang.Library) {
				if lib.ID != "" || lib.Version != "" {
					t.Errorf("ID/Version=%q/%q, want empty", lib.ID, lib.Version)
				}
			}},
		{"wrong-typed-root-number",
			`{"root":42,"schema":` + hardeningSchema + `}`,
			func(t *testing.T, lib *golang.Library) {
				if lib.Root != "" {
					t.Errorf("Root=%q, want empty", lib.Root)
				}
			}},
		{"root-empty-string",
			strings.Replace(hardeningValidSpec, `"root":"Stack"`, `"root":""`, 1),
			func(t *testing.T, lib *golang.Library) {
				if lib.Root != "" {
					t.Errorf("Root=%q", lib.Root)
				}
			}},
		{"properties-values-nonobject",
			hardeningSpec(`{"properties":{"Stack":null,"Text":42,"Input":"x"},"$defs":{` +
				`"Stack":{"type":"object","properties":{"children":{"type":"array"}}},"Text":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]},"Input":{"type":"object","properties":{"name":{"type":"string"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"Stack", "Text", "Input"}) {
					t.Errorf("names=%v", lib.Names())
				}
				if p := lib.Component("Text").Prop("text"); p == nil || !p.Required {
					t.Errorf("Text.text=%+v", p)
				}
			}},
		{"defs-missing",
			hardeningSpec(`{"properties":{"Stack":{},"Text":{}}}`),
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Components) != 2 || len(lib.Component("Stack").Props) != 0 {
					t.Errorf("components=%+v", lib.Components)
				}
			}},
		{"defs-null",
			hardeningSpec(`{"properties":{"Stack":{}},"$defs":null}`),
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"Stack"}) {
					t.Errorf("names=%v", lib.Names())
				}
			}},
		{"properties-null-defs-present",
			hardeningSpec(`{"properties":null,"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array"}}},"Address":{"type":"object","properties":{"city":{"type":"string"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				// Documented fallback: without a properties list every
				// $defs entry becomes a component, data types included.
				if !slices.Equal(lib.Names(), []string{"Stack", "Address"}) {
					t.Errorf("names=%v, want $defs keys", lib.Names())
				}
			}},
		{"properties-empty-defs-present",
			hardeningSpec(`{"properties":{},"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Names()) != 0 {
					t.Errorf("names=%v, want none (empty properties beats $defs fallback)", lib.Names())
				}
			}},
		{"component-def-null",
			hardeningSpec(`{"properties":{"Stack":{}},"$defs":{"Stack":null}}`),
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Component("Stack").Props) != 0 {
					t.Errorf("Stack props=%+v", lib.Component("Stack").Props)
				}
			}},
		{"component-def-wrong-types",
			hardeningSpec(`{"properties":{"A":{},"B":{},"C":{}},"$defs":{"A":"str","B":42,"C":[1]}}`),
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"A", "B", "C"}) {
					t.Errorf("names=%v", lib.Names())
				}
			}},
		{"prop-fragments-nonobject",
			specWithTextProps(`"text":"string","n":42,"o":null,"a":[1]`, `["text"]`),
			func(t *testing.T, lib *golang.Library) {
				c := lib.Component("Text")
				if len(c.Props) != 4 {
					t.Fatalf("props=%+v", c.Props)
				}
				for _, p := range c.Props {
					if p.Schema != nil {
						t.Errorf("prop %q schema=%+v, want nil (accept any)", p.Name, p.Schema)
					}
				}
				if p := c.Prop("text"); p == nil || !p.Required {
					t.Errorf("text=%+v, want required", p)
				}
			}},
		{"prop-empty-schema-object",
			specWithTextProps(`"text":{}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("text"); p == nil || p.Schema != nil {
					t.Errorf("prop=%+v, want nil schema", p)
				}
			}},
		{"prop-with-empty-name",
			specWithTextProps(`"":{"type":"string"},"text":{"type":"string"}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				p := lib.Component("Text").Prop("")
				if p == nil || p.Schema == nil || p.Schema.Label != "string" {
					t.Errorf("empty-name prop=%+v", p)
				}
				if lib.Component("Text").PropIndex("") != 0 {
					t.Errorf("PropIndex(empty)=%d, want 0", lib.Component("Text").PropIndex(""))
				}
			}},
		{"component-with-empty-name",
			hardeningSpec(`{"properties":{"":{}},"$defs":{"":{"type":"object","properties":{"x":{"type":"string"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{""}) {
					t.Errorf("names=%q", lib.Names())
				}
				if lib.Component("") == nil || lib.Component("").Prop("x") == nil {
					t.Errorf("empty-name component/prop missing: %+v", lib.Component(""))
				}
			}},
		{"required-wrong-type-string",
			specWithTextProps(`"text":{"type":"string"}`, `"text"`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("text"); p == nil || p.Required {
					t.Errorf("text=%+v, want not required", p)
				}
			}},
		{"required-mixed-items",
			specWithTextProps(`"text":{"type":"string"}`, `[42,null,true,"text",{}]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("text"); p == nil || !p.Required {
					t.Errorf("text=%+v, want required", p)
				}
			}},
		{"required-unknown-prop",
			specWithTextProps(`"text":{"type":"string"}`, `["nope"]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("text"); p == nil || p.Required {
					t.Errorf("text=%+v", p)
				}
			}},
		{"functions-as-array",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"text":{"type":"string"}}}},"functions":[]}`),
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Functions) != 0 {
					t.Errorf("Functions=%v", lib.Functions)
				}
			}},
		{"functions-entries-nonobject",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"text":{"type":"string"}}}},"functions":{"A":null,"B":42,"C":"s"}}`),
			func(t *testing.T, lib *golang.Library) {
				for _, n := range []string{"A", "B", "C"} {
					sig := lib.Functions[n]
					if sig == nil || sig.Name != n {
						t.Errorf("Functions[%q]=%+v", n, sig)
					}
				}
			}},
		{"functions-params-wrong-type",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"text":{"type":"string"}}}},"functions":{"F":{"params":"x","properties":{"a":{"type":"string"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				sig := lib.Functions["F"]
				if sig == nil || len(sig.Params) != 1 || sig.Params[0].Name != "a" {
					t.Errorf("F params=%+v", sig)
				}
			}},
		{"functions-params-empty-object",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"text":{"type":"string"}}}},"functions":{"F":{"params":{}}}}`),
			func(t *testing.T, lib *golang.Library) {
				if sig := lib.Functions["F"]; sig == nil || len(sig.Params) != 0 {
					t.Errorf("F=%+v", sig)
				}
			}},
		{"actions-entries-nonobject",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"text":{"type":"string"}}}},"actions":{"A":null}}`),
			func(t *testing.T, lib *golang.Library) {
				if lib.Actions["A"] == nil {
					t.Errorf("Actions[A] nil")
				}
			}},
		{"components-top-wrong-type",
			`{"schema":` + hardeningSchema + `,"components":[]}`,
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Input").Prop("value"); p == nil || p.Bindable {
					t.Errorf("Input.value=%+v, want not bindable without signature text", p)
				}
			}},
		{"components-entry-null",
			`{"schema":` + hardeningSchema + `,"components":{"Input":null}}`,
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Input").Prop("value"); p == nil || p.Bindable {
					t.Errorf("Input.value=%+v", p)
				}
			}},
		{"components-signature-nonstring",
			`{"schema":` + hardeningSchema + `,"components":{"Input":{"signature":42}}}`,
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Input").Prop("value"); p == nil || p.Bindable {
					t.Errorf("Input.value=%+v", p)
				}
			}},
		{"components-signature-empty",
			`{"schema":` + hardeningSchema + `,"components":{"Input":{"signature":""}}}`,
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Input").Prop("value"); p == nil || p.Bindable {
					t.Errorf("Input.value=%+v", p)
				}
			}},
		{"components-signature-binding-variants",
			`{"schema":` + hardeningSchema + `,"components":{"Input":{"signature":"Input(value: $binding<number>, name*)"},"Text":{"signature":"Text(text?:$binding<string>)"}}}`,
			func(t *testing.T, lib *golang.Library) {
				// Canonical "name?: $binding<t>" binds; a missing space
				// after the colon does not match the pattern. Either way
				// loading must not panic (usable check covers the rest).
				if p := lib.Component("Input").Prop("value"); p == nil || !p.Bindable {
					t.Errorf("Input.value=%+v, want bindable", p)
				}
				if p := lib.Component("Text").Prop("text"); p == nil || p.Bindable {
					t.Errorf("Text.text=%+v, no-space variant must not bind", p)
				}
			}},
		{"groups-wrong-type-string",
			`{"schema":` + hardeningSchema + `,"componentGroups":"x"}`,
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Groups) != 0 {
					t.Errorf("Groups=%+v", lib.Groups)
				}
			}},
		{"groups-entries-mixed",
			`{"schema":` + hardeningSchema + `,"componentGroups":[null,42,"s",{"name":"G","components":"Stack","notes":[1,"ok",null]}]}`,
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Groups) != 1 || lib.Groups[0].Name != "G" {
					t.Fatalf("Groups=%+v", lib.Groups)
				}
				if len(lib.Groups[0].Components) != 0 {
					t.Errorf("components should drop non-array field: %v", lib.Groups[0].Components)
				}
				if !slices.Equal(lib.Groups[0].Notes, []string{"ok"}) {
					t.Errorf("Notes=%v, want [ok]", lib.Groups[0].Notes)
				}
			}},
		{"groups-components-nonstring-items",
			`{"schema":` + hardeningSchema + `,"componentGroups":[{"name":"G","components":[1,"Stack",null]}]}`,
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Groups[0].Components, []string{"Stack"}) {
					t.Errorf("Components=%v", lib.Groups[0].Components)
				}
			}},
		{"enum-varieties",
			specWithTextProps(`"e":{"enum":[null,1,"a",true,{"x":1},[1,2]]}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				p := lib.Component("Text").Prop("e")
				if p == nil || p.Schema == nil {
					t.Errorf("enum prop=%+v, want non-nil schema", p)
				}
			}},
		{"enum-empty",
			specWithTextProps(`"e":{"type":"string","enum":[]}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("e"); p == nil || p.Schema == nil {
					t.Errorf("enum prop=%+v", p)
				}
			}},
		{"const-null",
			specWithTextProps(`"e":{"const":null}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				p := lib.Component("Text").Prop("e")
				if p == nil || p.Schema == nil {
					t.Fatalf("const prop=%+v, want schema", p)
				}
				if p.Schema.Label != "null" {
					t.Errorf("Label=%q, want null", p.Schema.Label)
				}
			}},
		{"type-array-form",
			specWithTextProps(`"e":{"type":["string","null"]}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("e"); p == nil || p.Schema != nil {
					t.Errorf("prop=%+v, want nil schema for array type", p)
				}
			}},
		{"type-wrong-type",
			specWithTextProps(`"e":{"type":42}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("e"); p == nil || p.Schema != nil {
					t.Errorf("prop=%+v, want nil schema", p)
				}
			}},
		{"ref-weirdness",
			hardeningSpec(`{"properties":{"Stack":{},"Text":{}},"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array"}}},"Text":{"type":"object","properties":{"a":{"$ref":"#/$defs/Missing"},"b":{"$ref":""},"c":{"$ref":42},"d":{"$ref":"Stack"},"e":{"$ref":"#/$defs/Stack"},"f":{"$ref":"/"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				c := lib.Component("Text")
				for _, n := range []string{"a", "b", "c", "f"} {
					if p := c.Prop(n); p == nil || p.Schema != nil {
						t.Errorf("prop %s=%+v, want nil schema", n, p)
					}
				}
				for _, n := range []string{"d", "e"} {
					p := c.Prop(n)
					if p == nil || p.Schema == nil || p.Schema.Label != "Stack" {
						t.Errorf("prop %s=%+v, want component schema Stack", n, p)
					}
				}
			}},
		{"anyof-variants",
			specWithTextProps(`"u1":{"anyOf":"x"},"u2":{"anyOf":[]},"u3":{"anyOf":[42]},"u4":{"anyOf":[{"$ref":"#/$defs/Text"},{"$ref":"#/$defs/Missing"}]},"u5":{"allOf":[{"$ref":"#/$defs/Text"}]},"u6":{"oneOf":[{"$ref":"#/$defs/Text"},{"$ref":"#/$defs/Text"}]}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				c := lib.Component("Text")
				for _, n := range []string{"u1", "u2", "u3", "u4", "u5"} {
					if p := c.Prop(n); p == nil || p.Schema != nil {
						t.Errorf("prop %s=%+v, want nil schema", n, p)
					}
				}
				if p := c.Prop("u6"); p == nil || p.Schema == nil {
					t.Errorf("u6=%+v, want component schema", p)
				}
			}},
		{"items-wrong-type",
			specWithTextProps(`"arr":{"type":"array","items":"string"}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				p := lib.Component("Text").Prop("arr")
				if p == nil || p.Schema == nil || p.Schema.Label != "array" {
					t.Errorf("arr=%+v", p)
				}
			}},
		{"default-varieties",
			specWithTextProps(`"s":{"type":"string","default":"hi"},"n":{"type":"number","default":null},"m":{"type":"number","default":42},"b":{"type":"boolean","default":true},"o":{"default":{"a":1}},"arr":{"default":[1,"x"]}`, `[]`),
			func(t *testing.T, lib *golang.Library) {
				c := lib.Component("Text")
				if p := c.Prop("s"); p == nil || !p.HasDefault || p.Default != "hi" {
					t.Errorf("s=%+v", p)
				}
				if p := c.Prop("n"); p == nil || p.HasDefault {
					t.Errorf("n=%+v, null default must be no default", p)
				}
				if p := c.Prop("m"); p == nil || !p.HasDefault || p.Default != float64(42) {
					t.Errorf("m=%+v", p)
				}
				if p := c.Prop("o"); p == nil || !p.HasDefault {
					t.Errorf("o=%+v", p)
				}
				if _, ok := c.Prop("o").Default.(*golang.Object); !ok {
					t.Errorf("o.Default type %T, want *Object", c.Prop("o").Default)
				}
				if p := c.Prop("arr"); p == nil || !p.HasDefault {
					t.Errorf("arr=%+v", p)
				}
			}},
		{"unicode-names",
			hardeningSpec(`{"properties":{"café 🎉":{}},"$defs":{"café 🎉":{"type":"object","properties":{"naïve🎉":{"type":"string"}}}}}`),
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"café 🎉"}) {
					t.Errorf("names=%q", lib.Names())
				}
				if lib.Component("café 🎉").Prop("naïve🎉") == nil {
					t.Errorf("unicode prop missing")
				}
			}},
		{"long-description",
			`{"schema":` + hardeningSchema + `,"components":{"Text":{"description":"` +
				strings.Repeat("x", 100000) + `"}}}`,
			func(t *testing.T, lib *golang.Library) {
				if got := len(lib.Component("Text").Description); got != 100000 {
					t.Errorf("description len=%d", got)
				}
			}},
		{"duplicate-properties-keys",
			`{"schema":{"properties":{"Stack":{},"Stack":{}},"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array"}}}}}}`,
			func(t *testing.T, lib *golang.Library) {
				if !slices.Equal(lib.Names(), []string{"Stack"}) {
					t.Errorf("names=%v, want Stack exactly once", lib.Names())
				}
			}},
		{"duplicate-defs-keys-last-wins",
			`{"schema":{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"old":{"type":"string"}}},"Text":{"type":"object","properties":{"new":{"type":"string"}}}}}}`,
			func(t *testing.T, lib *golang.Library) {
				c := lib.Component("Text")
				if c.Prop("new") == nil || c.Prop("old") != nil {
					t.Errorf("props=%+v, want last duplicate to win", c.Props)
				}
			}},
		{"duplicate-schema-last-valid",
			`{"schema":null,"schema":` + hardeningSchema + `}`,
			func(t *testing.T, lib *golang.Library) {
				if len(lib.Names()) != 3 {
					t.Errorf("names=%v", lib.Names())
				}
			}},
		{"def-without-type-but-properties",
			hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"properties":{"text":{"type":"string"}},"required":["text"]}}}`),
			func(t *testing.T, lib *golang.Library) {
				if p := lib.Component("Text").Prop("text"); p == nil || !p.Required {
					t.Errorf("text=%+v", p)
				}
			}},
	}

	for _, c := range cases {
		c := c
		hardeningRun(t, c.name, func(t *testing.T) {
			lib := hardeningLoad(t, c.doc)
			if c.check != nil {
				c.check(t, lib)
			}
			hardeningUsable(t, lib)
		})
	}

	// Array-form properties: unsupported shape; loading must not panic
	// and, if it succeeds, must fall back to $defs keys as components.
	hardeningRun(t, "properties-array-form", func(t *testing.T) {
		doc := hardeningSpec(`{"properties":["Stack","Text"],"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array"}}},"Text":{"type":"object","properties":{"text":{"type":"string"}}}}}`)
		lib, err := golang.LoadLibrary([]byte(doc))
		if err != nil {
			t.Logf("array-form properties rejected cleanly: %v", err)
			return
		}
		if !slices.Equal(lib.Names(), []string{"Stack", "Text"}) {
			t.Errorf("names=%v, want $defs fallback", lib.Names())
		}
		hardeningUsable(t, lib)
	})

	// A number beyond float64 range (1e999) anywhere in the document -
	// even in an otherwise-ignored field - currently fails the whole
	// load with a ParseFloat range error (the error from
	// json.Number.Float64 propagates out of decodeRest). JS would parse
	// the same token to Infinity. Pinned as a clean error here; if
	// LoadLibrary later accepts out-of-range numbers as +/-Inf, flip
	// this case to a load expectation.
	hardeningRun(t, "exponent-overflow-rejected-cleanly", func(t *testing.T) {
		doc := specWithTextProps(`"s":{"type":"number","default":1e999}`, `[]`)
		lib, err := golang.LoadLibrary([]byte(doc))
		if err == nil {
			t.Errorf("LoadLibrary(1e999 default) succeeded (lib=%v), want clean error (see comment)", lib)
			return
		}
		if lib != nil {
			t.Errorf("library non-nil alongside error")
		}
		if !strings.Contains(err.Error(), "out of range") {
			t.Errorf("err=%v, want ParseFloat range error", err)
		}
	})
}

func TestLibraryHardeningLoadScaleAndDepth(t *testing.T) {
	hardeningRun(t, "huge-5000-components", func(t *testing.T) {
		const n = 5000
		var b strings.Builder
		b.WriteString(`{"root":"C0","schema":{"properties":{`)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `"C%d":{}`, i)
		}
		b.WriteString(`},"$defs":{`)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `"C%d":{"type":"object","properties":{"p":{"type":"string"}}}`, i)
		}
		b.WriteString("}}}")
		lib := hardeningLoad(t, b.String())
		names := lib.Names()
		if len(names) != n || names[0] != "C0" || names[n-1] != "C4999" {
			t.Fatalf("names len=%d first=%v last=%v", len(names), names[:1], names[len(names)-1:])
		}
		if lib.Component("C4999") == nil || lib.Component("C4999").Prop("p") == nil {
			t.Error("last component/prop missing")
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "many-props-2000", func(t *testing.T) {
		const n = 2000
		var b strings.Builder
		b.WriteString(`{"schema":{"properties":{"Big":{}},"$defs":{"Big":{"type":"object","properties":{`)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `"p%d":{"type":"string"}`, i)
		}
		b.WriteString(`}}}}}`)
		lib := hardeningLoad(t, b.String())
		c := lib.Component("Big")
		if len(c.Props) != n || c.PropIndex("p1999") != n-1 || c.PropIndex("p0") != 0 {
			t.Errorf("props=%d propIndex(p1999)=%d", len(c.Props), c.PropIndex("p1999"))
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "deep-nested-items-300", func(t *testing.T) {
		frag := strings.Repeat(`{"type":"array","items":`, 300) + `{"type":"string"}` + strings.Repeat("}", 300)
		lib := hardeningLoad(t, specWithTextProps(`"deep":`+frag, `[]`))
		if p := lib.Component("Text").Prop("deep"); p == nil || p.Schema == nil {
			t.Errorf("deep prop=%+v", p)
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "deep-nested-object-props-200", func(t *testing.T) {
		frag := `{"type":"string"}`
		for i := 0; i < 200; i++ {
			frag = `{"type":"object","properties":{"a":` + frag + `}}`
		}
		lib := hardeningLoad(t, specWithTextProps(`"deep":`+frag, `[]`))
		if p := lib.Component("Text").Prop("deep"); p == nil || p.Schema == nil {
			t.Errorf("deep prop=%+v", p)
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "deep-nested-default-400", func(t *testing.T) {
		def := strings.Repeat("[", 400) + strings.Repeat("]", 400)
		lib := hardeningLoad(t, specWithTextProps(`"d":{"default":`+def+`}`, `[]`))
		if p := lib.Component("Text").Prop("d"); p == nil || !p.HasDefault {
			t.Errorf("d=%+v", p)
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "deep-nested-items-9000-loads", func(t *testing.T) {
		frag := strings.Repeat(`{"type":"array","items":`, 9000) + `{"type":"string"}` + strings.Repeat("}", 9000)
		lib := hardeningLoad(t, specWithTextProps(`"deep":`+frag, `[]`))
		if p := lib.Component("Text").Prop("deep"); p == nil || p.Schema == nil {
			t.Errorf("deep prop=%+v", p)
		}
		hardeningUsable(t, lib)
	})

	// Beyond encoding/json's 10000 nesting limit the loader must fail
	// cleanly, never panic or overflow the stack.
	hardeningRun(t, "beyond-max-depth-clean-error", func(t *testing.T) {
		def := strings.Repeat("[", 20000) + strings.Repeat("]", 20000)
		doc := specWithTextProps(`"d":{"default":`+def+`}`, `[]`)
		lib, err := golang.LoadLibrary([]byte(doc))
		if err == nil {
			t.Errorf("20000-deep nesting loaded (lib=%v), want clean error", lib)
		}
		if lib != nil {
			t.Errorf("library non-nil alongside error")
		}
		if err != nil && !strings.Contains(err.Error(), "exceeded max depth") {
			t.Errorf("err=%v, want 'exceeded max depth'", err)
		}
	})
	hardeningRun(t, "ref-cycle-self-data-type", func(t *testing.T) {
		doc := hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"node":{"$ref":"#/$defs/Node"}}},"Node":{"type":"object","properties":{"next":{"$ref":"#/$defs/Node"},"val":{"type":"string"}}}}}`)
		lib := hardeningLoad(t, doc)
		if p := lib.Component("Text").Prop("node"); p == nil {
			t.Errorf("node prop missing")
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "ref-cycle-mutual-data-types", func(t *testing.T) {
		doc := hardeningSpec(`{"properties":{"Text":{}},"$defs":{"Text":{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}}},"A":{"type":"object","properties":{"b":{"$ref":"#/$defs/B"}}},"B":{"type":"object","properties":{"a":{"$ref":"#/$defs/A"}}}}}`)
		lib := hardeningLoad(t, doc)
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "ref-cycle-component-self", func(t *testing.T) {
		doc := hardeningSpec(`{"properties":{"Stack":{}},"$defs":{"Stack":{"type":"object","properties":{"children":{"type":"array","items":{"anyOf":[{"$ref":"#/$defs/Stack"}]}}}}}}`)
		lib := hardeningLoad(t, doc)
		if lib.Component("Stack").Prop("children") == nil {
			t.Error("children prop missing")
		}
		hardeningUsable(t, lib)
	})

	hardeningRun(t, "wide-anyof-500", func(t *testing.T) {
		refs := strings.Repeat(`{"$ref":"#/$defs/Text"},`, 499) + `{"$ref":"#/$defs/Text"}`
		doc := specWithTextProps(`"u":{"anyOf":[`+refs+`]}`, `[]`)
		// Text refers to itself here; anyOf of components only.
		lib := hardeningLoad(t, doc)
		if p := lib.Component("Text").Prop("u"); p == nil || p.Schema == nil {
			t.Errorf("u=%+v", p)
		}
		hardeningUsable(t, lib)
	})
}

func TestLibraryHardeningRoundTrip(t *testing.T) {
	assertDoubleRoundTrip := func(t *testing.T, lib *golang.Library) (*golang.Library, *golang.Library) {
		t.Helper()
		spec1, err := lib.ToSpec()
		if err != nil {
			t.Fatalf("ToSpec #1: %v", err)
		}
		lib2, err := golang.LoadLibrary(spec1)
		if err != nil {
			t.Fatalf("LoadLibrary(ToSpec #1): %v", err)
		}
		spec2, err := lib2.ToSpec()
		if err != nil {
			t.Fatalf("ToSpec #2: %v", err)
		}
		lib3, err := golang.LoadLibrary(spec2)
		if err != nil {
			t.Fatalf("LoadLibrary(ToSpec #2): %v", err)
		}
		spec3, err := lib3.ToSpec()
		if err != nil {
			t.Fatalf("ToSpec #3: %v", err)
		}
		if !slices.Equal(lib.Names(), lib2.Names()) || !slices.Equal(lib2.Names(), lib3.Names()) {
			t.Errorf("names drift: %v -> %v -> %v", lib.Names(), lib2.Names(), lib3.Names())
		}
		if !bytes.Equal(spec2, spec3) {
			i := 0
			for i < len(spec2) && i < len(spec3) && spec2[i] == spec3[i] {
				i++
			}
			lo := max(0, i-40)
			t.Errorf("spec not a fixed point at byte %d:\n...%s\n...%s", i,
				spec2[lo:min(len(spec2), i+40)], spec3[lo:min(len(spec3), i+40)])
		}
		if lib2.Prompt() != lib3.Prompt() {
			t.Errorf("Prompt drift between round trips:\n--- lib2\n%s\n--- lib3\n%s", lib2.Prompt(), lib3.Prompt())
		}
		if lib2.Root != lib3.Root {
			t.Errorf("Root drift: %q vs %q", lib2.Root, lib3.Root)
		}
		return lib2, lib3
	}

	hardeningRun(t, "terminal-library-double-round-trip", func(t *testing.T) {
		lib2, lib3 := assertDoubleRoundTrip(t, golang.TerminalLibrary())
		if len(lib2.Functions) != len(lib3.Functions) || len(lib2.Actions) != len(lib3.Actions) {
			t.Errorf("fn/action count drift: %d/%d vs %d/%d",
				len(lib2.Functions), len(lib2.Actions), len(lib3.Functions), len(lib3.Actions))
		}
	})

	hardeningRun(t, "hand-spec-double-round-trip", func(t *testing.T) {
		lib := hardeningLoad(t, hardeningValidSpec)
		lib2, _ := assertDoubleRoundTrip(t, lib)
		if p := lib2.Component("Input").Prop("value"); p == nil || !p.Bindable {
			t.Errorf("bindable lost: %+v", p)
		}
		if p := lib2.Functions["Shout"]; p == nil || p.Signature != "Shout(text*)" {
			t.Errorf("Shout after round trip: %+v", p)
		}
		if len(lib2.Groups) != 2 {
			t.Errorf("Groups after round trip: %+v", lib2.Groups)
		}
	})

	hardeningRun(t, "manual-valid-root", func(t *testing.T) {
		lib := &golang.Library{
			Root: "Stack",
			Components: []*golang.Component{
				golang.DefineComponent("Stack", []golang.Prop{{Name: "children", Required: true}}),
				golang.DefineComponent("Text", []golang.Prop{{Name: "text", Required: true}}),
			},
			Functions: map[string]*golang.Signature{
				"Shout": golang.DefineFunction("Shout", []golang.Prop{{Name: "text", Required: true}}, nil),
			},
		}
		lib2, _ := assertDoubleRoundTrip(t, lib)
		if lib2.Root != "Stack" {
			t.Errorf("Root=%q", lib2.Root)
		}
	})

	// A hand-built library whose Root names no component: ToSpec emits
	// the root verbatim, so LoadLibrary(ToSpec) must still work for a
	// round trip to be meaningful.
	hardeningRun(t, "manual-invalid-root-round-trip", func(t *testing.T) {
		lib := &golang.Library{
			Root:       "Nope",
			Components: []*golang.Component{golang.DefineComponent("Text", []golang.Prop{{Name: "text", Required: true}})},
		}
		spec, err := lib.ToSpec()
		if err != nil {
			t.Fatalf("ToSpec: %v", err)
		}
		lib2, err := golang.LoadLibrary(spec)
		if err != nil {
			t.Errorf("LoadLibrary(ToSpec(lib with invalid Root)) failed: %v\nspec=%s", err, spec)
			return
		}
		if !slices.Equal(lib.Names(), lib2.Names()) {
			t.Errorf("names %v vs %v", lib.Names(), lib2.Names())
		}
	})

	hardeningRun(t, "manual-empty-library", func(t *testing.T) {
		lib2, _ := assertDoubleRoundTrip(t, &golang.Library{})
		if len(lib2.Names()) != 0 {
			t.Errorf("names=%v", lib2.Names())
		}
	})

	hardeningRun(t, "manual-nil-maps", func(t *testing.T) {
		lib := &golang.Library{
			Root:       "Text",
			Components: []*golang.Component{golang.DefineComponent("Text", []golang.Prop{{Name: "text", Required: true}})},
		}
		lib2, _ := assertDoubleRoundTrip(t, lib)
		if lib2.Root != "Text" {
			t.Errorf("Root=%q", lib2.Root)
		}
	})

	hardeningRun(t, "manual-empty-name-component", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("", nil),
			golang.DefineComponent("Text", nil),
		}}
		assertDoubleRoundTrip(t, lib)
	})

	hardeningRun(t, "custom-signature-text-preserved", func(t *testing.T) {
		lib := &golang.Library{
			Components: []*golang.Component{golang.DefineComponent("Text", []golang.Prop{{Name: "text"}})},
			Functions:  map[string]*golang.Signature{"F": {Name: "F", Signature: "weird custom sig"}},
		}
		lib2, _ := assertDoubleRoundTrip(t, lib)
		if sig := lib2.Functions["F"]; sig == nil || sig.Signature != "weird custom sig" {
			t.Errorf("F after round trip=%+v", sig)
		}
	})

	hardeningRun(t, "nil-library-tospec", func(t *testing.T) {
		var lib *golang.Library
		if _, err := lib.ToSpec(); err == nil {
			t.Error("nil.ToSpec() err=nil, want error")
		}
		if _, err := lib.ToJSONSchema(); err == nil {
			t.Error("nil.ToJSONSchema() err=nil, want error")
		}
	})

	// Round-trip at scale: the 5000-component library regenerated twice.
	hardeningRun(t, "many-components-round-trip", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`{"schema":{"properties":{`)
		for i := 0; i < 500; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `"C%d":{}`, i)
		}
		b.WriteString(`},"$defs":{`)
		for i := 0; i < 500; i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `"C%d":{"type":"object","properties":{"p":{"type":"string"}}}`, i)
		}
		b.WriteString("}}}")
		assertDoubleRoundTrip(t, hardeningLoad(t, b.String()))
	})
}

func TestLibraryHardeningExtend(t *testing.T) {
	base := func(t *testing.T) *golang.Library {
		t.Helper()
		return hardeningLoad(t, hardeningValidSpec)
	}

	hardeningRun(t, "extend-nil-other", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(nil)
		if ext == nil || !slices.Equal(ext.Names(), lib.Names()) || ext.Root != lib.Root {
			t.Errorf("ext=%+v names=%v root=%q", ext, ext.Names(), ext.Root)
		}
	})

	hardeningRun(t, "nil-receiver-extend", func(t *testing.T) {
		lib := base(t)
		var nilLib *golang.Library
		ext := nilLib.Extend(lib)
		if ext == nil || !slices.Equal(ext.Names(), lib.Names()) {
			t.Errorf("ext names=%v", ext.Names())
		}
	})

	hardeningRun(t, "nil-receiver-nil-other", func(t *testing.T) {
		var nilLib *golang.Library
		if got := nilLib.Extend(nil); got != nil {
			t.Errorf("nil.Extend(nil)=%v, want nil", got)
		}
	})

	hardeningRun(t, "self-extend", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(lib)
		if ext == lib {
			t.Error("self-extend returned the same library pointer")
		}
		if !slices.Equal(ext.Names(), lib.Names()) {
			t.Errorf("names drift: %v vs %v", ext.Names(), lib.Names())
		}
		if len(ext.Groups) != len(lib.Groups) {
			t.Fatalf("groups %d vs %d", len(ext.Groups), len(lib.Groups))
		}
		if !slices.Equal(ext.Groups[0].Components, lib.Groups[0].Components) ||
			!slices.Equal(ext.Groups[0].Notes, lib.Groups[0].Notes) {
			t.Errorf("group mutated/duplicated: %+v vs %+v", ext.Groups[0], lib.Groups[0])
		}
		if len(ext.Functions) != len(lib.Functions) || len(ext.Actions) != len(lib.Actions) {
			t.Errorf("fn/action counts changed")
		}
		_ = ext.Prompt()
	})

	hardeningRun(t, "override-root-valid", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(&golang.Library{Root: "Text"})
		if ext.Root != "Text" {
			t.Errorf("Root=%q", ext.Root)
		}
	})

	// LoadLibrary rejects a root naming no component; Extend should not
	// silently produce a library LoadLibrary would reject.
	hardeningRun(t, "override-root-invalid", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(&golang.Library{Root: "Nope"})
		if ext.Root != "" && ext.Component(ext.Root) == nil {
			t.Errorf("Extend produced invalid Root %q (Component(%q)=nil); want validation consistent with LoadLibrary", ext.Root, ext.Root)
		}
		_ = ext.Prompt()
	})

	hardeningRun(t, "root-empty-other-keeps-base", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(&golang.Library{})
		if ext.Root != "Stack" {
			t.Errorf("Root=%q", ext.Root)
		}
	})

	hardeningRun(t, "id-version-override", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(&golang.Library{ID: "v2", Version: "2.0"})
		if ext.ID != "v2" || ext.Version != "2.0" {
			t.Errorf("ID/Version=%q/%q", ext.ID, ext.Version)
		}
		ext2 := lib.Extend(&golang.Library{})
		if ext2.ID != lib.ID || ext2.Version != lib.Version {
			t.Errorf("empty override clobbered ID/Version: %q/%q", ext2.ID, ext2.Version)
		}
	})

	hardeningRun(t, "component-collision-replace-in-place", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("Text", []golang.Prop{{Name: "text", Required: true}, {Name: "extra"}}),
		}}
		ext := lib.Extend(other)
		if !slices.Equal(ext.Names(), lib.Names()) {
			t.Errorf("names=%v, want same order (replaced in place)", ext.Names())
		}
		if ext.Component("Text").Prop("extra") == nil {
			t.Error("override prop missing")
		}
		if lib.Component("Text").Prop("extra") != nil {
			t.Error("base library mutated by Extend")
		}
		if ext.Component("Text") == lib.Component("Text") {
			t.Error("extended component aliases base component")
		}
	})

	hardeningRun(t, "new-component-appended", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Components: []*golang.Component{golang.DefineComponent("Widget", nil)}}
		ext := lib.Extend(other)
		want := append(slices.Clone(lib.Names()), "Widget")
		if !slices.Equal(ext.Names(), want) {
			t.Errorf("names=%v want %v", ext.Names(), want)
		}
		if ext.Component("Widget") == nil {
			t.Error("Widget not resolvable on extended library")
		}
	})

	hardeningRun(t, "function-action-collisions", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{
			Functions: map[string]*golang.Signature{"Shout": {Name: "Shout", Description: "other wins"}},
			Actions:   map[string]*golang.Signature{"Shout": {Name: "Shout", Description: "action shout"}},
		}
		ext := lib.Extend(other)
		if got := ext.Functions["Shout"]; got == nil || got.Description != "other wins" {
			t.Errorf("Functions[Shout]=%+v, want other's", got)
		}
		if got := ext.Actions["Shout"]; got == nil || got.Description != "action shout" {
			t.Errorf("Actions[Shout]=%+v, want other's action kept alongside function", got)
		}
		if lib.Functions["Shout"].Description != "shout it" {
			t.Errorf("base Shout mutated: %q", lib.Functions["Shout"].Description)
		}
		_ = ext.Prompt()
	})

	hardeningRun(t, "other-nil-maps", func(t *testing.T) {
		lib := base(t)
		ext := lib.Extend(&golang.Library{Root: "Text"})
		if !slices.Equal(ext.Names(), lib.Names()) || ext.Root != "Text" {
			t.Errorf("names=%v root=%q", ext.Names(), ext.Root)
		}
		if ext.Functions["Shout"] == nil {
			t.Error("base functions lost")
		}
	})

	hardeningRun(t, "other-nil-component-entry", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Components: []*golang.Component{nil}}
		ext := lib.Extend(other)
		if !slices.Equal(ext.Names(), lib.Names()) {
			t.Errorf("names=%v", ext.Names())
		}
	})

	// Extend copying a nil *Signature leads to a Prompt panic downstream;
	// the chain must not panic anywhere.
	hardeningRun(t, "other-nil-signature-then-prompt", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Functions: map[string]*golang.Signature{"Boom": nil}}
		ext := lib.Extend(other)
		_ = ext.Prompt()
	})

	hardeningRun(t, "duplicate-names-within-other", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("Dup", []golang.Prop{{Name: "p1"}}),
			golang.DefineComponent("Dup", []golang.Prop{{Name: "p2"}}),
		}}
		ext := lib.Extend(other)
		count := 0
		for _, n := range ext.Names() {
			if n == "Dup" {
				count++
			}
		}
		if count != 1 {
			t.Errorf("Dup appears %d times in %v", count, ext.Names())
		}
		if c := ext.Component("Dup"); c.Prop("p2") == nil || c.Prop("p1") != nil {
			t.Errorf("Dup props=%+v, want last duplicate to win", c.Props)
		}
	})

	hardeningRun(t, "duplicate-names-within-manual-base", func(t *testing.T) {
		manual := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("Dup", []golang.Prop{{Name: "p1"}}),
			golang.DefineComponent("Dup", []golang.Prop{{Name: "p2"}}),
		}}
		ext := manual.Extend(&golang.Library{})
		if len(ext.Names()) != 1 {
			t.Fatalf("names=%v", ext.Names())
		}
		if c := ext.Component("Dup"); c == nil || c.Prop("p1") == nil {
			t.Errorf("Dup=%+v, want first base duplicate kept", c)
		}
	})

	hardeningRun(t, "groups-merge-dedup", func(t *testing.T) {
		lib := base(t)
		other := &golang.Library{Groups: []golang.ComponentGroup{
			{Name: "Layout", Components: []string{"Text", "Stack"}, Notes: []string{"more", "stack things"}},
		}}
		ext := lib.Extend(other)
		g := ext.Groups[0]
		if g.Name != "Layout" || !slices.Equal(g.Components, []string{"Stack", "Text"}) ||
			!slices.Equal(g.Notes, []string{"stack things", "more"}) {
			t.Errorf("merged group=%+v", g)
		}
		if !slices.Equal(lib.Groups[0].Components, []string{"Stack"}) {
			t.Errorf("base group mutated: %+v", lib.Groups[0])
		}
	})
}

func TestLibraryHardeningZeroValuePrompt(t *testing.T) {
	hardeningRun(t, "zero-library-prompt", func(t *testing.T) {
		p := (&golang.Library{}).Prompt()
		if !strings.Contains(p, "Respond with an OpenUI Lang program") {
			t.Errorf("prompt=%q", p)
		}
	})

	hardeningRun(t, "nil-library-prompt", func(t *testing.T) {
		var lib *golang.Library
		p := lib.Prompt()
		if !strings.Contains(p, "Respond with an OpenUI Lang program") {
			t.Errorf("prompt=%q", p)
		}
	})

	hardeningRun(t, "zero-library-names", func(t *testing.T) {
		if names := (&golang.Library{}).Names(); len(names) != 0 {
			t.Errorf("names=%v", names)
		}
	})

	hardeningRun(t, "nil-library-names-and-component", func(t *testing.T) {
		var lib *golang.Library
		if lib.Names() != nil {
			t.Errorf("nil.Names()=%v", lib.Names())
		}
		if lib.Component("Text") != nil {
			t.Error("nil.Component() non-nil")
		}
	})

	hardeningRun(t, "zero-library-tospec-round-trip", func(t *testing.T) {
		spec, err := (&golang.Library{}).ToSpec()
		if err != nil {
			t.Fatalf("ToSpec: %v", err)
		}
		lib := hardeningLoad(t, string(spec))
		if len(lib.Names()) != 0 {
			t.Errorf("names=%v", lib.Names())
		}
		_ = lib.Prompt()
	})

	// Hand-built libraries (the advertised DefineComponent workflow)
	// must answer Component lookups for their own components.
	hardeningRun(t, "manual-library-component-lookup", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("Text", []golang.Prop{{Name: "text"}}),
		}}
		if lib.Component("Text") == nil {
			t.Error("hand-built library Component(Text)=nil though the component is present")
		}
		if !slices.Equal(lib.Names(), []string{"Text"}) {
			t.Errorf("names=%v", lib.Names())
		}
	})

	hardeningRun(t, "nil-component-names", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{nil}}
		_ = lib.Names()
	})

	hardeningRun(t, "nil-component-prompt", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{nil}}
		_ = lib.Prompt()
	})

	hardeningRun(t, "nil-component-tospec", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{nil}}
		if _, err := lib.ToSpec(); err != nil {
			t.Errorf("ToSpec err=%v (panic would also be caught by guard)", err)
		}
	})

	hardeningRun(t, "nil-function-prompt", func(t *testing.T) {
		lib := &golang.Library{Functions: map[string]*golang.Signature{"F": nil}}
		_ = lib.Prompt()
	})

	hardeningRun(t, "nil-action-prompt", func(t *testing.T) {
		lib := &golang.Library{Actions: map[string]*golang.Signature{"A": nil}}
		_ = lib.Prompt()
	})

	hardeningRun(t, "nil-function-tospec", func(t *testing.T) {
		lib := &golang.Library{Functions: map[string]*golang.Signature{"F": nil}}
		if _, err := lib.ToSpec(); err != nil {
			t.Errorf("ToSpec err=%v", err)
		}
	})

	hardeningRun(t, "zero-signature-in-map-prompt", func(t *testing.T) {
		lib := &golang.Library{Functions: map[string]*golang.Signature{"F": {}}}
		_ = lib.Prompt()
		if _, err := lib.ToSpec(); err != nil {
			t.Errorf("ToSpec err=%v", err)
		}
	})

	hardeningRun(t, "invalid-root-prompt-no-panic", func(t *testing.T) {
		p := (&golang.Library{Root: "Nope"}).Prompt()
		if !strings.Contains(p, "root = Nope") {
			t.Errorf("prompt=%q", p)
		}
	})

	hardeningRun(t, "component-nil-props-prompt", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{golang.DefineComponent("X", nil)}}
		if p := lib.Prompt(); !strings.Contains(p, "X()") {
			t.Errorf("prompt=%q", p)
		}
	})

	hardeningRun(t, "prop-empty-name-prompt", func(t *testing.T) {
		lib := &golang.Library{Components: []*golang.Component{
			golang.DefineComponent("X", []golang.Prop{{Name: ""}}),
		}}
		_ = lib.Prompt()
	})

	hardeningRun(t, "generate-system-prompt-nil-lib", func(t *testing.T) {
		p := golang.GenerateSystemPrompt(nil, golang.PromptOptions{
			ToolCalls: true,
			Tools:     []golang.ToolSpec{{Name: "get_rows"}},
		})
		if !strings.Contains(p, "get_rows") {
			t.Errorf("prompt=%q", p)
		}
	})

	hardeningRun(t, "zero-library-generate-prompt", func(t *testing.T) {
		_ = golang.GenerateSystemPrompt(&golang.Library{}, golang.PromptOptions{Bindings: true})
	})
}
