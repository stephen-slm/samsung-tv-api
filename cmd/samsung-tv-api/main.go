package main

import (
	"errors"
	"log"
	"os"

	"github.com/stephensli/samsung-tv-api/internal/app/samsung-tv-api/helpers"
	samsungtv "github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	host := os.Getenv("SAMSUNG_TV_HOST")
	if host == "" {
		return errors.New("set SAMSUNG_TV_HOST to the TV's IP address or hostname")
	}
	config, err := helpers.LoadConfiguration()
	if err != nil {
		return err
	}

	var options []samsungtv.Option
	if fingerprint := os.Getenv("SAMSUNG_TV_CERT_SHA256"); fingerprint != "" {
		options = append(options, samsungtv.WithCertificateFingerprint(fingerprint))
	}
	tv, err := samsungtv.NewSamsungTvWebSocket(host, config.Token, 8002, 500, "Go TV Remote", true, options...)
	if err != nil {
		return err
	}
	defer tv.Disconnect()

	device, err := tv.Rest.GetDeviceInfo()
	if err != nil {
		return err
	}
	config.Token = tv.GetToken()
	config.Mac = device.Device.WifiMac
	return helpers.SaveConfiguration(&config)
}
