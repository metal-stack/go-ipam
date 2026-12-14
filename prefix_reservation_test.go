package ipam

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewPrefixNetworkAndBroadcastAllocatable(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "192.168.4.0/30", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())

		// network and broadcast are allocatable
		ip, err := ipam.AcquireSpecificIP(ctx, prefix.Cidr, "192.168.4.0")
		require.NoError(t, err)
		require.Equal(t, "192.168.4.0", ip.IP.String())
		ip, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "192.168.4.3")
		require.NoError(t, err)
		require.Equal(t, "192.168.4.3", ip.IP.String())

		// all 4 addresses of the /30 are usable
		_, err = ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		_, err = ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		_, err = ipam.AcquireIP(ctx, prefix.Cidr)
		require.ErrorIs(t, err, ErrNoIPAvailable)
	})
}

func TestNewPrefixReservesNetworkAndBroadcastByDefault(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "192.168.5.0/30")
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())

		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "192.168.5.0")
		require.ErrorIs(t, err, ErrAlreadyAllocated)
		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "192.168.5.3")
		require.ErrorIs(t, err, ErrAlreadyAllocated)
	})
}

func TestAllocatablePrefixDeleteGuard(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.97.0.0/30", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)

		// a single allocated ip must prevent deletion
		ip, err := ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		_, err = ipam.DeletePrefix(ctx, prefix.Cidr)
		require.Error(t, err)

		_, err = ipam.ReleaseIP(ctx, ip)
		require.NoError(t, err)
		_, err = ipam.DeletePrefix(ctx, prefix.Cidr)
		require.NoError(t, err)
	})
}

func TestNetworkAndBroadcastAllocatableIPv6(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "2001:db8:99::/126", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)

		// the network address is allocatable, all 4 addresses are usable
		ip, err := ipam.AcquireSpecificIP(ctx, prefix.Cidr, "2001:db8:99::")
		require.NoError(t, err)
		require.Equal(t, "2001:db8:99::", ip.IP.String())
		for range 3 {
			_, err = ipam.AcquireIP(ctx, prefix.Cidr)
			require.NoError(t, err)
		}
		_, err = ipam.AcquireIP(ctx, prefix.Cidr)
		require.ErrorIs(t, err, ErrNoIPAvailable)
	})
}

func TestNetworkAndBroadcastAllocatableJSONRoundTrip(t *testing.T) {
	p := &Prefix{
		Cidr:                           "192.168.6.0/24",
		ips:                            map[string]bool{},
		availableChildPrefixes:         map[string]bool{},
		networkAndBroadcastAllocatable: true,
	}
	js, err := p.toJSON()
	require.NoError(t, err)
	restored, err := fromJSON(js)
	require.NoError(t, err)
	require.True(t, restored.NetworkAndBroadcastAllocatable())

	// default stays reserved
	p.networkAndBroadcastAllocatable = false
	js, err = p.toJSON()
	require.NoError(t, err)
	restored, err = fromJSON(js)
	require.NoError(t, err)
	require.False(t, restored.NetworkAndBroadcastAllocatable())
}

func TestUsageNetworkAndBroadcastAllocatable(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		// reserved prefix: the network and broadcast address reduce the
		// available count and do not count as acquired
		reserved, err := ipam.NewPrefix(ctx, "10.96.0.0/29")
		require.NoError(t, err)
		require.Equal(t, uint64(6), reserved.availableips())
		require.Equal(t, uint64(0), reserved.acquiredips())
		_, err = ipam.AcquireIP(ctx, reserved.Cidr)
		require.NoError(t, err)
		reserved, err = ipam.PrefixFrom(ctx, reserved.Cidr)
		require.NoError(t, err)
		require.Equal(t, uint64(6), reserved.availableips())
		require.Equal(t, uint64(1), reserved.acquiredips())

		// allocatable prefix: all addresses count as available
		allocatable, err := ipam.NewPrefix(ctx, "10.96.1.0/29", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.Equal(t, uint64(8), allocatable.availableips())
		require.Equal(t, uint64(0), allocatable.acquiredips())
		_, err = ipam.AcquireSpecificIP(ctx, allocatable.Cidr, "10.96.1.0")
		require.NoError(t, err)
		allocatable, err = ipam.PrefixFrom(ctx, allocatable.Cidr)
		require.NoError(t, err)
		require.Equal(t, uint64(8), allocatable.availableips())
		require.Equal(t, uint64(1), allocatable.acquiredips())
	})
}

// acquireAll acquires ips until the prefix is exhausted.
func acquireAll(t *testing.T, ipam *ipamer, cidr string) []string {
	t.Helper()
	var ips []string
	for {
		ip, err := ipam.AcquireIP(t.Context(), cidr)
		if err != nil {
			require.ErrorIs(t, err, ErrNoIPAvailable)
			return ips
		}
		ips = append(ips, ip.IP.String())
	}
}

