package golang_test

import (
	"testing"

	golang "github.com/Markgatcha/go-lang"
)

const sessionExtraGoSource = "$n = 1\nroot = Stack([go])\ngo = Button(\"Go\", @ToAssistant(\"done\"))\n"

const sessionExtraRunSource = "root = Stack([c])\nt = Mutation(\"missing_tool\", {})\nc = Button(\"C\", Action([@Run(t), @ToAssistant(\"x\")]))\n"

// TestSessionOnEventFlushNotifications registers an OnEvent
// callback, clicks, and flushes via the public trigger: the
// callback must receive exactly the new event, exactly once. The
// second flush must fire nothing. (Once notifyNewEvents is wired
// into Click, delivery may already have happened during Click;
// the post-flush totals asserted here are the same either way.)
func TestSessionOnEventFlushNotifications(t *testing.T) {
	lib := golang.TerminalLibrary()
	s := golang.NewSession(lib, sessionExtraGoSource, nil)
	defer s.ReleaseNotificationState()

	var got []golang.Event
	s.OnEvent(func(ev golang.Event) { got = append(got, ev) })
	s.OnEvent(nil) // ignored; must not panic or interfere

	events := s.Click("go")
	if len(events) != 1 || events[0].Type != "continue_conversation" || events[0].Message != "done" {
		t.Fatalf("click events = %+v, want one continue_conversation done", events)
	}

	s.FlushNotifications()
	if len(got) != 1 || got[0].Type != "continue_conversation" || got[0].Message != "done" {
		t.Fatalf("callback events = %+v, want exactly the one new event", got)
	}

	s.FlushNotifications()
	if len(got) != 1 {
		t.Fatalf("after second flush callback events = %+v, want still exactly one", got)
	}

	if n := s.UnreadEventCount(); n != 0 {
		t.Fatalf("unread after delivery = %d, want 0", n)
	}
}

// TestSessionOnEventRegistrationSkipsHistoryPerCallback checks
// that a callback registered later does not replay earlier events,
// while a callback registered earlier still receives every event
// produced after its own registration (including one produced
// before the later registration but not yet flushed).
func TestSessionOnEventRegistrationSkipsHistoryPerCallback(t *testing.T) {
	lib := golang.TerminalLibrary()
	s := golang.NewSession(lib, sessionExtraGoSource, nil)
	defer s.ReleaseNotificationState()

	var early, late []golang.Event
	s.OnEvent(func(ev golang.Event) { early = append(early, ev) })
	s.Click("go")
	s.OnEvent(func(ev golang.Event) { late = append(late, ev) })
	s.Click("go")
	s.FlushNotifications()

	if len(early) != 2 {
		t.Fatalf("early callback got %d events, want 2 (one per click)", len(early))
	}
	if len(late) != 1 {
		t.Fatalf("late callback got %d events, want 1 (only the post-registration click)", len(late))
	}
}

// TestSessionEventsSinceAndUnread covers safe slicing (including
// clamping) and the read watermark with no callbacks registered:
// a flush/notify with no watchers must not mark events read.
func TestSessionEventsSinceAndUnread(t *testing.T) {
	lib := golang.TerminalLibrary()
	s := golang.NewSession(lib, sessionExtraGoSource, nil)
	defer s.ReleaseNotificationState()

	s.Click("go")
	s.Click("go")

	if got := s.EventsSince(0); len(got) != 2 {
		t.Fatalf("EventsSince(0) = %d events, want 2", len(got))
	}
	if got := s.EventsSince(1); len(got) != 1 || got[0].Message != "done" {
		t.Fatalf("EventsSince(1) = %+v, want the single second event", got)
	}
	if got := s.EventsSince(2); len(got) != 0 {
		t.Fatalf("EventsSince(2) = %d events, want 0", len(got))
	}
	if got := s.EventsSince(99); len(got) != 0 {
		t.Fatalf("EventsSince(99) = %d events, want 0", len(got))
	}
	if got := s.EventsSince(-3); len(got) != 2 {
		t.Fatalf("EventsSince(-3) = %d events, want 2 (clamped to all)", len(got))
	}

	// Returned slices are copies: mutating one must not corrupt
	// the session log.
	cp := s.EventsSince(0)
	cp[0].Message = "mutated"
	if s.Events()[0].Message == "mutated" {
		t.Fatal("EventsSince returned a live slice into the session log")
	}

	if n := s.UnreadEventCount(); n != 2 {
		t.Fatalf("unread before marking = %d, want 2", n)
	}
	s.MarkEventsRead()
	if n := s.UnreadEventCount(); n != 0 {
		t.Fatalf("unread after MarkEventsRead = %d, want 0", n)
	}

	s.Click("go")
	if n := s.UnreadEventCount(); n != 1 {
		t.Fatalf("unread after one more click = %d, want 1", n)
	}
	if got := s.EventsSince(2); len(got) != 1 {
		t.Fatalf("EventsSince(2) after third click = %d events, want 1", len(got))
	}
}

// TestSessionOnToolCallFlushNotifications checks the snapshot-diff
// delivery: a registered callback receives each recorded tool
// call exactly once, a second flush fires nothing, and a callback
// registered after a call does not replay it.
func TestSessionOnToolCallFlushNotifications(t *testing.T) {
	lib := golang.TerminalLibrary()
	tools := map[string]golang.ToolFunc{"missing_tool": nil}

	s := golang.NewSession(lib, sessionExtraRunSource, tools)
	defer s.ReleaseNotificationState()

	var calls []golang.ToolCall
	s.OnToolCall(func(c golang.ToolCall) { calls = append(calls, c) })
	s.Click("c")
	s.FlushNotifications()
	if len(calls) != 1 || calls[0].Tool != "missing_tool" {
		t.Fatalf("callback calls = %+v, want exactly one missing_tool call", calls)
	}
	s.FlushNotifications()
	if len(calls) != 1 {
		t.Fatalf("after second flush callback calls = %+v, want still exactly one", calls)
	}
	if recorded := s.ToolCalls(); len(recorded) != 1 || recorded[0].Tool != "missing_tool" {
		t.Fatalf("recorded calls = %+v, want one missing_tool call", recorded)
	}

	// Late registration: the first click's call is history and
	// must not be replayed; only the second click's call arrives.
	s2 := golang.NewSession(lib, sessionExtraRunSource, tools)
	defer s2.ReleaseNotificationState()
	s2.Click("c")
	var late []golang.ToolCall
	s2.OnToolCall(func(c golang.ToolCall) { late = append(late, c) })
	s2.Click("c")
	s2.FlushNotifications()
	if len(late) != 1 || late[0].Tool != "missing_tool" {
		t.Fatalf("late callback calls = %+v, want exactly the post-registration call", late)
	}
}

// TestSessionExtraNilSafety: every helper is a safe no-op on a nil
// session, and nil callbacks are ignored on a live one.
func TestSessionExtraNilSafety(t *testing.T) {
	var s *golang.Session
	s.OnEvent(func(golang.Event) {})
	s.OnEvent(nil)
	s.OnToolCall(func(golang.ToolCall) {})
	s.OnToolCall(nil)
	s.FlushNotifications()
	s.MarkEventsRead()
	s.ReleaseNotificationState()
	if n := s.UnreadEventCount(); n != 0 {
		t.Fatalf("nil session unread = %d, want 0", n)
	}
	if got := s.EventsSince(0); len(got) != 0 {
		t.Fatalf("nil session EventsSince(0) = %d events, want 0", len(got))
	}
}
