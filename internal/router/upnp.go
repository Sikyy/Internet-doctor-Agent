package router

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var igdControlPaths = []struct {
	port int
	path string
}{
	{5000, "/ctl/IPConn"},
	{49152, "/upnp/control/WANIPConn1"},
	{5431, "/ctl/IPConn"},
	{49153, "/upnp/control/WANIPConnection"},
	{1900, "/upnp/control/WANIPConn1"},
}

const soapGetExternalIP = `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:GetExternalIPAddress xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>
</s:Body>
</s:Envelope>`

const soapGetConnectionType = `<?xml version="1.0"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:GetConnectionTypeInfo xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/>
</s:Body>
</s:Envelope>`

func QueryUPnPWAN(ctx context.Context, gatewayIP string) *UPnPWANInfo {
	client := &http.Client{Timeout: 3 * time.Second}

	for _, ep := range igdControlPaths {
		url := fmt.Sprintf("http://%s:%d%s", gatewayIP, ep.port, ep.path)

		ip := soapCall(ctx, client, url,
			"urn:schemas-upnp-org:service:WANIPConnection:1#GetExternalIPAddress",
			soapGetExternalIP, "NewExternalIPAddress")
		if ip == "" {
			continue
		}

		connType := soapCall(ctx, client, url,
			"urn:schemas-upnp-org:service:WANIPConnection:1#GetConnectionTypeInfo",
			soapGetConnectionType, "NewConnectionType")

		return &UPnPWANInfo{
			ExternalIP:     ip,
			ConnectionType: connType,
			Status:         "Connected",
		}
	}

	return nil
}

func soapCall(ctx context.Context, client *http.Client, url, action, body, field string) string {
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(body))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "text/xml; charset=\"utf-8\"")
	req.Header.Set("SOAPAction", "\""+action+"\"")

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))

	var envelope struct {
		Body struct {
			Inner []byte `xml:",innerxml"`
		} `xml:"Body"`
	}
	if xml.Unmarshal(data, &envelope) != nil {
		return ""
	}

	inner := string(envelope.Body.Inner)
	start := strings.Index(inner, "<"+field+">")
	end := strings.Index(inner, "</"+field+">")
	if start < 0 || end < 0 || end <= start {
		return ""
	}
	return inner[start+len(field)+2 : end]
}