func TestListIPsNetworkAndBroadcastAllocatable(t *testing.T) {
	ctx := t.Context()
	listed := func(t *testing.T, ipam *ipamer, cidr string) []string {
		t.Helper()
		ips, err := ipam.ListIPs(ctx, cidr)
		require.NoError(t, err)
		result := make([]string, 0, len(ips))
		for _, ip := range ips {
			result = append(result, ip.IP.String())
		}
		return result
	}
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		// reserved addresses are not allocations and are not listed
		reserved, err := ipam.NewPrefix(ctx, "10.90.0.0/29")
		require.NoError(t, err)
		require.Empty(t, listed(t, ipam, reserved.Cidr))

		// allocatable: nothing is allocated at creation, the network and
		// broadcast address are listed like any other address once acquired
		allocatable, err := ipam.NewPrefix(ctx, "10.90.1.0/29", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.Empty(t, listed(t, ipam, allocatable.Cidr))
		for _, ip := range []string{"10.90.1.0", "10.90.1.2", "10.90.1.7"} {
			_, err = ipam.AcquireSpecificIP(ctx, allocatable.Cidr, ip)
			require.NoError(t, err)
		}
		require.ElementsMatch(t, []string{"10.90.1.0", "10.90.1.2", "10.90.1.7"}, listed(t, ipam, allocatable.Cidr))

		allocatable6, err := ipam.NewPrefix(ctx, "2001:db8:90::/126", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		_, err = ipam.AcquireSpecificIP(ctx, allocatable6.Cidr, "2001:db8:90::")
		require.NoError(t, err)
		require.Equal(t, []string{"2001:db8:90::"}, listed(t, ipam, allocatable6.Cidr))
	})
}

func TestOldJSONWithoutAllocatableFlagIsReserved(t *testing.T) {
	// as written by a version before the flag existed
	old := `{"Cidr":"192.168.7.0/30","ParentCidr":"","AvailableChildPrefixes":{},"ChildPrefixLength":0,"IsParent":false,"IPs":{"192.168.7.0":true,"192.168.7.1":true,"192.168.7.3":true},"Version":3}`
	p, err := fromJSON([]byte(old))
	require.NoError(t, err)
	require.False(t, p.NetworkAndBroadcastAllocatable())
	require.Equal(t, "ip:1/2", usageString(&p))
	require.True(t, p.hasIPs())

	// the flag is only written when set, so reserved prefixes stay
	// byte-compatible with older versions
	js, err := p.toJSON()
	require.NoError(t, err)
	require.NotContains(t, string(js), "NetworkAndBroadcastAllocatable")
}

func TestNetworkAndBroadcastAllocatableGobRoundTrip(t *testing.T) {
	for _, allocatable := range []bool{true, false} {
		p := &Prefix{
			Cidr:                           "192.168.8.0/24",
			ips:                            map[string]bool{"192.168.8.1": true},
			availableChildPrefixes:         map[string]bool{},
			networkAndBroadcastAllocatable: allocatable,
		}
		buf, err := p.GobEncode()
		require.NoError(t, err)
		var restored Prefix
		require.NoError(t, restored.GobDecode(buf))
		require.Equal(t, allocatable, restored.NetworkAndBroadcastAllocatable())
		require.Equal(t, p.ips, restored.ips)
	}
}

