// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT
// See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.

package launch

import (
	"net"
	"testing"
	"time"
)

func TestDialableHostPort(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0.0.0.0:2014", "127.0.0.1:2014"},
		{"[::]:2014", "127.0.0.1:2014"},
		{":2014", "127.0.0.1:2014"},
		{"127.0.0.1:2014", "127.0.0.1:2014"},
		{"localhost:2014", "localhost:2014"},
		{"10.69.0.25:2014", "10.69.0.25:2014"},
		{"not-a-hostport", "not-a-hostport"},
	}
	for _, tc := range cases {
		if got := dialableHostPort(tc.in); got != tc.want {
			t.Fatalf("dialableHostPort(%q) = %q want %q", tc.in, got, tc.want)
		}
	}
}

// A sibling dashboard bound to every interface is listed as 0.0.0.0:<port> in
// instances.json. The coordinator must still see it as running.
func TestTCPListenOpenFindsAllInterfacesListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if !TCPListenOpen("0.0.0.0:"+port, 2*time.Second) {
		t.Fatalf("listener on port %s not seen through 0.0.0.0", port)
	}
}

func TestPeerShutdownURLAllInterfaces(t *testing.T) {
	got := peerShutdownURL("0.0.0.0:2014")
	want := "http://127.0.0.1:2014/api/control/shutdown"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
