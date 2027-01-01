// Copyright (C) 2026 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package connections

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/syncthing/syncthing/lib/config"
	"github.com/syncthing/syncthing/lib/discover"
	"github.com/syncthing/syncthing/lib/events"
	"github.com/syncthing/syncthing/lib/protocol"
)

// voelCountingFinder records every discovery lookup, so a test can prove none happened.
type voelCountingFinder struct {
	lookups atomic.Int64
	answer  []string
}

func (f *voelCountingFinder) Lookup(context.Context, protocol.DeviceID) ([]string, error) {
	f.lookups.Add(1)
	return append([]string(nil), f.answer...), nil
}
func (*voelCountingFinder) Error() error                                     { return nil }
func (*voelCountingFinder) String() string                                   { return "voel-counting" }
func (*voelCountingFinder) Cache() map[protocol.DeviceID]discover.CacheEntry { return nil }

func voelService(relays bool, finder discover.Finder, listen ...string) *service {
	cfg := config.Configuration{Options: config.OptionsConfiguration{RelaysEnabled: relays, RawListenAddresses: listen}}
	return &service{cfg: config.Wrap("", cfg, protocol.LocalDeviceID, events.NoopLogger), discoverer: finder}
}

func TestVoelIncomingOnlyResolvesNothingWithoutLookup(t *testing.T) {
	finder := &voelCountingFinder{answer: []string{"tcp://192.0.2.10:22000"}}
	s := voelService(true, finder)
	peer := protocol.DeviceID{1}
	for _, addresses := range [][]string{nil, {}, {"dynamic"}, {"dynamic", "tcp://198.51.100.1:22000"}} {
		got := s.resolveDeviceAddrs(context.Background(), config.DeviceConfiguration{DeviceID: peer, Addresses: addresses, DisableOutbound: true})
		if len(got) != 0 {
			t.Fatalf("incoming-only resolved %v from %v", got, addresses)
		}
	}
	if n := finder.lookups.Load(); n != 0 {
		t.Fatalf("incoming-only performed %d discovery lookups", n)
	}
	// An ordinary peer in the same service still looks up and dials.
	got := s.resolveDeviceAddrs(context.Background(), config.DeviceConfiguration{DeviceID: peer, Addresses: []string{"dynamic"}})
	if !reflect.DeepEqual(got, []string{"tcp://192.0.2.10:22000"}) || finder.lookups.Load() != 1 {
		t.Fatalf("ordinary peer resolved %v after %d lookups", got, finder.lookups.Load())
	}
}

func TestVoelRelayCandidatesDroppedWhenRelaysDisabled(t *testing.T) {
	answer := []string{"relay://203.0.113.5:22067/?id=X", "tcp://192.0.2.10:22000", "RELAY://203.0.113.6:22067"}
	peer := protocol.DeviceID{2}
	device := config.DeviceConfiguration{DeviceID: peer, Addresses: []string{"dynamic", "relay://203.0.113.9:22067"}}

	off := voelService(false, &voelCountingFinder{answer: answer})
	if got := off.resolveDeviceAddrs(context.Background(), device); !reflect.DeepEqual(got, []string{"tcp://192.0.2.10:22000"}) {
		t.Fatalf("relay-off resolved %v", got)
	}
	on := voelService(true, &voelCountingFinder{answer: answer}, "default")
	if got := on.resolveDeviceAddrs(context.Background(), device); len(got) != 4 {
		t.Fatalf("relay-on resolved %v", got)
	}
}
