package websocket

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api/keys"
	"golang.org/x/net/websocket"
)

const (
	pairingTimeout = 30 * time.Second
	commandTimeout = 5 * time.Second
)

var (
	// ErrNotConnected indicates that no paired WebSocket is open.
	ErrNotConnected = errors.New("TV WebSocket is not connected")
	// ErrPairingDenied indicates that the TV rejected the pairing request.
	ErrPairingDenied = errors.New("TV denied WebSocket pairing")
)

type SamsungWebsocket struct {
	BaseUrl       func(string) *url.URL
	KeyPressDelay int
	// TLSConfig is optional. By default, wss verifies the peer against the
	// system trust store.
	TLSConfig *tls.Config

	mu   sync.Mutex // Serializes connection lifecycle and command I/O.
	conn *websocket.Conn
}

type Request struct {
	Method string                 `json:"method"`
	Params map[string]interface{} `json:"params"`
}

// OpenConnection opens a WebSocket and waits up to 30 seconds for the TV to
// confirm pairing. The socket is usable only after pairing succeeds.
func (s *SamsungWebsocket) OpenConnection() (*ConnectionResponse, error) {
	return s.openConnection(pairingTimeout)
}

func (s *SamsungWebsocket) openConnection(timeout time.Duration) (*ConnectionResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	_ = s.closeConnection()

	if s.BaseUrl == nil {
		return nil, errors.New("TV WebSocket URL is not configured")
	}
	config, err := websocket.NewConfig(s.BaseUrl("samsung.remote.control").String(), "http://localhost/")
	if err != nil {
		return nil, errors.New("invalid TV WebSocket URL")
	}
	config.TlsConfig = s.TLSConfig
	config.Dialer = &net.Dialer{Timeout: commandTimeout}

	deadline := time.Now().Add(timeout)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	ws, err := config.DialContext(ctx)
	if err != nil {
		// DialError includes the entire URL, including the pairing token.
		var dialErr *websocket.DialError
		if errors.As(err, &dialErr) {
			err = dialErr.Err
		}
		return nil, fmt.Errorf("dial TV WebSocket: %w", err)
	}
	defer func() {
		if s.conn == nil {
			_ = ws.Close()
		}
	}()

	if err := ws.SetDeadline(deadline); err != nil {
		return nil, err
	}
	for {
		var response ConnectionResponse
		if err := websocket.JSON.Receive(ws, &response); err != nil {
			return nil, fmt.Errorf("read TV pairing response: %w", err)
		}
		switch response.Event {
		case "ms.channel.connect":
			s.conn = ws
			return &response, nil
		case "ms.channel.unauthorized":
			return nil, ErrPairingDenied
		case "ed.edenTV.update", "ms.voiceApp.hide", "ms.remote.touchEnable", "ms.remote.touchDisable":
			// Some models send notifications before confirming pairing.
			continue
		default:
			return nil, fmt.Errorf("unexpected TV pairing event %q", response.Event)
		}
	}
}

func (s *SamsungWebsocket) sendJSONReceiveJSON(command interface{}, output interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.conn == nil {
		return ErrNotConnected
	}
	if err := s.conn.SetDeadline(time.Now().Add(commandTimeout)); err != nil {
		return err
	}
	if err := websocket.JSON.Send(s.conn, command); err != nil {
		return err
	}
	return websocket.JSON.Receive(s.conn, output)
}

func (s *SamsungWebsocket) sendJSON(command interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.conn == nil {
		return ErrNotConnected
	}
	if err := s.conn.SetWriteDeadline(time.Now().Add(commandTimeout)); err != nil {
		return err
	}
	return websocket.JSON.Send(s.conn, command)
}

// GetApplicationsList will request the TV to send over the listed applications
// currently on the TV.
//
// *Important*
// On newer models of TV, the process of which pulls the applications list is
// not installed, this can be installed for the device via the OS studio,
// which will require turning developer mode on within the TV.
//
// DOC: TODO
func (s *SamsungWebsocket) GetApplicationsList() (ApplicationsResponse, error) {
	log.Println("Getting applications lists via ws api")

	var output ApplicationsResponse

	var req = Request{
		Method: "ms.channel.emit",
		Params: map[string]interface{}{
			"event": "ed.installedApp.get",
			"to":    "host",
		},
	}

	err := s.sendJSONReceiveJSON(req, &output)

	return output, err
}

