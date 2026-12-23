package samsung_tv_api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

func getSslTestClient(t *testing.T) *SamsungTvClient {
	t.Helper()
	client, err := NewSamsungTvWebSocket("2.2.2.2", "test+token&value", 8002, 1, "ssl.client", false)
	require.NoError(t, err)
	return client
}

func getTestClient(t *testing.T) *SamsungTvClient {
	t.Helper()
	client, err := NewSamsungTvWebSocket("1.1.1.1", "test+token&value", 8001, 1, "standard.client", false)
	require.NoError(t, err)
	return client
}

func TestFormatWebSocketUrl(t *testing.T) {
	client := getTestClient(t)
	u := client.formatWebSocketUrl("standard.client")
	assert.Equal(t, "ws://1.1.1.1:8001/api/v2/channels/standard.client", u.Scheme+"://"+u.Host+u.Path)
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte("standard.client")), u.Query().Get("name"))
	assert.False(t, u.Query().Has("token"))
}

func TestSslFormatWebSocketUrl(t *testing.T) {
	client := getSslTestClient(t)
	u := client.formatWebSocketUrl("ssl.client")
	assert.Equal(t, "wss://2.2.2.2:8002/api/v2/channels/ssl.client", u.Scheme+"://"+u.Host+u.Path)
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte("ssl.client")), u.Query().Get("name"))
	assert.Equal(t, "test+token&value", u.Query().Get("token"))
}

func TestFormatRestUrl(t *testing.T) {
	client := getTestClient(t)

	url := client.formatRestUrl("standard.endpoint").String()
	expected := "http://1.1.1.1:8001/api/v2/standard.endpoint/"

	assert.Equal(t, expected, url)
}

func TestSslFormatRestUrl(t *testing.T) {
	client := getSslTestClient(t)

	url := client.formatRestUrl("ssl.endpoint").String()
	expected := "https://2.2.2.2:8002/api/v2/ssl.endpoint/"

	assert.Equal(t, expected, url)
}

func TestTVTLSVerification(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v2/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"device":{"name":"Living Room TV"}}`)
	})
	mux.Handle("/api/v2/channels/samsung.remote.control", websocket.Handler(func(conn *websocket.Conn) {
		_ = websocket.Message.Send(conn, `{"event":"ms.channel.connect","data":{"token":"new-token"}}`)
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()

	addr, err := url.Parse(server.URL)
	require.NoError(t, err)
	pin := sha256.Sum256(server.Certificate().Raw)

	for _, tc := range []struct {
		name    string
		options []Option
	}{
		{name: "unknown certificate"},
		{name: "matching pin", options: []Option{WithCertificateFingerprint(hex.EncodeToString(pin[:]))}},
		{name: "different pin", options: []Option{WithCertificateFingerprint(strings.Repeat("0", 64))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tv, err := NewSamsungTvWebSocket(addr.Hostname(), "private-pairing-token", 8002, 1, "", false, tc.options...)
			require.NoError(t, err)
			tv.Rest.BaseUrl = func(endpoint string) *url.URL {
				u := tv.formatRestUrl(endpoint)
				u.Host = addr.Host
				return u
			}
			tv.Websocket.BaseUrl = func(endpoint string) *url.URL {
				u := tv.formatWebSocketUrl(endpoint)
				u.Host = addr.Host
				return u
			}

			device, restErr := tv.Rest.GetDeviceInfo()
			pairErr := tv.ConnectionSetup()
			if tc.name == "matching pin" {
				require.NoError(t, restErr)
				require.NoError(t, pairErr)
				defer tv.Disconnect()
				assert.Equal(t, "Living Room TV", device.Device.Name)
				assert.Equal(t, "new-token", tv.GetToken())
			} else {
				require.Error(t, restErr)
				require.Error(t, pairErr)
				assert.NotContains(t, pairErr.Error(), "private-pairing-token")
				assert.Equal(t, "private-pairing-token", tv.GetToken())
			}
		})
	}
}

func TestAutoConnectReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	addr, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(addr.Port())
	require.NoError(t, err)

	client, err := NewSamsungTvWebSocket(addr.Hostname(), "", port, 1, "", true)
	require.Error(t, err)
	assert.Nil(t, client)
}

func TestInvalidCertificatePinOptions(t *testing.T) {
	_, err := NewSamsungTvWebSocket("localhost", "", 8002, 1, "", false, WithCertificateFingerprint("invalid"))
	require.ErrorContains(t, err, "64 hexadecimal digits")

	_, err = NewSamsungTvWebSocket("localhost", "", 8001, 1, "", false, WithCertificateFingerprint(strings.Repeat("0", 64)))
	require.ErrorContains(t, err, "requires TLS")
}
