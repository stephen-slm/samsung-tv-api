package samsung_tv_api

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	nethttp "net/http"
	"net/url"
	"strconv"
	"sync"

	"github.com/stephensli/samsung-tv-api/internal/app/samsung-tv-api/wol"
	"github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api/http"
	"github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api/soap"
	"github.com/stephensli/samsung-tv-api/pkg/samsung-tv-api/websocket"
)

type SamsungTvClient struct {
	Rest      http.SamsungRestClient
	Websocket websocket.SamsungWebsocket
	Upnp      soap.SamsungSoapClient

	host    string
	port    int
	name    string
	tokenMu sync.Mutex
	token   string
}

// Option configures a Samsung TV client.
type Option func(*clientOptions) error

type clientOptions struct {
	tlsConfig *tls.Config
}

// WithCertificateFingerprint trusts only the TV's exact leaf certificate for
// TLS. Pass a SHA-256 fingerprint (64 hexadecimal digits) obtained from a
// trusted copy of the certificate, not from an unverified network connection.
func WithCertificateFingerprint(fingerprint string) Option {
	return func(options *clientOptions) error {
		var pin [sha256.Size]byte
		if len(fingerprint) != hex.EncodedLen(len(pin)) {
			return errors.New("TV certificate fingerprint must contain 64 hexadecimal digits")
		}
		if _, err := hex.Decode(pin[:], []byte(fingerprint)); err != nil {
			return errors.New("TV certificate fingerprint must contain 64 hexadecimal digits")
		}
		options.tlsConfig = &tls.Config{
			// Exact certificate pinning replaces CA and hostname verification
			// for TVs with self-signed certificates.
			InsecureSkipVerify: true,
			VerifyConnection: func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) == 0 || sha256.Sum256(state.PeerCertificates[0].Raw) != pin {
					return errors.New("TV certificate does not match the configured SHA-256 fingerprint")
				}
				return nil
			},
		}
		return nil
	}
}

// NewSamsungTvWebSocket creates a TV client. If autoConnect is true, it
// also pairs over WebSocket before returning. TLS verifies the TV's
// certificate against the system trust store unless a fingerprint is set.
func NewSamsungTvWebSocket(host, token string, port, keyPressDelay int, name string, autoConnect bool, options ...Option) (*SamsungTvClient, error) {
	if keyPressDelay == 0 {
		keyPressDelay = 1
	}
	if name == "" {
		name = "SamsungTvRemote"
	}

	var settings clientOptions
	for _, option := range options {
		if err := option(&settings); err != nil {
			return nil, err
		}
	}
	if settings.tlsConfig != nil && port != 8002 {
		return nil, errors.New("TV certificate pinning requires TLS port 8002")
	}

	client := &SamsungTvClient{host: host, token: token, port: port, name: name}

	client.Rest = http.SamsungRestClient{
		BaseUrl: func(endpoint string) *url.URL {
			return client.formatRestUrl(endpoint)
		},
	}
	if settings.tlsConfig != nil {
		client.Rest.Client = &nethttp.Client{
			Transport: &nethttp.Transport{TLSClientConfig: settings.tlsConfig.Clone()},
		}
	}

	client.Websocket = websocket.SamsungWebsocket{
		BaseUrl: func(endpoint string) *url.URL {
			return client.formatWebSocketUrl(endpoint)
		},
		KeyPressDelay: keyPressDelay,
		TLSConfig:     settings.tlsConfig,
	}

	client.Upnp = soap.SamsungSoapClient{
		BaseUrl: func(endpoint string) *url.URL {
			return client.formatUpnpUrl(endpoint)
		},
	}

	if autoConnect {
		if err := client.ConnectionSetup(); err != nil {
			return nil, err
		}
	}

	return client, nil
}

// ConnectionSetup pairs with the TV and saves a new token, if supplied.
func (s *SamsungTvClient) ConnectionSetup() error {
	wsResp, err := s.Websocket.OpenConnection()

	if err != nil {
		return err
	}

	if wsResp.Data.Token != "" {
		s.tokenMu.Lock()
		s.token = wsResp.Data.Token
		s.tokenMu.Unlock()
	}

	return nil
}

// isSslConnection returns true if and only if the port is the SSL port for the
// connection otherwise it is not configured for SSL.
func (s *SamsungTvClient) isSslConnection() bool {
	return s.port == 8002
}

// formatWebSocketUrl returns the formatted web socket url for connecting
func (s *SamsungTvClient) formatWebSocketUrl(endpoint string) *url.URL {
	if endpoint != "" && string(endpoint[0]) != "/" {
		endpoint = "/" + endpoint
	}

	query := url.Values{"name": {base64.StdEncoding.EncodeToString([]byte(s.name))}}
	scheme := "ws"
	if s.isSslConnection() {
		scheme = "wss"
		query.Set("token", s.GetToken())
	}

	return &url.URL{
		Scheme:   scheme,
		Host:     net.JoinHostPort(s.host, strconv.Itoa(s.port)),
		Path:     "/api/v2/channels" + endpoint,
		RawQuery: query.Encode(),
	}
}

// formatRestUrl returns the formatted rest api url for connecting to
// the tv rest service
func (s *SamsungTvClient) formatRestUrl(endpoint string) *url.URL {
	if endpoint != "" && string(endpoint[0]) != "/" {
		endpoint = "/" + endpoint
	}

	if endpoint == "" || string(endpoint[len(endpoint)-1]) != "/" {
		endpoint += "/"
	}

	u := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(s.host, strconv.Itoa(s.port)),
		Path:   fmt.Sprintf("api/v2%s", endpoint),
	}

	if s.isSslConnection() {
		u.Scheme += "s"
	}

	return u
}

// formatUpnpUrl returns the formatted api url for connecting to
// the tv soap service
func (s *SamsungTvClient) formatUpnpUrl(endpoint string) *url.URL {
	if endpoint != "" && string(endpoint[0]) != "/" {
		endpoint = "/" + endpoint
	}

	u := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(s.host, "9197"),
		Path:   fmt.Sprintf("upnp/control%s", endpoint),
	}

	return u
}

func (s *SamsungTvClient) Disconnect() error {
	return s.Websocket.Disconnect()
}

// GetToken returns the current Auth token used by the client.
func (s *SamsungTvClient) GetToken() string {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()
	return s.token
}

// WakeOnLan broadcasts a magic packet to all listening devices with the target
// mac address being the device (provided) thus telling the TV to turn on.
func WakeOnLan(mac string) error {
	packet, err := wol.NewMagicPacket(mac)

	if err != nil {
		return err
	}

	return packet.Send("255.255.255.255")
}
