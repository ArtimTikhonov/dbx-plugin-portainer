package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"time"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

// DBX's connection/test RPC has a ten-second deadline. Keep the entire
// handshake (including authentication and response body reads) below it.
const connectionCheckTimeout = 8 * time.Second

func (s *session) verifyConnection(ctx context.Context) (string, *dbxpluginsdk.PluginError) {
	// The authorized endpoint list proves authentication, even on Portainer
	// 1.x. /api/status is unnecessary and adds a failed modern route lookup.
	query := url.Values{"limit": {"1"}, "excludeSnapshot": {"true"}}
	body, _, err := s.getWithNodeContext(ctx, "/api/endpoints", query, "")
	if err != nil {
		return "", err
	}
	var endpoints []struct {
		ID int `json:"Id"`
	}
	if json.Unmarshal(body, &endpoints) != nil {
		return "", dbxpluginsdk.NewError(-32000, "Portainer endpoint check returned an unexpected response")
	}
	if len(endpoints) == 0 {
		return "Connected to Portainer; no environments available", nil
	}
	return "Connected to Portainer; authorized environment access confirmed", nil
}

// Only safe error categories are returned; raw URLs, credentials and
// server response bodies are deliberately not included.
func safeTransportError(ctx context.Context, err error, stage string) *dbxpluginsdk.PluginError {
	var unknownAuthority x509.UnknownAuthorityError
	var hostnameError x509.HostnameError
	var certificateError x509.CertificateInvalidError
	var dnsError *net.DNSError
	var networkError net.Error
	switch {
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return dbxpluginsdk.NewError(-32000, stage+" timed out; check Portainer response time, address, port and proxy")
	case errors.As(err, &unknownAuthority), errors.As(err, &hostnameError), errors.As(err, &certificateError):
		return dbxpluginsdk.NewError(-32000, stage+" failed TLS certificate verification; check the trusted corporate CA and hostname")
	case errors.As(err, &dnsError):
		return dbxpluginsdk.NewError(-32000, stage+" failed DNS lookup; check the server hostname and network")
	case errors.As(err, &networkError) && networkError.Timeout():
		return dbxpluginsdk.NewError(-32000, stage+" timed out; check network connectivity")
	default:
		return dbxpluginsdk.NewError(-32000, stage+" failed; check connectivity, port and TLS")
	}
}
