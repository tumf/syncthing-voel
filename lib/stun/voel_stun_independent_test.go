// Copyright (C) 2026 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package stun

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/syncthing/syncthing/lib/config"
	"github.com/syncthing/syncthing/lib/events"
	"github.com/syncthing/syncthing/lib/protocol"
)

type voelSubscriber struct{}

func (voelSubscriber) OnNATTypeChanged(NATType)               {}
func (voelSubscriber) OnExternalAddressChanged(*Host, string) {}

// voelStunTraffic runs the STUN service against a local UDP sink for `window` and answers how many
// packets the sink received. The sink never answers, so a packet is exactly one STUN request sent.
func voelStunTraffic(t *testing.T, nat bool, servers func(sink string) []string, window time.Duration) int64 {
	t.Helper()
	sink, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	var received atomic.Int64
	go func() {
		buffer := make([]byte, 1500)
		for {
			if _, _, err := sink.ReadFrom(buffer); err != nil {
				return
			}
			received.Add(1)
		}
	}()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cfg := config.Configuration{Options: config.OptionsConfiguration{
		NATEnabled:          nat,
		RawStunServers:      servers(sink.LocalAddr().String()),
		StunKeepaliveStartS: 180,
		StunKeepaliveMinS:   20,
	}}
	service := New(config.Wrap("", cfg, protocol.LocalDeviceID, events.NoopLogger), voelSubscriber{}, conn)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = service.Serve(ctx)
	}()
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) && received.Load() == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	return received.Load()
}

func TestVoelStunIsIndependentOfNAT(t *testing.T) {
	on := func(sink string) []string { return []string{sink} }
	off := func(string) []string { return []string{} }

	// STUN ON with NAT OFF: the switch alone decides, so a binding request is sent. Upstream sent
	// nothing here because IsStunDisabled followed NATEnabled.
	if got := voelStunTraffic(t, false, on, 5*time.Second); got == 0 {
		t.Fatal("STUN on with NAT off sent no STUN request")
	}
	// STUN ON with NAT ON is unchanged.
	if got := voelStunTraffic(t, true, on, 5*time.Second); got == 0 {
		t.Fatal("STUN on with NAT on sent no STUN request")
	}
	// STUN OFF sends nothing, whatever NAT is.
	for _, nat := range []bool{false, true} {
		if got := voelStunTraffic(t, nat, off, 1500*time.Millisecond); got != 0 {
			t.Fatalf("STUN off (NAT %v) sent %d STUN requests", nat, got)
		}
	}
}

func TestVoelIsStunDisabledFollowsOnlyTheStunSwitch(t *testing.T) {
	for _, tc := range []struct {
		nat      bool
		servers  []string
		disabled bool
	}{
		{nat: false, servers: []string{"default"}, disabled: false},
		{nat: true, servers: []string{"default"}, disabled: false},
		{nat: false, servers: []string{}, disabled: true},
		{nat: true, servers: nil, disabled: true},
	} {
		opts := config.OptionsConfiguration{NATEnabled: tc.nat, RawStunServers: tc.servers, StunKeepaliveStartS: 180, StunKeepaliveMinS: 20}
		if got := opts.IsStunDisabled(); got != tc.disabled {
			t.Fatalf("NAT %v servers %v: IsStunDisabled=%v, want %v", tc.nat, tc.servers, got, tc.disabled)
		}
	}
}
