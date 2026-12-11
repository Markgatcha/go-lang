package golang

import "sync"

// Session notification ergonomics (additive; interactions.go is
// unchanged by this file).
//
// A Session has no fields to spare for watchers, so per-session
// notification state lives in the package-level registry below,
// keyed by *Session and guarded by a mutex. Two kinds of watchers
// are supported:
//
//   - OnEvent callbacks, delivered events produced by Click (and,
//     after integration, automatically via notifyNewEvents).
//   - OnToolCall callbacks. Tool invocations are recorded inside
//     interactions.go (the stubTools closure and runStatement),
//     which this file cannot hook, so tool-call delivery is a
//     snapshot diff: on each flush, a callback receives every call
//     in ToolCalls() that it has not been notified about yet. With
//     the integration lines in notifyNewEvents' documentation that
//     flush runs at the end of every Click and Type step.
//
// Delivery watermarks are per callback, not one counter per
// session. Registering a callback starts it at the current end of
// the event/call log, so it never receives history from before its
// registration (no replay spam), while callbacks registered
// earlier keep their own pending events even if a new callback
// registers before the next flush. The per-session read watermark
// used by UnreadEventCount/MarkEventsRead is separate: delivery to
// a callback counts as read, and MarkEventsRead both advances the
// read watermark and drops still-pending callback delivery for
// events consumed by polling. (A single shared notified-count
// would conflate those, and a flush with no watchers would falsely
// mark everything read; see UnreadEventCount.)
//
// Callbacks run synchronously on the goroutine calling
// FlushNotifications (or Click/Type, once integrated). Watermarks
// advance under the registry lock before any callback runs and
// the lock is released before invocation, so a callback may safely
// register new watchers, flush, or interact with the session
// without deadlocking, and no event is delivered twice to the same
// callback. If a callback panics, the panic propagates to the
// flush caller and later callbacks in that batch do not run; the
// batch is not re-delivered. The registry makes watcher lists and
// watermarks race-safe; a Session itself remains a
// single-goroutine object, so concurrent Click/Type calls were
// never supported and are not made safe here.
//
// The registry retains an entry per session that has watchers (or
// a read watermark) until ReleaseNotificationState is called;
// hosts churning through many sessions should call it when a
// session is discarded.

type sessionEventWatcher struct {
	fn   func(Event)
	next int // index into Session.events of the next undelivered event
}

type sessionToolWatcher struct {
	fn   func(ToolCall)
	next int // index into Session.calls of the next undelivered call
}

type sessionExtraState struct {
	eventWatchers []sessionEventWatcher
	toolWatchers  []sessionToolWatcher
	readEvents    int // events[:readEvents] count as read (see UnreadEventCount)
}

var sessionExtras = struct {
	sync.Mutex
	bySession map[*Session]*sessionExtraState
}{
	bySession: map[*Session]*sessionExtraState{},
}

// lookupSessionExtraLocked returns the state for s, or nil.
// sessionExtras must be held.
func (s *Session) lookupSessionExtraLocked() *sessionExtraState {
	if sessionExtras.bySession == nil {
		return nil
	}
	return sessionExtras.bySession[s]
}

// sessionExtraStateLocked returns the state for s, creating an
// all-zero state (watermarks at 0, i.e. the full log is unread and
// undelivered) on first use. sessionExtras must be held.
func (s *Session) sessionExtraStateLocked() *sessionExtraState {
	if st := s.lookupSessionExtraLocked(); st != nil {
		return st
	}
	if sessionExtras.bySession == nil {
		sessionExtras.bySession = map[*Session]*sessionExtraState{}
	}
	st := &sessionExtraState{}
	sessionExtras.bySession[s] = st
	return st
}

// OnEvent registers fn to be invoked synchronously, once per
// event, for every event produced after this registration. fn
// starts at the current end of the event log: events already
// produced are not replayed to it. Multiple callbacks may be
// registered; each receives every post-registration event exactly
// once, in production order, in registration order across
// callbacks. A nil fn is ignored, as is a nil receiver.
//
// Delivery happens on FlushNotifications, or automatically at the
// end of Click/Type steps once notifyNewEvents is wired into
// interactions.go (see FlushNotifications).
func (s *Session) OnEvent(fn func(Event)) {
	if s == nil || fn == nil {
		return
	}
	sessionExtras.Lock()
	defer sessionExtras.Unlock()
	st := s.sessionExtraStateLocked()
	st.eventWatchers = append(st.eventWatchers, sessionEventWatcher{fn: fn, next: len(s.events)})
}

// OnToolCall registers fn to be invoked synchronously, once per
// tool call, for every call recorded after this registration.
// Calls are not hooked where they are recorded: delivery is a
// snapshot diff against ToolCalls() taken on each flush, so fn
// receives each new call exactly once and never any call recorded
// before it registered. A nil fn is ignored, as is a nil receiver.
//
// Delivery happens on FlushNotifications, or automatically at the
// end of Click/Type steps once notifyNewEvents is wired into
// interactions.go (see FlushNotifications).
func (s *Session) OnToolCall(fn func(ToolCall)) {
	if s == nil || fn == nil {
		return
	}
	sessionExtras.Lock()
	defer sessionExtras.Unlock()
	st := s.sessionExtraStateLocked()
	st.toolWatchers = append(st.toolWatchers, sessionToolWatcher{fn: fn, next: len(s.calls)})
}

