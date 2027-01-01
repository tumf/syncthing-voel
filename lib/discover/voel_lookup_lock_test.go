package discover

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/syncthing/syncthing/lib/config"
	"github.com/syncthing/syncthing/lib/protocol"
)

// voelUnansweredFinder stands in for a discovery server that accepted a lookup and has not
// answered it: Lookup returns only once the test releases it.
type voelUnansweredFinder struct {
	entered chan struct{}
	release chan struct{}
}

func (f *voelUnansweredFinder) Lookup(ctx context.Context, _ protocol.DeviceID) ([]string, error) {
	f.entered <- struct{}{}
	select {
	case <-f.release:
		return []string{"tcp://192.0.2.10:22000"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (*voelUnansweredFinder) Error() error                            { return nil }
func (*voelUnansweredFinder) String() string                          { return "voel unanswered finder" }
func (*voelUnansweredFinder) Cache() map[protocol.DeviceID]CacheEntry { return nil }

// TestVoelLookupDoesNotHoldConfigurationCommit pins the lock scope of Lookup: a lookup that is
// still waiting on its server must not hold the configuration commit every config change waits
// for, nor the status read behind it. Upstream held the read lock across the network call, so a
// commit (and ChildErrors queued behind its write lock) waited out the lookup's request timeout.
func TestVoelLookupDoesNotHoldConfigurationCommit(t *testing.T) {
	const server = "https://voel-discovery.invalid:8443/"
	finder := &voelUnansweredFinder{entered: make(chan struct{}, 1), release: make(chan struct{})}
	released := false
	release := func() {
		if !released {
			released = true
			close(finder.release)
		}
	}
	t.Cleanup(release)
	m := &manager{finders: map[string]cachedFinder{
		globalDiscoveryIdentity(server): {Finder: finder, cacheTime: 5 * time.Minute, negCacheTime: time.Minute, cache: newCache()},
	}}
	// The configuration keeps exactly this server, so the commit is the no-op a rename or a folder
	// pause is to discovery: it adds and removes nothing and only needs the lock.
	cfg := config.Configuration{Options: config.OptionsConfiguration{GlobalAnnEnabled: true, RawGlobalAnnServers: []string{server}}}

	device := protocol.NewDeviceID([]byte("voel-unanswered-peer"))
	type lookup struct {
		addresses []string
		err       error
	}
	looked := make(chan lookup, 1)
	go func() {
		addresses, err := m.Lookup(context.Background(), device)
		looked <- lookup{addresses, err}
	}()
	select {
	case <-finder.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the lookup never reached the finder")
	}

	committed := make(chan struct{})
	go func() {
		m.CommitConfiguration(cfg, cfg)
		close(committed)
	}()
	childErrors := make(chan map[string]error, 1)
	go func() { childErrors <- m.ChildErrors() }()
	deadline := time.After(2 * time.Second)
	for pending := 2; pending > 0; pending-- {
		select {
		case <-committed:
			committed = nil
		case children := <-childErrors:
			if _, ok := children["voel unanswered finder"]; !ok || len(children) != 1 {
				t.Fatalf("ChildErrors answered %v", children)
			}
		case <-deadline:
			t.Fatalf("an unanswered lookup held the configuration commit (committed=%v) or ChildErrors", committed == nil)
		}
	}
	select {
	case result := <-looked:
		t.Fatalf("the lookup settled before its server answered: %+v", result)
	default:
	}

	// The lookup itself is unchanged: once the server answers, its result is returned and cached.
	release()
	select {
	case result := <-looked:
		if result.err != nil || !reflect.DeepEqual(result.addresses, []string{"tcp://192.0.2.10:22000"}) {
			t.Fatalf("lookup answered %v, %v", result.addresses, result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the released lookup never returned")
	}
	if entry, ok := m.finders[globalDiscoveryIdentity(server)].cache.Get(device); !ok || !entry.found {
		t.Fatalf("the answered lookup was not cached: %+v", entry)
	}
}
