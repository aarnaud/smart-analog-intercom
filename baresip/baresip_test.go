package baresip

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func accept(t *testing.T, l net.Listener) (net.Conn, *bufio.Reader) {
	t.Helper()
	l.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	return conn, bufio.NewReader(conn)
}

func nextEvent(t *testing.T, b *BaresipClient, want string) Event {
	t.Helper()
	select {
	case e := <-b.EventChan:
		if e.Type != want {
			t.Fatalf("got event %s, want %s", e.Type, want)
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatalf("no event, want %s", want)
	}
	return Event{}
}

func nextCommand(t *testing.T, r *bufio.Reader) Command {
	t.Helper()
	msg, err := readMessage(r)
	if err != nil {
		t.Fatal(err)
	}
	var cmd Command
	if err := json.Unmarshal(msg, &cmd); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestReconnect(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	b := NewBaresipCLient("127.0.0.1", l.Addr().(*net.TCPAddr).Port)
	if err := b.Dial("1"); err == nil {
		t.Fatal("dial must fail when not connected")
	}
	go b.Run()

	dtmf := `{"event":true,"type":"CALL_DTMF_START","param":"5"}`
	for i := 0; i < 2; i++ {
		conn, r := accept(t, l)
		nextEvent(t, b, EventConnected)
		if cmd := nextCommand(t, r); cmd.Command != "reginfo" {
			t.Fatalf("got %v, want a ping", cmd)
		}
		// split in two writes, with a multi-byte payload before
		msg := fmt.Sprintf("%d:%s,", len(dtmf), dtmf)
		uri := `{"event":true,"type":"OTHER","peeruri":"é:{"}`
		fmt.Fprintf(conn, "%d:%s,%s", len(uri), uri, msg[:10])
		time.Sleep(20 * time.Millisecond)
		fmt.Fprint(conn, msg[10:])
		nextEvent(t, b, "OTHER")
		if e := nextEvent(t, b, "CALL_DTMF_START"); e.Param != "5" {
			t.Fatalf("got param %q", e.Param)
		}
		if err := b.Dial("42"); err != nil {
			t.Fatal(err)
		}
		if cmd := nextCommand(t, r); cmd.Command != "dial" || cmd.Params != "42" {
			t.Fatalf("got %v", cmd)
		}
		conn.Close()
		nextEvent(t, b, EventDisconnected)
	}
}

func TestReadMessageRejectsGarbage(t *testing.T) {
	for _, in := range []string{"x:{},", "-1:,", "99999999999:{}", "2:{}x", "5:{}"} {
		if msg, err := readMessage(bufio.NewReader(strings.NewReader(in))); err == nil {
			t.Errorf("%q: got %q, want an error", in, msg)
		}
	}
}
