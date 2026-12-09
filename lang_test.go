package golang

import (
	"os"
	"testing"
)

func parseAll(t *testing.T, src string) *Parser {
	t.Helper()
	p := NewParser()
	p.Feed(src)
	p.Finish()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	return p
}

func TestParseBasicRootAndRefs(t *testing.T) {
	p := parseAll(t, "root = Stack([title, body])\ntitle = TextContent(\"Hello\", \"large\")\nbody = TextContent(\"World\")\n")
	root := p.Root()
	if root == nil || root.Kind != KindCall || root.Str != "Stack" {
		t.Fatalf("root = %+v, want Stack call", root)
	}
	kids := arrItems(root.Arg(0))
	if len(kids) != 2 {
		t.Fatalf("root children = %d, want 2", len(kids))
	}
	if got := kids[0].Arg(0).Text(); got != "Hello" {
		t.Errorf("first child text = %q, want Hello", got)
	}
}

func TestStreamingByteByByte(t *testing.T) {
	src, err := os.ReadFile("examples/signup.lang")
	if err != nil {
		t.Fatal(err)
	}
	p := NewParser()
	for i := 0; i < len(src); i++ {
		p.Feed(string(src[i]))
	}
	p.Finish()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("byte-by-byte parse errors: %v", errs)
	}
	root := p.Root()
	if root == nil || root.Str != "Stack" {
		t.Fatalf("root after byte stream = %+v", root)
	}
	if stmts, _, _ := p.Stats(); stmts < 8 {
		t.Errorf("statements = %d, want >= 8", stmts)
	}
}

func TestObjectsAndActions(t *testing.T) {
	p := parseAll(t, "field = FormControl(\"Email\", Input(\"email\", \"you@example.com\", \"email\", {required: true, email: true}))\nbtn = Button(\"Submit\", @ToAssistant(\"Sign me up\"), \"primary\")\n")
	field := p.Resolve(p.Assignments()["field"])
	input := field.Arg(1)
	rules := input.Arg(3)
	if rules == nil || rules.Kind != KindObject {
		t.Fatalf("rules = %+v, want object arg", rules)
	}
	if req := rules.Obj["required"]; req == nil || !req.Bool {
		t.Errorf("rules.required = %+v, want true", req)
	}
	btn := p.Resolve(p.Assignments()["btn"])
	action := btn.Arg(1)
	if action == nil || action.Kind != KindCall || action.Str != "@ToAssistant" {
		t.Fatalf("action = %+v, want @ToAssistant call", action)
	}
	if got := action.Arg(0).Text(); got != "Sign me up" {
		t.Errorf("action payload = %q", got)
	}
}

func TestErrorRecovery(t *testing.T) {
	p := NewParser()
	p.Feed("bad = ]]]\nroot = TextContent(\"still here\")\n")
	p.Finish()
	if len(p.Errors()) == 0 {
		t.Fatal("expected a parse error for the bad line")
	}
	root := p.Root()
	if root == nil || root.Str != "TextContent" || root.Arg(0).Text() != "still here" {
		t.Fatalf("root after bad line = %+v", root)
	}
}

func TestRootFallbackAndMissingRef(t *testing.T) {
	p := parseAll(t, "only = TextContent(\"first call wins\")\n")
	if root := p.Root(); root == nil || root.Str != "TextContent" {
		t.Fatalf("fallback root = %+v", root)
	}
	// While streaming, unresolved references inside arrays are omitted.
	p2 := parseAll(t, "root = Stack([nope, real])\nreal = TextContent(\"Real\")\n")
	kids := arrItems(p2.Root().Arg(0))
	if len(kids) != 1 || kids[0].Arg(0).Text() != "Real" {
		t.Fatalf("missing refs in arrays should be omitted, kids=%+v", kids)
	}
}

func TestMultilineArrayStream(t *testing.T) {
	p := NewParser()
	p.Feed("root = Stack([\n")
	p.Feed("  a,\n")
	changed := p.Feed("  b])\na = TextContent(\"A\")\nb = TextContent(\"B\")\n")
	p.Finish()
	if len(changed) == 0 {
		t.Fatal("expected completions on final chunk")
	}
	root := p.Root()
	if root == nil || len(arrItems(root.Arg(0))) != 2 {
		t.Fatalf("multiline root = %+v", root)
	}
	if len(p.Errors()) > 0 {
		t.Errorf("errors: %v", p.Errors())
	}
}
