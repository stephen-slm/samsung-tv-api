package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var defaultClient = &http.Client{Transport: &http.Transport{}}

type SamsungRestClient struct {
	BaseUrl func(string) *url.URL
	// Client is optional and can supply custom TLS verification. Requests
	// are bounded even when this client does not declare its own timeout.
	Client *http.Client
}

func (s *SamsungRestClient) makeRestRequest(endpoint, method string, output interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, strings.ToUpper(method), s.BaseUrl(endpoint).String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := s.Client
	if client == nil {
		client = defaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("TV REST %s returned %s", req.Method, resp.Status)
	}
	if resp.StatusCode == http.StatusNoContent && req.Method != http.MethodGet {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(output)
}

// GetDeviceInfo returns the related Tv information via the rest api
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungRestClient) GetDeviceInfo() (DeviceResponse, error) {
	log.Println("Get device info via rest api")

	output := DeviceResponse{}
	err := s.makeRestRequest("", "get", &output)

	return output, err
}

// GetApplicationStatus returns basic information regrading a given installed application.
// It will use the provided application id to send via the rest api.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungRestClient) GetApplicationStatus(appId string) (ApplicationResponse, error) {
	log.Println("Getting applications info via rest api")

	var output ApplicationResponse
	err := s.makeRestRequest(fmt.Sprintf("applications/%s", appId), "get", &output)

	return output, err
}

// RunApplication will tell the TV via the rest api to run a given application
// by using the provided application id.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungRestClient) RunApplication(appId string) (interface{}, error) {
	log.Println("Run application via rest api")

	var output interface{}
	err := s.makeRestRequest(fmt.Sprintf("applications/%s", appId), "post", &output)

	return output, err
}

// CloseApplication will tell the TV via the rest api to close a given application
// by using the provided application id.
//
// TODO
//   - This requires to be tested, it has not been ran to close any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungRestClient) CloseApplication(appId string) (interface{}, error) {
	log.Println("Close application via rest api")

	var output interface{}
	err := s.makeRestRequest(fmt.Sprintf("applications/%s", appId), "delete", &output)

	return output, err
}

// InstallApplication will tell the TV via the rest api to install a given application
// by using the provided application id.
//
// TODO
//   - This requires to be tested, it has not been ran to install any applications yet.
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungRestClient) InstallApplication(appId string) (interface{}, error) {
	log.Println("Install application via rest api")

	var output interface{}
	err := s.makeRestRequest(fmt.Sprintf("applications/%s", appId), "PUT", &output)

	return output, err
}
