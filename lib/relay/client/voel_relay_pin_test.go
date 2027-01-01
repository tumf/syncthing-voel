// Copyright (C) 2026 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/url"
	"testing"
	"time"

	syncthingprotocol "github.com/syncthing/syncthing/lib/protocol"
	"github.com/syncthing/syncthing/lib/relay/protocol"
	"github.com/syncthing/syncthing/lib/tlsutil"
)

// voelRelayObservation is what the relay server side saw on the wire for one connection.
type voelRelayObservation struct {
	handshakeErr error
	clientCert   bool
	message      interface{}
}

// voelPinRelay is a loopback TLS server speaking ALPN bep-relay. It records, from its own side of
// the connection, whether a client certificate arrived and which relay message followed, then
// answers a JoinRelayRequest with success and a ConnectRequest with an invitation.
func voelPinRelay(t *testing.T, cert tls.Certificate) (*url.URL, <-chan voelRelayObservation) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	observed := make(chan voelRelayObservation, 1)
	go func() {
		raw, err := ln.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		var obs voelRelayObservation
		cfg := &tls.Config{
			Certificates: []tls.Certificate{cert},
			NextProtos:   []string{protocol.ProtocolName},
			ClientAuth:   tls.RequestClientCert,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) > 0 {
					obs.clientCert = true
				}
				return nil
			},
		}
		conn := tls.Server(raw, cfg)
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if obs.handshakeErr = conn.Handshake(); obs.handshakeErr == nil {
			if len(conn.ConnectionState().PeerCertificates) > 0 {
				obs.clientCert = true
			}
			if msg, err := protocol.ReadMessage(conn); err == nil {
				obs.message = msg
				switch msg.(type) {
				case protocol.JoinRelayRequest:
					_ = protocol.WriteMessage(conn, protocol.Response{Code: 0, Message: "success"})
				case protocol.ConnectRequest:
					_ = protocol.WriteMessage(conn, protocol.SessionInvitation{Key: make([]byte, 32), Address: net.IPv4(127, 0, 0, 1).To4(), Port: 1})
				}
			}
		}
		observed <- obs
	}()
	return &url.URL{Scheme: "relay", Host: ln.Addr().String(), Path: "/"}, observed
}

func voelRelayCert(t *testing.T, name string) tls.Certificate {
	t.Helper()
	cert, err := tlsutil.NewCertificateInMemory(name, 1)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func voelWithPin(uri *url.URL, pin string) *url.URL {
	u := *uri
	if pin != "" {
		u.RawQuery = url.Values{"id": {pin}}.Encode()
	}
	return &u
}

func voelObservation(t *testing.T, observed <-chan voelRelayObservation) voelRelayObservation {
	t.Helper()
	select {
	case obs := <-observed:
		return obs
	case <-time.After(10 * time.Second):
		t.Fatal("relay fixture saw no connection")
		return voelRelayObservation{}
	}
}

// TestVoelRelayPinBeforeClientCertificate proves the VOEL patch: a relay whose certificate Device
// ID differs from the URI id= pin receives neither this device's client certificate nor any relay
// message, on both the listener join path and the dial path; a matching pin joins; no pin behaves
// as before.
func TestVoelRelayPinBeforeClientCertificate(t *testing.T) {
	relayCert := voelRelayCert(t, "relay")
	relayID := syncthingprotocol.NewDeviceID(relayCert.Certificate[0]).String()
	otherID := syncthingprotocol.NewDeviceID(voelRelayCert(t, "other").Certificate[0]).String()
	clientCerts := []tls.Certificate{voelRelayCert(t, "syncthing")}
	peer := syncthingprotocol.DeviceID{4, 2}

	join := func(uri *url.URL) error {
		c := newStaticClient(uri, clientCerts, make(chan protocol.SessionInvitation, 1), 5*time.Second)
		if err := c.connect(context.Background()); err != nil {
			return err
		}
		defer c.disconnect()
		return c.join()
	}
	dial := func(uri *url.URL) error {
		_, err := GetInvitationFromRelay(context.Background(), uri, peer, clientCerts, 5*time.Second)
		return err
	}

	for _, path := range []struct {
		name    string
		run     func(*url.URL) error
		message string
	}{{"static join", join, "protocol.JoinRelayRequest"}, {"dial invitation", dial, "protocol.ConnectRequest"}} {
		for _, tc := range []struct {
			name string
			pin  string
			ok   bool
		}{{"mismatched pin", otherID, false}, {"unparsable pin", "NOT-A-DEVICE-ID", false}, {"matching pin", relayID, true}, {"no pin", "", true}} {
			base, observed := voelPinRelay(t, relayCert)
			err := path.run(voelWithPin(base, tc.pin))
			obs := voelObservation(t, observed)
			if tc.ok {
				if err != nil {
					t.Fatalf("%s/%s: %v", path.name, tc.name, err)
				}
				if !obs.clientCert || fmt.Sprintf("%T", obs.message) != path.message {
					t.Fatalf("%s/%s: relay saw clientCert=%v message=%T", path.name, tc.name, obs.clientCert, obs.message)
				}
				continue
			}
			if err == nil {
				t.Fatalf("%s/%s: client accepted the relay", path.name, tc.name)
			}
			if obs.clientCert || obs.message != nil {
				t.Fatalf("%s/%s: relay received clientCert=%v message=%T", path.name, tc.name, obs.clientCert, obs.message)
			}
			if obs.handshakeErr == nil {
				t.Fatalf("%s/%s: relay completed the handshake", path.name, tc.name)
			}
		}
	}
}
