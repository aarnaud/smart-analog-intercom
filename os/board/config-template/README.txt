SMART ANALOG INTERCOM - SETTINGS

Copy each *.example file without the ".example" suffix, then edit it.
The settings are read at boot. This partition is not written by the device,
so keep a copy of these files. An update keeps them, flashing a new image does not.

  system.conf          time zone, remote logs, diagnostics
  wpa_supplicant.conf  Wi-Fi
  accounts             SIP account
  intercom.yaml        phone number, MQTT
  authorized_keys      SSH public keys allowed to log in as root.
                       Without this file, SSH is disabled.
  sounds/              additional sounds
  asound.state         optional, sound card mixer levels
  contacts             optional, baresip contacts

These files contain passwords in clear: keep the card and the copies safe.
