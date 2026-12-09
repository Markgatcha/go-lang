package golang

import (
	"os"
	"strings"
	"testing"
)

func TestReactiveVariableConcatAndSet(t *testing.T) {
	p := parseAll(t, "$days = \"7\"\ntitle = TextContent(\"Showing last \" + $days + \" days\")\nroot = title\n")
	if got := p.Root().Arg(0).Text(); got != "Showing last 7 days" {
		t.Fatalf("title before set = %q", got)
	}
	p.SetVariable("days", "30")
	if got := p.Root().Arg(0).Text(); got != "Showing last 30 days" {
		t.Fatalf("title after SetVariable = %q, want re-evaluated", got)
	}
	if p.State()["$days"] != "30" {
		t.Fatalf("State = %v", p.State())
	}
}

func TestBuiltinsFilterSortCountTernary(t *testing.T) {
	src, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := parseAll(t, string(src))
	if n := countOf(p.Resolve(p.Assignments()["filtered"])); n != 4 {
		t.Fatalf("filtered count = %d, want 4 (empty search matches all)", n)
	}
	sorted := p.Resolve(p.Assignments()["sorted"])
	if len(sorted.Arr) == 0 || sorted.Arr[0].Obj["name"].Text() != "go-lang" {
		t.Fatalf("sorted first row should be go-lang (9500 stars), got %+v", sorted.Arr)
	}
	if es := p.Resolve(p.Assignments()["emptyState"]); es == nil || es.Str != "Table" {
		t.Fatalf("emptyState should be the table, got %+v", es)
	}
	p.SetVariable("search", "open")
	if n := countOf(p.Resolve(p.Assignments()["filtered"])); n != 1 {
		t.Fatalf("filtered after search=open = %d, want 1", n)
	}
	rendered := NewRenderer(72, false).RenderParser(p)
	if !strings.Contains(rendered, "openui") || strings.Contains(rendered, "go-lang") {
		t.Fatalf("reactive render should show only openui:\n%s", rendered)
	}
}

func TestEachWithTagTemplate(t *testing.T) {
	src := "rows = Query(\"tickets\", {}, {rows: [{priority: \"high\"}, {priority: \"low\"}]})\n" +
		"tbl = Table([Col(\"Priority\", @Each(rows.rows, \"t\", Tag(t.priority, null, \"sm\", t.priority == \"high\" ? \"danger\" : \"neutral\")))])\n" +
		"root = tbl\n"
	p := parseAll(t, src)
	out := NewRenderer(48, false).RenderParser(p)
	if !strings.Contains(out, "[ high ]") || !strings.Contains(out, "[ low ]") {
		t.Errorf("@Each Tag template render:\n%s", out)
	}
}

func TestMemberPluckAndIndex(t *testing.T) {
	src := "data = Query(\"x\", {}, {rows: [{name: \"a\"}, {name: \"b\"}]})\n" +
		"names = data.rows.name\n" +
		"first = TextContent(data.rows[0].name)\n" +
		"root = first\n"
	p := parseAll(t, src)
	if got := p.Root().Arg(0).Text(); got != "a" {
		t.Fatalf("index+member result = %q, want a", got)
	}
	names := p.Resolve(p.Assignments()["names"])
	if names.Kind != KindArray || len(names.Arr) != 2 || names.Arr[1].Text() != "b" {
		t.Fatalf("plucked names = %+v", names)
	}
}

func TestReposByteByByteStream(t *testing.T) {
	src, err := os.ReadFile("examples/repos.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	for i := 0; i < len(src); i++ {
		p.Feed(string(src[i]))
	}
	p.Finish()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("byte-by-byte repos errors: %v", errs)
	}
	out := NewRenderer(72, false).RenderParser(p)
	for _, want := range []string{"Repositories", "Recent", "go-lang", "9500"} {
		if !strings.Contains(out, want) {
			t.Errorf("repos render missing %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "go-lang") > strings.Index(out, "openui") {
		t.Errorf("rows should be sorted by stars desc (go-lang first):\n%s", out)
	}
	if strings.Contains(out, "$") {
		t.Errorf("render leaked a raw $variable:\n%s", out)
	}
}
