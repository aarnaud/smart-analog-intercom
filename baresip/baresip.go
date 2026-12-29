package baresip

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rs/zerolog/log"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	pingInterval   = 10 * time.Second
	reconnectDelay = time.Second
	writeTimeout   = 2 * time.Second
	// baresip answers every ping, so silence for this long means that the
	// connection is dead.
	readTimeout = 3 * pingInterval
	// longest message accepted from baresip
	maxMessageLen = 1 << 20

	pingToken = "ping"

	// EventDisconnected is emitted by this client, not by baresip, when the
	// connection is lost: any call state known so far is stale.
	EventDisconnected = "CLIENT_DISCONNECTED"
	// EventConnected is emitted by this client when the connection is up.
	EventConnected = "CLIENT_CONNECTED"
)

var errNotConnected = errors.New("not connected to baresip")

type BaresipClient struct {
	Addr         string
	PingChan     chan Response
	ResponseChan chan Response
	EventChan    chan Event

	mutex sync.Mutex // protects conn and serializes writes
	conn  net.Conn
}

type Event struct {
	Event      bool   `json:"event"`
	Type       string `json:"type"`
	Class      string `json:"class"`
	Accountaor string `json:"accountaor"`
	Direction  string `json:"direction"`
	Peeruri    string `json:"peeruri"`
	Id         string `json:"id"`
	Param      string `json:"param"`
}

type Command struct {
	Command string `json:"command"`
	Params  string `json:"params"`
	Token   string `json:"token"`
}

type Response struct {
	Response bool   `json:"response"`
	Ok       bool   `json:"ok"`
	Data     string `json:"data"`
	Token    string `json:"token"`
}

// NewBaresipCLient returns immediately. The connection is established, and
// re-established when lost, by Run.
func NewBaresipCLient(addr string, port int) *BaresipClient {
	return &BaresipClient{
		Addr:         net.JoinHostPort(addr, strconv.Itoa(port)),
		PingChan:     make(chan Response, 2),
		ResponseChan: make(chan Response, 10),
		EventChan:    make(chan Event, 10),
	}
}

// Run keeps the client connected and dispatches what baresip sends. It never
// returns.
func (b *BaresipClient) Run() {
	failing := false
	for {
		conn, err := net.DialTimeout("tcp", b.Addr, writeTimeout)
		if err != nil {
			if !failing {
				log.Err(err).Msg("failed to connect to baresip, retrying every second")
			}
			failing = true
			time.Sleep(reconnectDelay)
			continue
		}
		failing = false
		log.Info().Msg("connected to baresip")
		b.setConn(conn)
		b.EventChan <- Event{Event: true, Type: EventConnected}

		done := make(chan struct{})
		go b.keepActive(done)
		err = b.readLoop(conn)
		close(done)

		b.setConn(nil)
		conn.Close()
		log.Warn().Err(err).Msg("connection to baresip lost, reconnecting")
		b.EventChan <- Event{Event: true, Type: EventDisconnected}
		time.Sleep(reconnectDelay)
	}
}

func (b *BaresipClient) setConn(conn net.Conn) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.conn = conn
}

func (b *BaresipClient) keepActive(done <-chan struct{}) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		if err := b.send(Command{Command: "reginfo", Token: pingToken}); err != nil {
			log.Err(err).Msg("failed to ping baresip")
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

// readMessage reads one netstring: "<length>:<payload>,"
func readMessage(r *bufio.Reader) ([]byte, error) {
	header, err := r.ReadString(':')
	if err != nil {
		return nil, err
	}
	length, err := strconv.Atoi(strings.TrimSuffix(header, ":"))
	if err != nil || length < 0 || length > maxMessageLen {
		return nil, fmt.Errorf("invalid message length %q", header)
	}
	payload := make([]byte, length+1)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}
	if payload[length] != ',' {
		return nil, errors.New("message is not terminated by a comma")
	}
	return payload[:length], nil
}

func (b *BaresipClient) readLoop(conn net.Conn) error {
	reader := bufio.NewReader(conn)
	for {
		if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			return err
		}
		msg, err := readMessage(reader)
		if err != nil {
			return err
		}
		b.dispatch(msg)
	}
}

func (b *BaresipClient) dispatch(msg []byte) {
	var response Response
	if err := json.Unmarshal(msg, &response); err == nil && response.Response {
		log.Debug().Msgf("%v", response)
		out := b.ResponseChan
		if response.Token == pingToken {
			out = b.PingChan
		}
		// Events must keep flowing even if nobody consumes the responses
		select {
		case out <- response:
		default:
		}
		return
	}
	var event Event
	if err := json.Unmarshal(msg, &event); err != nil {
		log.Error().Err(err).Msgf("failed to unmarshall - %s", msg)
		return
	}
	log.Debug().Msgf("%v", event)
	b.EventChan <- event
}

func (b *BaresipClient) send(cmd Command) error {
	rawCmd, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.conn == nil {
		return errNotConnected
	}
	if err := b.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(b.conn, "%d:%s,", len(rawCmd), rawCmd); err != nil {
		// makes readLoop return, and so Run reconnect
		b.conn.Close()
		return err
	}
	return nil
}

func (b *BaresipClient) Dial(number string) error {
	return b.send(Command{Command: "dial", Params: number, Token: "dial"})
}

// Hangup terminates every call
func (b *BaresipClient) Hangup() error {
	return b.send(Command{Command: "hangupall", Token: "hangup"})
}

func (b *BaresipClient) Play(filename string) error {
	return b.send(Command{Command: "play", Params: filename, Token: fmt.Sprintf("play_%s", filename)})
}
