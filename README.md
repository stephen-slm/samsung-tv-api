# Samsung Smart TV API

Go library for controlling compatible Samsung Smart TVs over a local network. It uses the TV's WebSocket remote, REST API, and optional UPnP services. No SmartThings account is required.

## Install

The current source requires Go 1.27.5 or newer. To use the current API from another Go module:

```sh
go get github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api@main
```

The quick start uses the constructor that returns `(*SamsungTvClient, error)`. Older tagged releases use a single return value.

## Quick start

Turn on the TV and connect it to the same local network as your computer. Set `SAMSUNG_TV_HOST` to the TV's IP address or hostname, without a port. Leave `SAMSUNG_TV_TOKEN` unset for the first connection and approve the pairing prompt on the TV if one appears. Pairing times out after 30 seconds.

```go
package main

import (
	"fmt"
	"log"
	"os"

	samsungtv "github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api"
)

func main() {
	host := os.Getenv("SAMSUNG_TV_HOST")
	if host == "" {
		log.Fatal("set SAMSUNG_TV_HOST to the TV's IP address or hostname")
	}

	var options []samsungtv.Option
	if fingerprint := os.Getenv("SAMSUNG_TV_CERT_SHA256"); fingerprint != "" {
		options = append(options, samsungtv.WithCertificateFingerprint(fingerprint))
	}
	tv, err := samsungtv.NewSamsungTvWebSocket(host, os.Getenv("SAMSUNG_TV_TOKEN"), 8002, 2, "Go TV Remote", true, options...)
	if err != nil {
		log.Print(err)
		return
	}
	defer tv.Disconnect()

	device, err := tv.Rest.GetDeviceInfo()
	if err != nil {
		log.Print(err)
		return
	}
	fmt.Printf("%s (%s)\n", device.Device.Name, device.Device.ModelName)
}
```

After successful pairing, store the non-empty token from `tv.GetToken()` securely and pass it to the constructor on subsequent runs. Don't log or commit the token. The fourth argument is the delay between key presses in milliseconds. Pass `false` for `autoConnect` to create the client without opening the WebSocket, then call `ConnectionSetup()` when ready.

### TLS and self-signed TVs

On port `8002`, both REST and WebSocket verify the TV certificate against your system trust store by default. For a self-signed TV, set `SAMSUNG_TV_CERT_SHA256` to its leaf certificate's SHA-256 fingerprint: 64 hexadecimal digits without colons. Use a trusted copy of the TV certificate to calculate the fingerprint; don't use one obtained from an unverified connection. The client rejects any different certificate, so update the pin from a trusted copy if the TV certificate changes.

Port `8001` uses plaintext and does not send the pairing token. Use it only on a trusted LAN. Do not expose either port to the internet.

### Run the bundled command

From the checkout, set `SAMSUNG_TV_HOST` and, if needed, `SAMSUNG_TV_CERT_SHA256`, then run `go run ./cmd/samsung-tv-api`. It saves the pairing token and MAC address in `.samsung-remote-tv.json` in the working directory. On Unix, the file is private to the owner (`0600`), and older files are tightened when opened. The example's `SAMSUNG_TV_TOKEN` variable is not needed by this command.

## API overview

| Interface | Operations |
| --- | --- |
| `tv.Websocket` | `SendClick`, `SendKey`, `HoldKey`, `ChangeChannel`, `MoveCursor`, `Power`, `PowerOff`, `PowerOn`, `OpenBrowser`, `GetApplicationsList`, `RunApplication` |
| `tv.Rest` | `GetDeviceInfo`, `GetApplicationStatus`, `RunApplication`, `CloseApplication`, `InstallApplication` |
| `tv.Upnp` | `GetCurrentVolume`, `SetVolume`, `GetCurrentMuteStatus`, `SetCurrentMedia`, `PlayCurrentMedia` |
| Package function | `WakeOnLan(mac)` |

See the [remote key codes](docs/KEY_CODES.md) for `SendClick`, `SendKey`, and `HoldKey`. `Power()` toggles power; the discrete `PowerOn()` and `PowerOff()` keys are model-dependent. To wake a TV that supports Wake-on-LAN, send the magic packet to its network interface's MAC address, then wait for the TV to come online before opening a WebSocket. A successful send does not confirm that the TV woke up.

## Supported TVs

Start with Samsung Tizen Smart TVs from **2016 onward**. Compatibility depends on the exact model, region, firmware, and the feature you need; the project does not maintain a hardware-tested model list. Older TVs that require a legacy remote protocol instead of the WebSocket API are not supported.

| Feature | What the TV must support |
| --- | --- |
| Remote keys | The local `samsung.remote.control` WebSocket endpoint on port `8002` (TLS) or `8001` (plaintext). The TV may require on-screen approval. |
| Device and application info | The local `/api/v2/` REST API. Application operations are model-dependent; some newer TVs do not expose the installed-app list over WebSocket. |
| Volume, mute status, and media playback | The corresponding UPnP RenderingControl or AVTransport service on port `9197`. |
| Wake from standby | Wake-on-LAN support and a network interface that remains reachable in standby. The magic packet is broadcast on the local network. |

To check a specific TV, run the quick start while it is on, then try the particular operation you need. Successful pairing and a device-info response do not guarantee that other features are available. [Samsung's TV Model Groups](https://developer.samsung.com/smarttv/develop/specifications/tv-model-groups.html) identifies model years and Tizen versions; it is not a compatibility list for this library.

## Development

```sh
go test ./...
```

The current unit tests do not require a TV.

## License

[MIT](LICENSE.md)
