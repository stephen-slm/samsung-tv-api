package http

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApplicationRequestStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"id":"app"}`)
	}))
	defer server.Close()
	addr, err := url.Parse(server.URL)
	require.NoError(t, err)
	client := SamsungRestClient{BaseUrl: func(string) *url.URL { return addr }}

	_, err = client.GetApplicationStatus("app")
	require.ErrorContains(t, err, "403 Forbidden")
	result, err := client.CloseApplication("app")
	require.NoError(t, err)
	require.Nil(t, result)
}