// hasIPs guards prefix deletion, acquiredips feeds the usage. Both have to
// agree on what an allocation is in every state of the stored ips.
func TestPrefixAcquiredIPsAndHasIPs(t *testing.T) {
	tests := []struct {
		name          string
		cidr          string
		allocatable   bool
		ips           []string
		wantAcquired  uint64
		wantAvailable uint64
	}{
		{
			name:          "reserved, fresh",
			cidr:          "10.0.0.0/29",
			ips:           []string{"10.0.0.0", "10.0.0.7"},
			wantAcquired:  0,
			wantAvailable: 6,
		},
		{
			name:          "reserved, one host",
			cidr:          "10.0.0.0/29",
			ips:           []string{"10.0.0.0", "10.0.0.3", "10.0.0.7"},
			wantAcquired:  1,
			wantAvailable: 6,
		},
		{
			name:          "reserved, full",
			cidr:          "10.0.0.0/30",
			ips:           []string{"10.0.0.0", "10.0.0.1", "10.0.0.2", "10.0.0.3"},
			wantAcquired:  2,
			wantAvailable: 2,
		},
		{
			name:          "reserved, network entry missing",
			cidr:          "10.0.0.0/29",
			ips:           []string{"10.0.0.7"},
			wantAcquired:  0,
			wantAvailable: 6,
		},
		{
			name:          "reserved, broadcast entry missing, one host",
			cidr:          "10.0.0.0/29",
			ips:           []string{"10.0.0.0", "10.0.0.1"},
			wantAcquired:  1,
			wantAvailable: 6,
		},
		{
			name:          "reserved, both entries missing, two hosts",
			cidr:          "10.0.0.0/29",
			ips:           []string{"10.0.0.1", "10.0.0.2"},
			wantAcquired:  2,
			wantAvailable: 6,
		},
		{
			name:          "reserved, no entries at all",
			cidr:          "10.0.0.0/29",
			wantAcquired:  0,
			wantAvailable: 6,
		},
		{
			name:          "reserved /31",
			cidr:          "10.0.0.0/31",
			ips:           []string{"10.0.0.0", "10.0.0.1"},
			wantAcquired:  0,
			wantAvailable: 0,
		},
		{
			name:          "reserved /32",
			cidr:          "10.0.0.0/32",
			ips:           []string{"10.0.0.0"},
			wantAcquired:  0,
			wantAvailable: 0,
		},
		{
			name:          "reserved IPv6, fresh",
			cidr:          "2001:db8::/126",
			ips:           []string{"2001:db8::"},
			wantAcquired:  0,
			wantAvailable: 3,
		},
		{
			name:          "reserved IPv6, last address is a host",
			cidr:          "2001:db8::/126",
			ips:           []string{"2001:db8::", "2001:db8::3"},
			wantAcquired:  1,
			wantAvailable: 3,
		},
		{
			name:          "reserved IPv6, network entry missing, one host",
			cidr:          "2001:db8::/126",
			ips:           []string{"2001:db8::1"},
			wantAcquired:  1,
			wantAvailable: 3,
		},
		{
			name:          "allocatable, fresh",
			cidr:          "10.0.0.0/29",
			allocatable:   true,
			wantAcquired:  0,
			wantAvailable: 8,
		},
		{
			name:          "allocatable, network acquired",
			cidr:          "10.0.0.0/29",
			allocatable:   true,
			ips:           []string{"10.0.0.0"},
			wantAcquired:  1,
			wantAvailable: 8,
		},
		{
			name:          "allocatable, network and broadcast acquired",
			cidr:          "10.0.0.0/29",
			allocatable:   true,
			ips:           []string{"10.0.0.0", "10.0.0.7"},
			wantAcquired:  2,
			wantAvailable: 8,
		},
		{
			name:          "allocatable /32",
			cidr:          "10.0.0.0/32",
			allocatable:   true,
			ips:           []string{"10.0.0.0"},
			wantAcquired:  1,
			wantAvailable: 1,
		},
		{
			name:          "allocatable IPv6, network acquired",
			cidr:          "2001:db8::/126",
			allocatable:   true,
			ips:           []string{"2001:db8::"},
			wantAcquired:  1,
			wantAvailable: 4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Prefix{Cidr: tt.cidr, ips: map[string]bool{}, networkAndBroadcastAllocatable: tt.allocatable}
			for _, ip := range tt.ips {
				p.ips[ip] = true
			}
			require.Equal(t, tt.wantAcquired, p.acquiredips())
			require.Equal(t, tt.wantAvailable, p.availableips())
			require.Equal(t, tt.wantAcquired > 0, p.hasIPs())
		})
	}
}

func TestPrefixReservedAddresses(t *testing.T) {
	tests := []struct {
		name        string
		cidr        string
		allocatable bool
		want        []string
		wantErr     bool
	}{
		{
			name: "IPv4 network and broadcast",
			cidr: "10.0.0.0/29",
			want: []string{"10.0.0.0", "10.0.0.7"},
		},
		{
			name: "IPv4 /31",
			cidr: "10.0.0.0/31",
			want: []string{"10.0.0.0", "10.0.0.1"},
		},
		{
			name: "IPv4 /32 has a single address",
			cidr: "10.0.0.4/32",
			want: []string{"10.0.0.4"},
		},
		{
			name: "IPv6 has no broadcast address",
			cidr: "2001:db8::/126",
			want: []string{"2001:db8::"},
		},
		{
			name:        "allocatable IPv4",
			cidr:        "10.0.0.0/29",
			allocatable: true,
		},
		{
			name:        "allocatable IPv6",
			cidr:        "2001:db8::/126",
			allocatable: true,
		},
		{
			name:    "invalid cidr",
			cidr:    "invalid",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Prefix{Cidr: tt.cidr, networkAndBroadcastAllocatable: tt.allocatable}
			reserved, err := p.reservedAddresses()
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			var got []string
			for _, addr := range reserved {
				got = append(got, addr.String())
			}
			require.Equal(t, tt.want, got)
		})
	}
}

func TestNetworkAndBroadcastSmallestPrefixes(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		// reserved: a /31 and a /32 consist of reserved addresses only
		for _, cidr := range []string{"10.91.0.0/31", "10.91.0.4/32"} {
			prefix, err := ipam.NewPrefix(ctx, cidr)
			require.NoError(t, err)
			require.Empty(t, acquireAll(t, ipam, prefix.Cidr))
			require.Equal(t, "ip:0/0", usageString(prefix))
			_, err = ipam.DeletePrefix(ctx, prefix.Cidr)
			require.NoError(t, err)
		}

		// allocatable: every address is usable
		prefix, err := ipam.NewPrefix(ctx, "10.91.0.0/31", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.Equal(t, []string{"10.91.0.0", "10.91.0.1"}, acquireAll(t, ipam, prefix.Cidr))

		prefix, err = ipam.NewPrefix(ctx, "10.91.0.4/32", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.Equal(t, []string{"10.91.0.4"}, acquireAll(t, ipam, prefix.Cidr))
		prefix, err = ipam.PrefixFrom(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Equal(t, "ip:1/1", usageString(prefix))
	})
}

func usageString(p *Prefix) string {
	u := p.Usage()
	return u.String()
}
