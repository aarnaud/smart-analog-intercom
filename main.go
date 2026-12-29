package main

import (
	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"os"
	"os/signal"
	"smart-analog-intercom/baresip"
	"smart-analog-intercom/gpiowrapper"
	mqtt_client "smart-analog-intercom/mqtt-client"
	"smart-analog-intercom/utils"
	"syscall"
	"time"
)

type Intercom struct {
	Call       *Call // nil if baresip is disabled
	Baresip    *baresip.BaresipClient
	MQTTClient *mqtt_client.Client
	GPIO       *gpiowrapper.GPIO
	Config     *utils.Config
}

func (i *Intercom) UnlockDoor() {
	if i.Config.BareSIPEnabled {
		i.Call.Play("unlockdoor.wav")
	}
	go i.GPIO.UnlockDoor(time.Second * 5)
	log.Info().Msgf("unlocking door")
}

func main() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	config := utils.GetConfig()
	intercom := &Intercom{
		Config: config,
	}

	intercom.GPIO = gpiowrapper.NewGPIO()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		log.Info().Msg("stopping")
		intercom.GPIO.Close()
		os.Exit(0)
	}()

	if config.BareSIPEnabled {
		intercom.Baresip = baresip.NewBaresipCLient(config.BareSIPHost, 4444)
		intercom.Call = NewCall(intercom.Baresip, config.MaxCallDuration)
		go intercom.Baresip.Run()
		go intercom.Call.WatchLimit()

		go func() {
			for {
				resp := <-intercom.Baresip.ResponseChan
				if !resp.Ok {
					log.Warn().Msgf("baresip command %s failed: %s", resp.Token, resp.Data)
				}
			}
		}()
		go func() {
			for {
				event := <-intercom.Baresip.EventChan
				intercom.Call.HandleEvent(event)
				intercom.GPIO.RedLight(intercom.Call.IsActive())
				if event.Type == "CALL_DTMF_START" {
					log.Info().Msgf("button %s pressed", event.Param)
					if event.Param == "5" {
						intercom.UnlockDoor()
					}
				}
			}
		}()
	}

	if config.MQTT.Enabled {
		intercom.MQTTClient = mqtt_client.NewMQTT(config)
		go intercom.MQTTClient.WatchTopicUnlock(func(client mqtt.Client, message mqtt.Message) {
			log.Info().Msgf("unlocking from MQTT")
			if intercom.Call != nil && intercom.Call.IsActive() {
				log.Info().Msgf("hangup sip call because handle by MQTT")
				intercom.Call.Hangup()
			}
			intercom.UnlockDoor()
		})

		if config.BareSIPEnabled {
			go intercom.MQTTClient.WatchTopicSound(func(client mqtt.Client, message mqtt.Message) {
				log.Info().Msgf("play %s", message.Payload())
				if err := intercom.Call.Play(string(message.Payload())); err != nil {
					log.Error().Err(err).Msgf("failed to play %s", message.Payload())
				}
			})

			go intercom.MQTTClient.WatchCallAction(func(client mqtt.Client, message mqtt.Message) {
				intercom.Call.Toggle(config.PhoneNumber)
			})
		}
	}

	go func() {
		// CallSignal loop
		for {
			<-intercom.GPIO.CallSignalChan
			log.Info().Msgf("Signal detected")
			if config.BareSIPEnabled {
				intercom.Call.Toggle(config.PhoneNumber)
			}
			if config.MQTT.Enabled {
				intercom.MQTTClient.PublishCall()
			}
		}
	}()

	// Door Unlock feedback
	go func() {
		for {
			<-intercom.GPIO.DoorReleaseChan
			if config.BareSIPEnabled && !intercom.Call.IsActive() {
				log.Info().Msgf("door unlock without signal calling")
				continue
			}
			// if the release come from this app
			if intercom.GPIO.IsDoorUnlocked() {
				log.Info().Msgf("door unlocked")
				continue
			}
			log.Info().Msgf("door unlocked from physical button, cancelling the call")
			if config.BareSIPEnabled {
				intercom.Call.Hangup()
			}

		}
	}()

	for {
		if config.BareSIPEnabled {
			<-intercom.Baresip.PingChan
		} else {
			time.Sleep(2 * time.Second)
		}
		if config.MQTT.Enabled {
			intercom.MQTTClient.PublishAvailability()
		}
		intercom.GPIO.BlinkGreen(time.Second)
	}
}
