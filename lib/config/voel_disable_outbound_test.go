// Copyright (C) 2026 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package config

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/syncthing/syncthing/lib/protocol"
)

func TestVoelDisableOutboundSurvivesPrepareAndXML(t *testing.T) {
	incoming := protocol.DeviceID{3}
	ordinary := protocol.DeviceID{4}
	cfg := New(device1)
	cfg.Devices = append(cfg.Devices,
		DeviceConfiguration{DeviceID: incoming, DisableOutbound: true},
		DeviceConfiguration{DeviceID: ordinary},
	)
	cfg.prepare(device1)
	check := func(stage string, cfg Configuration) {
		t.Helper()
		devices := cfg.DeviceMap()
		if got := devices[incoming]; !got.DisableOutbound || len(got.Addresses) != 0 {
			t.Fatalf("%s: incoming-only device became %+v", stage, got)
		}
		if got := devices[ordinary]; got.DisableOutbound || !reflect.DeepEqual(got.Addresses, []string{"dynamic"}) {
			t.Fatalf("%s: ordinary device became %+v", stage, got)
		}
	}
	check("prepare", cfg)
	var buffer bytes.Buffer
	if err := cfg.WriteXML(&buffer); err != nil {
		t.Fatal(err)
	}
	reread, _, err := ReadXML(&buffer, device1)
	if err != nil {
		t.Fatal(err)
	}
	check("xml reload", reread)
	// The default for an absent field stays false, so a config written before the patch is ordinary.
	if (DeviceConfiguration{}).DisableOutbound {
		t.Fatal("DisableOutbound must default to false")
	}
}
