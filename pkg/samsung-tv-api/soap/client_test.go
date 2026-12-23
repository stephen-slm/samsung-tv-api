package soap

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetCurrentVolumeStatus(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				fmt.Fprint(w, `<Envelope><Body><GetVolumeResponse><CurrentVolume>12</CurrentVolume></GetVolumeResponse></Body></Envelope>`)
			}))
			defer server.Close()
			addr, err := url.Parse(server.URL)
			require.NoError(t, err)
			client := SamsungSoapClient{BaseUrl: func(string) *url.URL { return addr }}

			volume, err := client.GetCurrentVolume()
			if status == http.StatusOK {
				require.NoError(t, err)
				require.Equal(t, 12, volume)
			} else {
				require.ErrorContains(t, err, "500 Internal Server Error")
			}
		})
	}
}

func TestSOAPRequestHasTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)
	addr, err := url.Parse(server.URL)
	require.NoError(t, err)
	client := SamsungSoapClient{BaseUrl: func(string) *url.URL { return addr }}

	err = client.SetVolume(12)
	var timeout net.Error
	require.ErrorAs(t, err, &timeout)
	require.True(t, timeout.Timeout())
}
