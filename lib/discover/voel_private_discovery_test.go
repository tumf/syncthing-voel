package discover

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/syncthing/syncthing/lib/protocol"
)

type voelAddresses []string

func (a voelAddresses) ExternalAddresses() []string { return a }
func (a voelAddresses) AllAddresses() []string      { return a }

func voelClient(t *testing.T, server string) *globalClient {
	t.Helper()
	c, err := NewGlobal(server, tls.Certificate{}, voelAddresses{"tcp://100.101.102.103:22000"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.(*globalClient)
}

func voelAnnounce(c *globalClient) error {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.sendAnnouncement(ctx, timer)
	return c.Error()
}

func TestVoelPrivateDiscoveryPinSuccessAndLookupAddresses(t *testing.T) {
	want := []string{"tcp://100.101.102.103:22000", "tcp://10.77.88.99:22001", "quic://192.168.77.88:22000"}
	var posts atomic.Int64
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			var ann announcement
			if err := json.Unmarshal(body, &ann); err != nil || !reflect.DeepEqual(ann.Addresses, want[:1]) {
				t.Errorf("announcement=%s error=%v", body, err)
			}
			posts.Add(1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		json.NewEncoder(w).Encode(announcement{Addresses: want})
	}))
	defer s.Close()
	pin := protocol.NewDeviceID(s.Certificate().Raw)
	c := voelClient(t, s.URL+"?id="+pin.String())
	if err := voelAnnounce(c); err != nil {
		t.Fatal(err)
	}
	got, err := c.Lookup(context.Background(), pin)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("lookup=%v error=%v", got, err)
	}
	if posts.Load() != 1 {
		t.Fatalf("posts=%d", posts.Load())
	}
}

func TestVoelPrivateDiscoveryUntrustedCA(t *testing.T) {
	for _, mode := range []string{"announce", "lookup"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int64
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1) }))
			defer s.Close()
			c := voelClient(t, s.URL)
			var err error
			if mode == "announce" {
				err = voelAnnounce(c)
			} else {
				_, err = c.Lookup(context.Background(), protocol.DeviceID{})
			}
			var unknown x509.UnknownAuthorityError
			if !errors.As(err, &unknown) {
				t.Fatalf("expected untrusted CA, got %v", err)
			}
			if requests.Load() != 0 {
				t.Fatalf("untrusted CA HTTP requests=%d", requests.Load())
			}
		})
	}
}

func TestVoelPrivateDiscoveryRedirects(t *testing.T) {
	for _, mode := range []string{"announce", "lookup"} {
		for _, sameOrigin := range []bool{true, false} {
			for _, status := range []int{301, 302, 303, 307, 308} {
				t.Run(fmt.Sprintf("%s/sameOrigin=%t/status=%d", mode, sameOrigin, status), func(t *testing.T) {
					var sourceHits, targetHits atomic.Int64
					target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						targetHits.Add(1)
						w.Write([]byte(`{"addresses":[]}`))
					}))
					defer target.Close()
					source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/target" {
							targetHits.Add(1)
							w.Write([]byte(`{"addresses":[]}`))
							return
						}
						sourceHits.Add(1)
						location := target.URL + "/target"
						if sameOrigin {
							location = "/target"
						}
						http.Redirect(w, r, location, status)
					}))
					defer source.Close()
					pin := protocol.NewDeviceID(source.Certificate().Raw)
					c := voelClient(t, source.URL+"?id="+pin.String())
					var err error
					if mode == "announce" {
						err = voelAnnounce(c)
					} else {
						_, err = c.Lookup(context.Background(), pin)
					}
					if err == nil || !strings.Contains(err.Error(), "discovery redirects not allowed") {
						t.Errorf("redirect error = %v", err)
					}
					if sourceHits.Load() != 1 || targetHits.Load() != 0 {
						t.Errorf("source requests=%d redirected requests=%d", sourceHits.Load(), targetHits.Load())
					}
				})
			}
		}
	}
}

func TestVoelPrivateDiscoveryWrongPinBeforeHTTP(t *testing.T) {
	for _, mode := range []string{"announce", "lookup"} {
		t.Run(mode, func(t *testing.T) {
			var requests, bodyBytes atomic.Int64
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				body, _ := io.ReadAll(r.Body)
				bodyBytes.Add(int64(len(body)))
				w.Write([]byte(`{"addresses":[]}`))
			}))
			defer s.Close()
			wrong := protocol.NewDeviceID([]byte("not the server certificate"))
			c := voelClient(t, s.URL+"?id="+wrong.String())
			var err error
			if mode == "announce" {
				err = voelAnnounce(c)
			} else {
				_, err = c.Lookup(context.Background(), wrong)
			}
			if err == nil || !strings.Contains(err.Error(), "incorrect device id") {
				t.Fatalf("wrong pin error = %v", err)
			}
			if requests.Load() != 0 || bodyBytes.Load() != 0 {
				t.Fatalf("wrong pin leaked HTTP: requests=%d bodyBytes=%d", requests.Load(), bodyBytes.Load())
			}
		})
	}
}
