package golang

import (
	"strconv"
	"strings"
)

// The error codes of language.md, section 8.3.
const (
	errUnknownComponent = "unknown-component"
	errTypeMismatch     = "type-mismatch"
	errMissingRequired  = "missing-required"
	errNullRequired     = "null-required"
	errExcessArgs       = "excess-args"
	errUnknownFunction  = "unknown-function"
	errInlineReserved   = "inline-reserved"
	errQueryCycle       = "query-cycle"
	errNoRoot           = "no-root"
	errRuntime          = "runtime-error"
)

// Error is one problem found in a program (language.md, section 8.3). Its
// message reads the same in every client, so a host can show it, or send it
// back to the model for a correction.
type Error struct {
	// Code is the kind of problem: unknown-component, type-mismatch,
	// missing-required, null-required, excess-args, unknown-function,
	// inline-reserved, query-cycle, no-root or runtime-error.
	Code string
	// Message is the human-readable report.
	Message string
	// Component is the component, function or action the error is about.
	Component string
	// Path is the JSON pointer of the prop or field at fault, and "" when
	// there is none.
	Path string
	// Statement is the id of the statement the error was found in.
	Statement string
	// Severity is "warning" for an error that leaves a usable result, and
	// "" otherwise.
	Severity string
	// Source is "parser" for an error found while reading the program and
	// "runtime" for one found when a value is computed, such as a function
	// argument that is only known at run time.
	Source string
	// Hint says how to fix the problem.
	Hint string
}

// issue is what the evaluator hands to report: the parts of an error that
// vary. The message and the hint come from the templates above.
type issue struct {
	code      string
	component string
	path      string
	expected  string // type-mismatch
	actual    string // type-mismatch
	declared  int    // excess-args
	got       int    // excess-args
	reason    string // no-root: missing, not-component or fallback
	cycle     []string
	params    []Prop // the signature a missing or null required prop is in
	available []string
	source    string
	statement string
}

// quote wraps text in double quotes the way the reference messages do.
func quote(s string) string { return "\"" + s + "\"" }

// build assembles an error from the parts of an issue: the message and
// the hint come from the templates.
func (e *evaluator) build(in issue) Error {
	err := Error{Code: in.code, Component: in.component, Path: in.path, Source: in.source}
	if err.Source == "" {
		err.Source = "parser"
	}
	err.Statement = in.statement
	if err.Statement == "" {
		err.Statement = e.current
	}
	switch in.code {
	case errTypeMismatch:
		err.Message = "field " + quote(in.path) + " expects " + in.expected + " but got " + in.actual
	case errMissingRequired:
		err.Message = "missing required field " + quote(in.path) + withSignature(in.component, in.params)
		if len(in.params) > 0 {
			err.Hint = signatureHint(in.component, in.params)
		}
	case errNullRequired:
		err.Message = "required field " + quote(in.path) + " cannot be null" + withSignature(in.component, in.params)
		if len(in.params) > 0 {
			err.Hint = signatureHint(in.component, in.params)
		}
	case errUnknownComponent:
		err.Message = "Unknown component " + quote(in.component) + " — not found in catalog or builtins"
		if len(in.available) > 0 {
			err.Hint = "Available components: " + strings.Join(in.available, ", ")
			err.Message += ". " + err.Hint
		}
	case errInlineReserved:
		err.Message = in.component + "() must be declared as a top-level statement, not used inline as a value"
		err.Hint = "Declare as a top-level statement: myVar = " + in.component + "(...)"
	case errExcessArgs:
		err.Message = in.component + " takes " + strconv.Itoa(in.declared) + " arg(s), got " + strconv.Itoa(in.got) +
			" (" + strconv.Itoa(in.got-in.declared) + " excess dropped)"
	case errUnknownFunction:
		err.Message = "Unknown function \"@" + in.component + "\": not a built-in or action step. The call evaluates to null"
	case errQueryCycle:
		err.Message = "Queries " + strings.Join(in.cycle, ", ") +
			" read each other's results, so none of them can run first. They do not run"
	case errNoRoot:
		switch in.reason {
		case "not-component":
			err.Message = "root does not evaluate to a component"
		case "fallback":
			err.Message = "No root statement. Rendering the first statement that calls the root component " + in.component
			err.Severity = "warning"
		default:
			// A library without a root component has nothing to name.
			if in.component == "" {
				err.Message = "No root statement"
			} else {
				err.Message = "No root statement, and no statement calls the root component " + in.component
			}
		}
	case errRuntime:
		if in.component != "" {
			err.Message = "@" + in.component + " failed at run time"
		} else {
			err.Message = "A host tool/function failed at run time"
		}
	}
	if err.Message == "" {
		if in.component != "" {
			err.Message = in.component + ": invalid program (" + in.code + ")"
		} else {
			err.Message = "Invalid program (" + in.code + ")"
		}
	}
	if err.Hint == "" {
		err.Hint = hintForCode(in)
	}
	if err.Hint == "" {
		err.Hint = "Fix the problem named in the message (code " + in.code + ") and re-check the statement."
	}
	return err
}

