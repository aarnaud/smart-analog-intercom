package gpiowrapper

import (
	"fmt"
	"github.com/rs/zerolog/log"
	"github.com/warthog618/go-gpiocdev"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	consumer = "smart-analog-intercom"
	// the main GPIO controller is named pinctrl-bcm2835, pinctrl-bcm2711, ...
	chipLabelPrefix = "pinctrl-bcm"
	// a press generates a burst of edges: report only one per interval
	signalInterval = 2 * time.Second
	// the feedback line can bounce when the relay is released
	unlockSettleTime = 500 * time.Millisecond
)

type GPIO struct {
	IsPresent       bool
	CallSignalPin   int
	DoorReleasePin  int
	DoorFeedbackPin int
	GreenLightPin   int
	RedLightPin     int
	CallSignalChan  chan bool
	DoorReleaseChan chan bool

	doorRelease  *gpiocdev.Line
	greenLight   *gpiocdev.Line
	redLight     *gpiocdev.Line
	callSignal   *gpiocdev.Line
	doorFeedback *gpiocdev.Line

	doorMutex    sync.Mutex
	doorUnlocked atomic.Bool
}

func NewGPIO() *GPIO {
	gpio := &GPIO{
		CallSignalPin:   27,
		DoorReleasePin:  17,
		DoorFeedbackPin: 4,
		GreenLightPin:   23,
		RedLightPin:     24,
		CallSignalChan:  make(chan bool, 1),
		DoorReleaseChan: make(chan bool, 1),
	}
	if err := gpio.configure(); err != nil {
		// Without GPIO the intercom is useless, but allow to run on a PC
		if strings.HasPrefix(runtime.GOARCH, "arm") {
			log.Fatal().Err(err).Msg("failed to configure GPIO")
		}
		log.Error().Err(err).Msg("failed to configure GPIO, running without it")
		return gpio
	}
	gpio.IsPresent = true
	return gpio
}

func findChip() (string, error) {
	for _, name := range gpiocdev.Chips() {
		chip, err := gpiocdev.NewChip(name)
		if err != nil {
			log.Warn().Err(err).Msgf("failed to open %s", name)
			continue
		}
		label := chip.Label
		chip.Close()
		if strings.HasPrefix(label, chipLabelPrefix) {
			return name, nil
		}
	}
	return "", fmt.Errorf("no GPIO chip labelled %s*", chipLabelPrefix)
}

func (g *GPIO) configure() error {
	chip, err := findChip()
	if err != nil {
		return err
	}
	request := func(line **gpiocdev.Line, pin int, options ...gpiocdev.LineReqOption) {
		if err != nil {
			return
		}
		options = append(options, gpiocdev.WithConsumer(consumer))
		if *line, err = gpiocdev.RequestLine(chip, pin, options...); err != nil {
			err = fmt.Errorf("GPIO %d: %w", pin, err)
		}
	}
	// First: an output keeps its value when the process dies, so this locks
	// the door again if the previous process was killed while unlocking.
	request(&g.doorRelease, g.DoorReleasePin, gpiocdev.AsOutput(0))
	request(&g.greenLight, g.GreenLightPin, gpiocdev.AsOutput(0))
	request(&g.redLight, g.RedLightPin, gpiocdev.AsOutput(0))
	request(&g.callSignal, g.CallSignalPin, gpiocdev.WithPullUp, gpiocdev.WithFallingEdge,
		gpiocdev.WithEventHandler(notify(g.CallSignalChan)))
	request(&g.doorFeedback, g.DoorFeedbackPin, gpiocdev.AsInput, gpiocdev.WithFallingEdge,
		gpiocdev.WithEventHandler(notify(g.DoorReleaseChan)))
	return err
}

// notify returns a handler that signals out at most once per signalInterval.
// The handler is always called from the same goroutine.
func notify(out chan<- bool) gpiocdev.EventHandler {
	var last time.Duration
	seen := false
	return func(event gpiocdev.LineEvent) {
		if seen && event.Timestamp-last < signalInterval {
			return
		}
		seen, last = true, event.Timestamp
		select {
		case out <- true:
		default: // the previous one is still pending
		}
	}
}

func setLine(line *gpiocdev.Line, value int) error {
	err := line.SetValue(value)
	if err != nil {
		log.Error().Err(err).Msgf("failed to set GPIO %d", line.Offset())
	}
	return err
}

func (g *GPIO) BlinkGreen(dur time.Duration) {
	if !g.IsPresent {
		return
	}
	setLine(g.greenLight, 1)
	time.Sleep(dur)
	setLine(g.greenLight, 0)
}

func (g *GPIO) RedLight(value bool) {
	if !g.IsPresent {
		return
	}
	if value {
		setLine(g.redLight, 1)
	} else {
		setLine(g.redLight, 0)
	}
}

// IsDoorUnlocked reports whether the door is being released by this app
func (g *GPIO) IsDoorUnlocked() bool {
	return g.doorUnlocked.Load()
}

func (g *GPIO) UnlockDoor(dur time.Duration) {
	if !g.IsPresent {
		return
	}
	g.doorMutex.Lock()
	defer g.doorMutex.Unlock()
	g.doorUnlocked.Store(true)
	defer g.doorUnlocked.Store(false)
	setLine(g.doorRelease, 1)
	time.Sleep(dur)
	if err := setLine(g.doorRelease, 0); err != nil {
		// Never leave the door open: the service restarts and locks it
		log.Fatal().Err(err).Msg("failed to lock the door")
	}
	time.Sleep(unlockSettleTime)
}

// Close locks the door and turns the lights off
func (g *GPIO) Close() {
	if !g.IsPresent {
		return
	}
	setLine(g.doorRelease, 0)
	setLine(g.greenLight, 0)
	setLine(g.redLight, 0)
}
