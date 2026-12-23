package websocket

import (
	"net"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

func testWebSocket(t *testing.T, handler websocket.Handler) *SamsungWebsocket {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	addr, err := url.Parse(server.URL)
	require.NoError(t, err)
	addr.Scheme = "ws"
	return &SamsungWebsocket{BaseUrl: func(string) *url.URL { return addr }}
}

func TestCommandsAfterPairing(t *testing.T) {
	keys := make(chan string, 1)
	client := testWebSocket(t, func(conn *websocket.Conn) {
		_ = websocket.Message.Send(conn, `{"event":"ms.remote.touchEnable"}`)
		_ = websocket.Message.Send(conn, `{"event":"ms.channel.connect"}`)

		var request Request
		if err := websocket.JSON.Receive(conn, &request); err != nil {
			return
		}
		if request.Params["event"] == "ed.installedApp.get" {
			_ = websocket.Message.Send(conn, `{"event":"ed.installedApp.get","data":{"data":[{"name":"TV app"}]}}`)
		}
		if err := websocket.JSON.Receive(conn, &request); err != nil {
			return
		}
		key, _ := request.Params["DataOfCmd"].(string)
		keys <- key
		_ = websocket.JSON.Receive(conn, &request) // Keep the socket open until Disconnect.
	})
	t.Cleanup(func() { _ = client.Disconnect() })

	require.ErrorIs(t, client.Power(), ErrNotConnected)
	require.NoError(t, client.Disconnect())

	_, err := client.OpenConnection()
	require.NoError(t, err)
	apps, err := client.GetApplicationsList()
	require.NoError(t, err)
	require.Len(t, apps.Data.Applications, 1)
	assert.Equal(t, "TV app", apps.Data.Applications[0].Name)
	require.NoError(t, client.Power())
	select {
	case key := <-keys:
		assert.Equal(t, "KEY_POWER", key)
	case <-time.After(time.Second):
		t.Fatal("TV did not receive the power key")
	}
	require.NoError(t, client.Disconnect())
	_, err = client.GetApplicationsList()
	require.ErrorIs(t, err, ErrNotConnected)
}

func TestPairingRequiresConnectEvent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame string
		want  string
	}{
		{"denied", `{"event":"ms.channel.unauthorized"}`, ErrPairingDenied.Error()},
		{"unexpected event", `{"event":"ms.channel.ready"}`, "unexpected TV pairing event"},
		{"malformed reply", `not JSON`, "read TV pairing response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testWebSocket(t, func(conn *websocket.Conn) {
				_ = websocket.Message.Send(conn, tc.frame)
			})
			_, err := client.OpenConnection()
			require.ErrorContains(t, err, tc.want)
			if tc.name == "denied" {
				require.ErrorIs(t, err, ErrPairingDenied)
			}
			require.ErrorIs(t, client.Power(), ErrNotConnected)
		})
	}
}

func TestPairingReadDeadline(t *testing.T) {
	client := testWebSocket(t, func(conn *websocket.Conn) {
		var request Request
		_ = websocket.JSON.Receive(conn, &request)
	})
	_, err := client.openConnection(time.Second)
	require.ErrorContains(t, err, "read TV pairing response")
	var timeout net.Error
	require.ErrorAs(t, err, &timeout)
	assert.True(t, timeout.Timeout())
	require.ErrorIs(t, client.Power(), ErrNotConnected)
}