// hintForCode gives every error code a default, actionable hint when
// the specific reporting site did not provide a better one.
func hintForCode(in issue) string {
	switch in.code {
	case errTypeMismatch:
		return "Fix the value type for this field, or convert it (for example append + \"\" to stringify a number)."
	case errMissingRequired, errNullRequired:
		return "Provide a non-null value for this required prop; the message names the field (and the signature, when known)."
	case errUnknownComponent:
		return "Check the component name, or add it to the library spec (LoadLibrary / DefineComponent); Library.Prompt() lists what exists."
	case errExcessArgs:
		return "Remove the extra positional arguments; the declared parameters are listed in the component/function signature."
	case errUnknownFunction:
		return "Define the function in the library spec or register it with WithFunctions; check the @ name."
	case errInlineReserved:
		return "Declare it as a top-level statement instead of a value: myVar = " + in.component + "(...)"
	case errQueryCycle:
		return "Break the cycle: a query's arguments must not read another query that (transitively) reads it."
	case errNoRoot:
		return "Add a root statement, e.g. root = Stack([...]), referencing the components to render."
	case errRuntime:
		return "A host tool/function failed or panicked. Check its registration (WithTools/WithFunctions); queries fall back to their declared defaults."
	}
	return ""
}

// report records an error against the statement being evaluated.
func (e *evaluator) report(in issue) {
	err := e.build(in)
	// The same expression can be evaluated more than once, when a
	// statement's value was not shared or a template runs per item; its
	// error is reported once.
	key := errorKey{code: in.code, statement: err.Statement, component: in.component, path: in.path}
	if e.seenErrs[key] {
		return
	}
	e.seenErrs[key] = true
	e.errs = append(e.errs, err)
}

// runtimeError records a problem found while computing a value: a library
// call whose arguments, known only at run time, fail its schema.
func (e *evaluator) runtimeError(in issue) {
	err := e.build(in)
	err.Source, err.Code = "runtime", errRuntime
	err.Message = "@" + e.callName + ": " + err.Message
	e.errs = append(e.errs, err)
}

// thrown records a host function that panicked.
func (e *evaluator) thrown(call, detail string) {
	e.errs = append(e.errs, Error{
		Code: errRuntime, Source: "runtime", Component: call, Statement: e.current,
		Message: "@" + call + " threw: " + detail,
		Hint:    hintForCode(issue{code: errRuntime, component: call}),
	})
}

// withSignature renders " — signature: Metric(label*: string, value*: number)"
// when the component's props are known.
func withSignature(component string, params []Prop) string {
	if params == nil {
		return ""
	}
	return " — signature: " + paramsSignature(component, params)
}

// signatureHint names the component's props for a correction.
func signatureHint(component string, params []Prop) string {
	var b strings.Builder
	b.WriteString("Signature: ")
	b.WriteString(component)
	b.WriteByte('(')
	for i, p := range params {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.Name)
		if p.Required {
			b.WriteByte('*')
		}
	}
	b.WriteString(") — * marks required")
	return b.String()
}

// schemaLabel is the type a signature shows for a prop, and "" when its
// schema names none.
func (p *Prop) schemaLabel() string {
	if p.Schema == nil {
		return ""
	}
	return p.Schema.Label
}

// paramsSignature renders a typed signature such as
// `Header(title*: string, variant: "a"|"b")`, with * marking the required
// props, so a model can see which argument it left out.
func paramsSignature(component string, params []Prop) string {
	var b strings.Builder
	b.WriteString(component)
	b.WriteByte('(')
	for i, p := range params {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.Name)
		if p.Required {
			b.WriteByte('*')
		}
		if label := p.schemaLabel(); label != "" {
			b.WriteString(": ")
			b.WriteString(label)
		}
	}
	b.WriteByte(')')
	return b.String()
}
