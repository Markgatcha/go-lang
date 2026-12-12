package golang

import (
	"fmt"
	"strings"
	"testing"
)

func buttonStack(n int) *Result {
	var src strings.Builder
	src.WriteString("root = Stack([")
	for i := range n {
		if i > 0 {
			src.WriteByte(',')
		}
		fmt.Fprintf(&src, "b%d", i)
	}
	src.WriteString("])\n")
	for i := range n {
		fmt.Fprintf(&src, "b%d = Button(\"Item %d\", @ToAssistant(\"%d\"))\n", i, i, i)
	}
	return Parse(src.String(), TerminalLibrary())
}

func TestHitMapPreservesANSIAndLargeIndices(t *testing.T) {
	result := buttonStack(260)
	lines, spans := computeHitMap(result, 52, true, 0)
	if len(spans) != 260 || spans[259].elem.ID != "b259" {
		t.Fatalf("missing final button, got %d spans", len(spans))
	}
	if strings.Join(lines, "\n") != NewRenderer(52, true, WithFocusIndex(0)).Render(result) {
		t.Fatal("hit map changed rendered text")
	}
}

func TestHitMapDoesNotConsumeColors(t *testing.T) {
	// Color index 84 is also a valid button index in this layout.
	result := buttonStack(90)
	metric := Parse("root = Metric(\"Visits\", 42, \"+4%\")\n", TerminalLibrary())
	children := anyList(result.Root.Get("children"))
	result.Root.Props.Set("children", append([]any{metric.Root}, children...))
	lines, spans := computeHitMap(result, 52, true, 0)
	if len(spans) != 90 || strings.Join(lines, "\n") != NewRenderer(52, true, WithFocusIndex(0)).Render(result) {
		t.Fatalf("color was consumed or interpreted as a click target: %q %+v", lines, spans)
	}
}

func BenchmarkHitMap100Buttons(b *testing.B) {
	result := buttonStack(100)
	b.ReportAllocs()
	for b.Loop() {
		computeHitMap(result, 72, true, 3)
	}
}

func BenchmarkSessionNotifyLongHistory(b *testing.B) {
	s := &Session{events: make([]Event, 10000)}
	s.OnEvent(func(Event) {})
	defer s.ReleaseNotificationState()
	b.ReportAllocs()
	for b.Loop() {
		s.FlushNotifications()
	}
}
