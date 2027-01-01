// Copyright (C) 2026 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package connections

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/syncthing/syncthing/lib/config"
	"github.com/syncthing/syncthing/lib/protocol"
)

// TestVoelPrivateRelayAllowlist proves the VOEL patch dial allowlist: with relays enabled and no
// public pool listener, a relay candidate is dialed only when it names a configured static relay
// listener by host, port and relay ID.
func TestVoelPrivateRelayAllowlist(t *testing.T) {
	relayID := protocol.DeviceID{7, 7, 7}
	otherID := protocol.DeviceID{9, 9, 9}
	static := "relay://r.example.net:22067/?id=" + relayID.String()
	pool := "dynamic+https://relays.syncthing.net/endpoint"
	tcpListen := "tcp://0.0.0.0:22000"

	cases := []struct {
		name      string
		relays    bool
		listen    []string
		candidate string
		want      bool
	}{
		{"disabled drops an exact match", false, []string{tcpListen, static}, static, false},
		{"disabled passes tcp", false, []string{tcpListen}, "tcp://192.0.2.1:22000", true},
		{"public pool keeps any relay", true, []string{tcpListen, pool}, "relay://203.0.113.5:22067/?id=" + otherID.String(), true},
		{"public pool keeps an id-less relay", true, []string{tcpListen, pool, static}, "relay://203.0.113.5:22067", true},
		{"exact match kept", true, []string{tcpListen, static}, static, true},
		{"canonical-equal variant kept", true, []string{tcpListen, static}, "RELAY://R.Example.NET.:22067?id=" + relayID.String(), true},
		{"unformatted id variant kept", true, []string{tcpListen, static}, "relay://r.example.net:22067/?id=" + strings.ToLower(strings.ReplaceAll(relayID.String(), "-", "")), true},
		{"wrong id dropped", true, []string{tcpListen, static}, "relay://r.example.net:22067/?id=" + otherID.String(), false},
		{"missing id dropped", true, []string{tcpListen, static}, "relay://r.example.net:22067/", false},
		{"token dropped", true, []string{tcpListen, static}, static + "&token=secret", false},
		{"wrong port dropped", true, []string{tcpListen, static}, "relay://r.example.net:22068/?id=" + relayID.String(), false},
		{"wrong host dropped", true, []string{tcpListen, static}, "relay://relays.syncthing.net:22067/?id=" + relayID.String(), false},
		{"other path dropped", true, []string{tcpListen, static}, "relay://r.example.net:22067/x?id=" + relayID.String(), false},
		{"unparsable dropped", true, []string{tcpListen, static}, "relay://[::1:22067/?id=" + relayID.String(), false},
		{"dynamic candidate dropped", true, []string{tcpListen, static}, "dynamic+https://relays.syncthing.net/endpoint", false},
		{"relay without static or pool dropped", true, []string{tcpListen}, static, false},
		{"tcp passes through", true, []string{tcpListen, static}, "tcp://192.0.2.1:22000", true},
		{"ipv6 canonical-equal kept", true, []string{tcpListen, "relay://[2001:db8::1]:22067/?id=" + relayID.String()}, "relay://[2001:DB8:0::1]:22067/?id=" + relayID.String(), true},
	}
	for _, tc := range cases {
		opts := config.OptionsConfiguration{RelaysEnabled: tc.relays, RawListenAddresses: tc.listen}
		if got := relayCandidateAllowed(opts, tc.candidate); got != tc.want {
			t.Errorf("%s: relayCandidateAllowed(%q) = %v, want %v", tc.name, tc.candidate, got, tc.want)
		}
	}

	// The same rule holds end to end through resolveDeviceAddrs, for candidates that discovery
	// returned and for static device addresses alike.
	answer := []string{
		"relay://203.0.113.5:22067/?id=" + otherID.String(),
		"RELAY://r.example.net:22067?id=" + relayID.String(),
		"tcp://192.0.2.10:22000",
	}
	device := config.DeviceConfiguration{DeviceID: protocol.DeviceID{3}, Addresses: []string{"dynamic", "relay://198.51.100.9:22067/?id=" + relayID.String()}}
	s := voelService(true, &voelCountingFinder{answer: answer}, tcpListen, static)
	want := []string{"RELAY://r.example.net:22067?id=" + relayID.String(), "tcp://192.0.2.10:22000"}
	if got := s.resolveDeviceAddrs(context.Background(), device); !reflect.DeepEqual(got, want) {
		t.Fatalf("private-only resolved %v, want %v", got, want)
	}
}
