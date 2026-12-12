package golang

import "sync"

// Notification state belongs to the session so dropping a session also
// releases its callbacks. Advance each watcher's cursor before calling
// user code, which can register watchers or flush again. As with the
// rest of Session, serialize edits to the program and its event logs.
type sessionEventWatcher struct {
	fn   func(Event)
	next int // index into Session.events of the next undelivered event
}

type sessionToolWatcher struct {
	fn   func(ToolCall)
	next int // index into Session.calls of the next undelivered call
}

type sessionExtraState struct {
	mu            sync.Mutex
	eventWatchers []sessionEventWatcher
	toolWatchers  []sessionToolWatcher
	readEvents    int // events[:readEvents] count as read (see UnreadEventCount)
}

// OnEvent registers fn to be invoked synchronously, once per
// event, for every event produced after this registration. fn
// starts at the current end of the event log: events already
// produced are not replayed to it. Multiple callbacks may be
// registered; each receives every post-registration event exactly
// once, in production order, in registration order across
// callbacks. A nil fn is ignored, as is a nil receiver.
//
// Click and Type flush new notifications automatically.
func (s *Session) OnEvent(fn func(Event)) {
	if s == nil || fn == nil {
		return
	}
	st := &s.notifications
	st.mu.Lock()
	defer st.mu.Unlock()
	st.eventWatchers = append(st.eventWatchers, sessionEventWatcher{fn: fn, next: len(s.events)})
}

// OnToolCall registers fn to be invoked synchronously, once per
// tool call, for every call recorded after this registration.
// A nil fn is ignored, as is a nil receiver.
func (s *Session) OnToolCall(fn func(ToolCall)) {
	if s == nil || fn == nil {
		return
	}
	st := &s.notifications
	st.mu.Lock()
	defer st.mu.Unlock()
	st.toolWatchers = append(st.toolWatchers, sessionToolWatcher{fn: fn, next: len(s.calls)})
}

// EventsSince returns a copy of the events starting at index n. Advance
// the index by the number returned to poll without copying older events.
// Negative indices start at zero. A nil receiver yields nil.
func (s *Session) EventsSince(n int) []Event {
	if s == nil || n >= len(s.events) {
		return nil
	}
	return append([]Event(nil), s.events[max(0, n):]...)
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
	st := &s.notifications
	st.mu.Lock()
	defer st.mu.Unlock()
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
	s.notifications.mu.Lock()
	defer s.notifications.mu.Unlock()
	return max(0, len(s.events)-s.notifications.readEvents)
}

// FlushNotifications delivers pending events, then tool calls, in watcher
// registration order. Click and Type also flush automatically.
func (s *Session) FlushNotifications() {
	s.notifyNewEvents()
}

// Snapshot only the unread suffix for each watcher. Release the lock
// before invoking callbacks so a callback may interact with the session.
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

	st := &s.notifications
	st.mu.Lock()
	events, calls := s.events, s.calls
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
	st.mu.Unlock()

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

// ReleaseNotificationState clears this session's watchers and marks all
// events unread. It is optional when discarding the session.
func (s *Session) ReleaseNotificationState() {
	if s == nil {
		return
	}
	st := &s.notifications
	st.mu.Lock()
	defer st.mu.Unlock()
	st.eventWatchers = nil
	st.toolWatchers = nil
	st.readEvents = 0
}
