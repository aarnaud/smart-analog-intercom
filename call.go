package main

import (
	"github.com/rs/zerolog/log"
	"smart-analog-intercom/baresip"
	"sync"
	"time"
)

const (
	// a signal received this soon after the call started is a bounce of the
	// same button press, not a request to hang up
	toggleGuard = 5 * time.Second
	// how long to wait for baresip to report a dialed call
	dialTimeout = 10 * time.Second
	// how often the maximum duration is checked. The hang up is repeated until
	// baresip confirms that the call is closed.
	limitCheckInterval = 5 * time.Second
)

type phone interface {
	Dial(number string) error
	Hangup() error
	Play(filename string) error
}

// Call tracks what baresip is doing, from the events that it sends
type Call struct {
	phone       phone
	maxDuration time.Duration
	now         func() time.Time

	mutex    sync.Mutex
	dialedAt time.Time            // zero unless waiting for the call to show up
	open     map[string]time.Time // calls known by baresip, by id
}

func NewCall(phone phone, maxDuration time.Duration) *Call {
	return &Call{
		phone:       phone,
		maxDuration: maxDuration,
		now:         time.Now,
		open:        map[string]time.Time{},
	}
}

// startedAt returns the start of the oldest call, false if there is none.
// The mutex must be held.
func (c *Call) startedAt() (time.Time, bool) {
	var oldest time.Time
	for _, start := range c.open {
		if oldest.IsZero() || start.Before(oldest) {
			oldest = start
		}
	}
	if !oldest.IsZero() {
		return oldest, true
	}
	if !c.dialedAt.IsZero() && c.now().Sub(c.dialedAt) < dialTimeout {
		return c.dialedAt, true
	}
	return time.Time{}, false
}

func (c *Call) Toggle(number string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	start, active := c.startedAt()
	if !active {
		return c.dial(number)
	}
	if c.now().Sub(start) > toggleGuard {
		return c.hangup()
	}
	return nil
}

func (c *Call) dial(number string) error {
	log.Info().Msg("dial")
	if err := c.phone.Dial(number); err != nil {
		log.Error().Err(err).Msg("failed to dial")
		c.phone.Play("error.wav")
		return err
	}
	c.dialedAt = c.now()
	c.phone.Play("ringback.wav")
	return nil
}

func (c *Call) hangup() error {
	log.Info().Msg("hangup")
	if err := c.phone.Hangup(); err != nil {
		log.Error().Err(err).Msg("failed to hang up")
		return err
	}
	c.dialedAt = time.Time{}
	return nil
}

func (c *Call) Hangup() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.hangup()
}

func (c *Call) IsActive() bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	_, active := c.startedAt()
	return active
}

func (c *Call) Play(filename string) error {
	return c.phone.Play(filename)
}

// HandleEvent updates the state from a baresip event
func (c *Call) HandleEvent(event baresip.Event) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	switch event.Type {
	case "CALL_OUTGOING", "CALL_INCOMING", "CALL_LOCAL_SDP", "CALL_ESTABLISHED":
		c.dialedAt = time.Time{}
		if _, known := c.open[event.Id]; !known {
			c.open[event.Id] = c.now()
		}
	case "CALL_CLOSED":
		delete(c.open, event.Id)
		log.Info().Msgf("call closed: %s", event.Param)
	case baresip.EventConnected:
		// A call left by a previous run is unknown here, so neither the door
		// button nor the maximum duration would apply to it.
		c.hangup()
	case baresip.EventDisconnected:
		c.dialedAt = time.Time{}
		c.open = map[string]time.Time{}
	}
}

// enforceLimit hangs up when a call exceeds the maximum duration
func (c *Call) enforceLimit() {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if len(c.open) == 0 {
		return
	}
	start, _ := c.startedAt()
	if elapsed := c.now().Sub(start); elapsed >= c.maxDuration {
		log.Warn().Msgf("call open for %s, limit is %s", elapsed.Round(time.Second), c.maxDuration)
		c.hangup()
	}
}

// WatchLimit never returns
func (c *Call) WatchLimit() {
	for {
		time.Sleep(limitCheckInterval)
		c.enforceLimit()
	}
}