// EventsSince returns a copy of the events at index n and beyond:
// EventsSince(len(Events())) is empty, so a caller can keep a
// length watermark between calls and read only what is new, e.g.
// EventsSince(mark) then mark = len(s.Events()). Slicing is safe:
// n below 0 is clamped to 0 (all events) and n at or beyond the
// end yields nil. Events are appended-only, so indices are stable
// for the life of the session. A nil receiver yields nil.
func (s *Session) EventsSince(n int) []Event {
	if s == nil {
		return nil
	}
	events := s.Events()
	if n < 0 {
		n = 0
	}
	if n >= len(events) {
		return nil
	}
	return append([]Event(nil), events[n:]...)
}

// MarkEventsRead marks every event produced so far as read:
// UnreadEventCount drops to 0, and any OnEvent delivery still
// pending for those events is dropped (they have been consumed by
// polling instead). Events produced later are unread until marked
// or delivered to an OnEvent callback. A nil receiver is a no-op.
func (s *Session) MarkEventsRead() {
	if s == nil {
		return
	}
	sessionExtras.Lock()
	defer sessionExtras.Unlock()
	st := s.sessionExtraStateLocked()
	if n := len(s.events); n > st.readEvents {
		st.readEvents = n
		for i := range st.eventWatchers {
			if st.eventWatchers[i].next < n {
				st.eventWatchers[i].next = n
			}
		}
	}
}

// UnreadEventCount returns how many produced events have been
// neither marked read (MarkEventsRead) nor delivered to an OnEvent
// callback. Flushing with no event watchers does not change the
// count, so a purely polling caller sees every event as unread
// until it marks them read. A nil receiver yields 0.
func (s *Session) UnreadEventCount() int {
	if s == nil {
		return 0
	}
	sessionExtras.Lock()
	defer sessionExtras.Unlock()
	read := 0
	if st := s.lookupSessionExtraLocked(); st != nil {
		read = st.readEvents
	}
	if unread := len(s.events) - read; unread > 0 {
		return unread
	}
	return 0
}

// FlushNotifications synchronously delivers every pending event to
// its OnEvent callbacks and every not-yet-notified tool call to
// its OnToolCall callbacks, advancing each callback's watermark so
// a second flush with nothing new invokes nothing. It is a no-op
// (beyond delivery) on a nil receiver.
//
// Until notifyNewEvents is wired into interactions.go, hosts must
// call FlushNotifications themselves after Click/Type to get
// callbacks fired. Integration is one call at each Click/Type
// return site in interactions.go (keeping any earlier computing of
// the return value):
//
//   - Click, @Run-failure branch: s.notifyNewEvents() before
//     return s.events[start:]
//   - Click, end: after s.result = s.parser.Feed(""), before
//     return s.events[start:]
//   - Type, bound-input path: after
//     s.result = s.parser.SetState(b.Name, value), before
//     return s.result
//   - Type, end: after s.result = s.parser.Feed(""), before
//     return s.result
//
// (Type's early not-found return needs no call: nothing ran.)
// After integration FlushNotifications is still safe to call; it
// simply delivers anything produced outside Click/Type, if any.
func (s *Session) FlushNotifications() {
	s.notifyNewEvents()
}

// notifyNewEvents is the internal flush: despite the name it
// delivers both event and tool-call diffs (see the package comment
// at the top of this file). It snapshots the logs and advances all
// watermarks under the registry lock, then invokes callbacks
// without the lock held - events first (watchers in registration
// order, each watcher's events in production order), then tool
// calls the same way. See FlushNotifications for the Click/Type
// call sites that should invoke it.
func (s *Session) notifyNewEvents() {
	if s == nil {
		return
	}
	type eventDelivery struct {
		fn      func(Event)
		pending []Event
	}
	type toolDelivery struct {
		fn      func(ToolCall)
		pending []ToolCall
	}
	var eventDeliveries []eventDelivery
	var toolDeliveries []toolDelivery

	sessionExtras.Lock()
	st := s.lookupSessionExtraLocked()
	if st == nil {
		sessionExtras.Unlock()
		return
	}
	events := append([]Event(nil), s.events...)
	calls := append([]ToolCall(nil), s.calls...)
	for i := range st.eventWatchers {
		w := &st.eventWatchers[i]
		if w.next < 0 {
			w.next = 0
		}
		if w.next < len(events) {
			eventDeliveries = append(eventDeliveries, eventDelivery{
				fn:      w.fn,
				pending: append([]Event(nil), events[w.next:]...),
			})
		}
		w.next = len(events)
	}
	if len(st.eventWatchers) > 0 && len(events) > st.readEvents {
		// Delivery to a watcher counts as read; history skipped
		// by late registration is covered by the same advance,
		// since that callback opted out of replay.
		st.readEvents = len(events)
	}
	for i := range st.toolWatchers {
		w := &st.toolWatchers[i]
		if w.next < 0 {
			w.next = 0
		}
		if w.next < len(calls) {
			toolDeliveries = append(toolDeliveries, toolDelivery{
				fn:      w.fn,
				pending: append([]ToolCall(nil), calls[w.next:]...),
			})
		}
		w.next = len(calls)
	}
	sessionExtras.Unlock()

	for _, d := range eventDeliveries {
		for _, ev := range d.pending {
			d.fn(ev)
		}
	}
	for _, d := range toolDeliveries {
		for _, c := range d.pending {
			d.fn(c)
		}
	}
}

// ReleaseNotificationState drops all watchers and the read
// watermark held for this session in the registry, so sessions a
// host has finished with do not leak registry entries. After
// release, UnreadEventCount counts the full event log again and
// previously registered callbacks receive nothing further. A nil
// receiver is a no-op. Do not call concurrently with a flush.
func (s *Session) ReleaseNotificationState() {
	if s == nil {
		return
	}
	sessionExtras.Lock()
	defer sessionExtras.Unlock()
	delete(sessionExtras.bySession, s)
}
