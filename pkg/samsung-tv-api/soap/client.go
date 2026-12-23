package soap

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	xj "github.com/basgys/goxml2json"
)

// This package covers the support for the Universal Plug & Play (UPNP)

type SamsungSoapClient struct {
	BaseUrl func(string) *url.URL
}

var soapHTTPClient = &http.Client{
	Transport: &http.Transport{},
	Timeout:   5 * time.Second,
}

func (s *SamsungSoapClient) makeSoapRequest(action, arguments, protocol string, output interface{}) error {
	u := s.BaseUrl(protocol + "1").String()

	body := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n"+
		"<s:Envelope xmlns:s=\"http://schemas.xmlsoap.org/soap/envelope/\" s:encodingStyle=\"http://schemas.xmlsoap.org/soap/encoding/\">\n"+
		"<s:Body>\n"+
		"<u:%s xmlns:u=\"urn:schemas-upnp-org:service:%s:1\">\n"+
		"<InstanceID>0</InstanceID>\n"+
		"%s\n"+
		"</u:%s>\n"+
		"</s:Body>\n"+
		"</s:Envelope>", action, protocol, arguments, action)

	req, err := http.NewRequest(http.MethodPost, u, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", fmt.Sprintf("\"urn:schemas-upnp-org:service:%s:1#%s\"", protocol, action))

	resp, err := soapHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("TV SOAP %s returned %s", action, resp.Status)
	}

	content, err := xj.Convert(resp.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(content.Bytes(), output)
}

// GetCurrentVolume returns the value of the current volume level
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungSoapClient) GetCurrentVolume() (int, error) {
	log.Println("Get device volume via saop api")

	output := GetDeviceVolumeResponse{}
	err := s.makeSoapRequest("GetVolume", "<Channel>Master</Channel>", "RenderingControl", &output)

	if err != nil {
		return -1, err
	}

	return strconv.Atoi(output.Envelope.Body.GetVolumeResponse.CurrentVolume)
}

// SetVolume will update the current volume of the display to the provided value.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungSoapClient) SetVolume(volume int) error {
	log.Printf("set the volume of the tv to %d via soap api\n", volume)

	var output interface{}

	args := fmt.Sprintf("<Channel>Master</Channel><DesiredVolume>%d</DesiredVolume>", volume)
	return s.makeSoapRequest("SetVolume", args, "RenderingControl", &output)
}

// GetCurrentMuteStatus returns true if and only if the TV is currently muted
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
func (s *SamsungSoapClient) GetCurrentMuteStatus() (bool, error) {
	log.Println("Get device mute status via saop api")

	output := GetCurrentMuteStatusResponse{}
	err := s.makeSoapRequest("GetMute", "<Channel>Master</Channel>", "RenderingControl", &output)

	if err != nil {
		return false, err
	}

	return output.Envelope.Body.GetMuteResponse.CurrentMute == "1", err
}

// SetCurrentMedia will tell the display to play the current media via the URL.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
//   - This requires to be tested, it has not been ran to close any applications yet.
func (s *SamsungSoapClient) SetCurrentMedia(url string) error {
	args := fmt.Sprintf("<CurrentURI>%s</CurrentURI><CurrentURIMetaData></CurrentURIMetaData>", url)

	var output interface{}
	var err error

	err = s.makeSoapRequest("SetAVTransportURI", args, "AVTransport", &output)

	if err != nil {
		return err
	}

	return s.PlayCurrentMedia()
}

// PlayCurrentMedia will attempt to play the current media already set on the display.
//
// TODO
//   - This has to been tested with any bad input, should be regarded as not stable.
//   - This requires to be tested, it has not been ran to close any applications yet.
func (s *SamsungSoapClient) PlayCurrentMedia() error {
	var output interface{}
	return s.makeSoapRequest("Play", "<Speed>1</Speed>", "AVTransport", &output)
}