// RunApplication will tell the TV via the web socket api to run a given application
// by using the provided application id.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) RunApplication(appId, appType, metaTag string) error {
	log.Printf("Running application %s via ws api\n", appId)

	if appType == "" {
		appType = "DEEP_LINK"
	}

	var req = Request{
		Method: "ms.channel.emit",
		Params: map[string]interface{}{
			"event": "ed.apps.launch",
			"to":    "host",
			"data": map[string]interface{}{
				// action_type: NATIVE_LAUNCH / DEEP_LINK
				// # app_type == 2 ? "DEEP_LINK" : "NATIVE_LAUNCH",
				"action_type": appType,
				"appId":       appId,
				"metaTag":     metaTag,
			},
		},
	}

	return s.sendJSON(req)
}

// SendClick will command the TV to perform a click on a given key.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) SendClick(key string) error {
	return s.SendKey(key, 1, "Click")
}

// SendKey will command the TV to perform a given action on a given key, this
// could include bing a click.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) SendKey(key string, times int, cmd string) error {

	if cmd == "" {
		cmd = "Click"
	}

	log.Printf("Sending key %s with command %s, %d times via ws api\n", key, cmd, times)

	for i := 0; i < times; i++ {
		log.Printf("Sending key %s via ws api\n", key)

		var req = Request{
			Method: "ms.remote.control",
			Params: map[string]interface{}{
				"Cmd":          cmd,
				"DataOfCmd":    key,
				"Option":       "false",
				"TypeOfRemote": "SendRemoteKey",
			},
		}

		err := s.sendJSON(req)

		if err != nil {
			return err
		}

		time.Sleep(time.Duration(s.KeyPressDelay) * time.Millisecond)
	}

	return nil
}

// HoldKey will command the TV to press a given key and then wait the provided
// seconds until commanding the TV to release that given key again.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) HoldKey(key string, seconds int) error {
	log.Printf("Sending hold key %s for %d seconds via ws api\n", key, seconds)

	pressErr := s.SendKey(key, 1, "Press")

	if pressErr != nil {
		return pressErr
	}

	time.Sleep(time.Duration(seconds) * time.Second)

	log.Printf("Sending release key %s via ws api\n", key)
	releaseErr := s.SendKey(key, 1, "Release")

	if releaseErr != nil {
		return releaseErr
	}

	return nil
}

// ChangeChannel will convert the provided channel numbers into key presses and
// send these key presses to the TV. Ensuring to send enter after completion.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) ChangeChannel(channel string) error {
	split := strings.Split(channel, "")

	for _, digit := range split {
		err := s.SendKey(fmt.Sprintf("KEY_%s", digit), 1, "Click")
		if err != nil {
			return err
		}
	}

	return s.SendKey(keys.NavigationEnter, 1, "Click")
}

// MoveCursor will command the TV to move the mouse cursor to a given X,Y position
// over the provided duration.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) MoveCursor(x, y, duration int) error {
	log.Printf("Sending move Cursor to x: %d, y: %d for duration %d via ws api\n", x, y, duration)

	var req = Request{
		Method: "ms.remote.control",
		Params: map[string]interface{}{
			"Cmd":          "Move",
			"TypeOfRemote": "ProcessMouseDevice",
			"Position": map[string]interface{}{
				"x":    x,
				"y":    y,
				"Time": string(rune(duration)),
			},
		},
	}

	return s.sendJSON(req)
}

// OpenBrowser will command the TV to open a given URL within the browser.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungWebsocket) OpenBrowser(url string) error {
	log.Printf("opening browser to url: %s via ws api\n", url)
	return s.RunApplication("org.tizen.browser", "NATIVE_LAUNCH", url)
}

// Power will send the keys.Power key which will attempt to turn off or on
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
func (s *SamsungWebsocket) Power() error {
	return s.SendClick(keys.Power)
}

// PowerOff will send the keys.PowerOff key which will attempt to turn off
// the TV if and only if its on on and a legacy TV. Otherwise, use Power Toggle.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
func (s *SamsungWebsocket) PowerOff() error {
	return s.SendClick(keys.PowerOff)
}

// PowerOn will send the keys.PowerOn key which will attempt to turn on
// the TV if and only if its on standby and a legacy TV. Otherwise, use Power Toggle.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
func (s *SamsungWebsocket) PowerOn() error {
	return s.SendClick(keys.PowerOn)
}

// Disconnect closes the paired connection. It is safe to call it when disconnected.
func (s *SamsungWebsocket) Disconnect() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeConnection()
}

// closeConnection requires mu to be held.
func (s *SamsungWebsocket) closeConnection() error {
	conn := s.conn
	if conn == nil {
		return nil
	}
	s.conn = nil
	_ = conn.SetWriteDeadline(time.Now().Add(commandTimeout))
	return conn.Close()
}
