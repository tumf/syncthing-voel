// Copyright (C) 2027 The Syncthing Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package model

import (
	"testing"
	"time"

	"github.com/syncthing/syncthing/lib/protocol"
)

// TestVoelConnectionAddedAfterStopIsClosed proves the VOEL patch: a connection the connections
// service hands over after the model has stopped - which it can, because the two stop
// independently - is closed rather than registered. Unpatched, it is registered after the list of
// connections to close was taken, so it stays open and the peer keeps it as its primary connection.
func TestVoelConnectionAddedAfterStopIsClosed(t *testing.T) {
	w, fcfg := newDefaultCfgWrapper(t)
	m := setupModel(t, w)
	defer cleanupModel(m)

	// A connection the model holds when it stops is closed by the stop, as it always was.
	held := addFakeConn(m, device1, fcfg.ID)
	m.cancel()
	<-m.stopped
	select {
	case <-held.closed:
	default:
		t.Fatal("stopping the model left a connection it held open")
	}

	late := newFakeConnection(device1, m)
	m.AddConnection(late, protocol.Hello{})
	select {
	case <-late.closed:
	case <-time.After(10 * time.Second):
		t.Fatal("a connection handed over after the model stopped was left open")
	}
	m.mut.RLock()
	defer m.mut.RUnlock()
	if len(m.connections) != 0 || len(m.deviceConnIDs) != 0 {
		t.Fatalf("a stopped model holds %d connections for %d devices", len(m.connections), len(m.deviceConnIDs))
	}
}
