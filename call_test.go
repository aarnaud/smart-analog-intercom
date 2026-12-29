package main

import (
	"errors"
	"smart-analog-intercom/baresip"
	"testing"
	"time"
)

type fakePhone struct {
	dials, hangups int
	err            error
}

func (f *fakePhone) Dial(string) error { f.dials++; return f.err }
func (f *fakePhone) Hangup() error     { f.hangups++; return f.err }
func (f *fakePhone) Play(string) error { return f.err }

func newTestCall() (*Call, *fakePhone, func(time.Duration)) {
	phone := &fakePhone{}
	call := NewCall(phone, 5*time.Minute)
	now := time.Unix(1000, 0)
	call.now = func() time.Time { return now }
	return call, phone, func(d time.Duration) { now = now.Add(d) }
}

func event(kind, id string) baresip.Event { return baresip.Event{Event: true, Type: kind, Id: id} }

func expect(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %d, want %d", what, got, want)
	}
}

func TestToggle(t *testing.T) {
	call, phone, sleep := newTestCall()
	call.Toggle("1")
	expect(t, "dials", phone.dials, 1)
	call.HandleEvent(event("CALL_OUTGOING", "a"))
	sleep(2 * time.Second)
	call.Toggle("1")
	expect(t, "hangups on bounce", phone.hangups, 0)
	sleep(4 * time.Second)
	call.Toggle("1")
	expect(t, "hangups", phone.hangups, 1)
	call.HandleEvent(event("CALL_CLOSED", "a"))
	call.Toggle("1")
	expect(t, "dials after close", phone.dials, 2)
}

func TestLimitRepeatsUntilClosed(t *testing.T) {
	call, phone, sleep := newTestCall()
	call.Toggle("1")
	call.HandleEvent(event("CALL_OUTGOING", "a"))
	sleep(4 * time.Minute)
	call.HandleEvent(event("CALL_ESTABLISHED", "a")) // must not restart the clock
	call.enforceLimit()
	expect(t, "hangups before limit", phone.hangups, 0)
	sleep(time.Minute)
	call.enforceLimit()
	call.enforceLimit()
	expect(t, "hangups after limit", phone.hangups, 2)
	call.HandleEvent(event("CALL_CLOSED", "a"))
	call.enforceLimit()
	expect(t, "hangups once closed", phone.hangups, 2)
}

func TestLateCloseOfPreviousCall(t *testing.T) {
	call, _, _ := newTestCall()
	call.HandleEvent(event("CALL_OUTGOING", "a"))
	call.HandleEvent(event("CALL_OUTGOING", "b"))
	call.HandleEvent(event("CALL_CLOSED", "a"))
	if !call.IsActive() {
		t.Fatal("call b must still be active")
	}
}

func TestDialWithoutAnswerExpires(t *testing.T) {
	call, phone, sleep := newTestCall()
	call.Toggle("1")
	if !call.IsActive() {
		t.Fatal("must be active while dialing")
	}
	sleep(dialTimeout)
	call.Toggle("1")
	expect(t, "dials", phone.dials, 2)
}

func TestDialFailureDoesNotBlockNextPress(t *testing.T) {
	call, phone, _ := newTestCall()
	phone.err = errors.New("down")
	call.Toggle("1")
	phone.err = nil
	call.Toggle("1")
	expect(t, "dials", phone.dials, 2)
}

func TestDisconnectResetsState(t *testing.T) {
	call, phone, _ := newTestCall()
	call.HandleEvent(event("CALL_ESTABLISHED", "a"))
	call.HandleEvent(event(baresip.EventDisconnected, ""))
	if call.IsActive() {
		t.Fatal("call must be gone")
	}
	call.HandleEvent(event(baresip.EventConnected, ""))
	expect(t, "hangups of leftovers", phone.hangups, 1)
}
