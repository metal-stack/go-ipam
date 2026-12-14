package ipam

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

// tamperStoredPrefix reads the prefix as persisted, tampers with it and writes it
// back, to bring the storage into a state the public api does not produce.
func tamperStoredPrefix(t *testing.T, ipam *ipamer, cidr string, tamper func(p *Prefix)) {
	t.Helper()
	ctx := t.Context()
	p, err := ipam.storage.ReadPrefix(ctx, cidr, defaultNamespace)
	require.NoError(t, err)
	tamper(&p)
	_, err = ipam.storage.UpdatePrefix(ctx, p, defaultNamespace)
	require.NoError(t, err)
}

func TestReservedAddressesCannotBeReleased(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name     string
		cidr     string
		reserved []string
		hosts    []string
	}{
		{
			name:     "IPv4",
			cidr:     "10.95.0.0/29",
			reserved: []string{"10.95.0.0", "10.95.0.7"},
			hosts:    []string{"10.95.0.1", "10.95.0.2", "10.95.0.3", "10.95.0.4", "10.95.0.5", "10.95.0.6"},
		},
		{
			name:     "IPv6 has no broadcast address",
			cidr:     "2001:db8:95::/126",
			reserved: []string{"2001:db8:95::"},
			hosts:    []string{"2001:db8:95::1", "2001:db8:95::2", "2001:db8:95::3"},
		},
	}
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				prefix, err := ipam.NewPrefix(ctx, tt.cidr)
				require.NoError(t, err)

				for _, reserved := range tt.reserved {
					// a reservation is not an allocation: releasing it fails,
					// and not with NotFound which callers treat as "already gone"
					err = ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, reserved)
					require.Error(t, err)
					require.NotErrorIs(t, err, ErrNotFound)
					require.ErrorContains(t, err, "reserved")

					_, err = ipam.ReleaseIP(ctx, &IP{IP: netip.MustParseAddr(reserved), ParentPrefix: prefix.Cidr})
					require.Error(t, err)

					// and it stays blocked afterwards
					_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, reserved)
					require.ErrorIs(t, err, ErrAlreadyAllocated)
				}

				// only the host addresses are handed out
				require.Equal(t, tt.hosts, acquireAll(t, ipam, prefix.Cidr))
			})
		}
	})
}

// Data written by a version which allowed releasing the network or broadcast
// address can lack the reservation entries. The addresses are reserved anyway.
func TestReservedAddressesWithoutStoredEntry(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.93.0.0/29")
		require.NoError(t, err)
		tamperStoredPrefix(t, ipam, prefix.Cidr, func(p *Prefix) {
			delete(p.ips, "10.93.0.0")
			delete(p.ips, "10.93.0.7")
		})

		prefix, err = ipam.PrefixFrom(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Empty(t, prefix.ips)
		require.Equal(t, uint64(6), prefix.availableips())
		require.Equal(t, uint64(0), prefix.acquiredips())
		require.False(t, prefix.hasIPs())

		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.93.0.0")
		require.ErrorIs(t, err, ErrAlreadyAllocated)
		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.93.0.7")
		require.ErrorIs(t, err, ErrAlreadyAllocated)

		ip, err := ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Equal(t, "10.93.0.1", ip.IP.String())

		// usage and the deletion guard agree on the one allocation
		prefix, err = ipam.PrefixFrom(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Equal(t, uint64(1), prefix.acquiredips())
		require.Equal(t, "ip:1/6", usageString(prefix))
		require.True(t, prefix.hasIPs())
		_, err = ipam.DeletePrefix(ctx, prefix.Cidr)
		require.Error(t, err)

		_, err = ipam.ReleaseIP(ctx, ip)
		require.NoError(t, err)
		_, err = ipam.DeletePrefix(ctx, prefix.Cidr)
		require.NoError(t, err)
	})
}

func TestSetPrefixNetworkAndBroadcastAllocatable(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.99.0.0/29")
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())

		// unreserving is always possible
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, true)
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())

		ip, err := ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.99.0.0")
		require.NoError(t, err)
		require.Equal(t, "10.99.0.0", ip.IP.String())
		ip, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.99.0.7")
		require.NoError(t, err)
		require.Equal(t, "10.99.0.7", ip.IP.String())

		// idempotent
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, true)
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())
	})
}

func TestSetPrefixNetworkAndBroadcastNotAllocatable(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.98.0.0/29", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)

		// network address given out, re-reserving must fail
		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.98.0.0")
		require.NoError(t, err)
		_, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.ErrorIs(t, err, ErrAlreadyAllocated)

		// after releasing it, re-reserving works
		err = ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, "10.98.0.0")
		require.NoError(t, err)
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())

		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.98.0.0")
		require.ErrorIs(t, err, ErrAlreadyAllocated)
		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.98.0.7")
		require.ErrorIs(t, err, ErrAlreadyAllocated)

		// idempotent
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())
	})
}

// A reserved address must never end up with a user. Otherwise making the
// prefix allocatable would free that allocation and hand the address out twice.
func TestMakingAllocatableDoesNotFreeAllocations(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.94.0.0/29")
		require.NoError(t, err)

		// the sequence which used to move the network address to a user
		err = ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, "10.94.0.0")
		require.Error(t, err)
		first, err := ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Equal(t, "10.94.0.1", first.IP.String())

		handedOut := map[string]bool{first.IP.String(): true}
		for _, ip := range acquireAll(t, ipam, prefix.Cidr) {
			require.False(t, handedOut[ip], "ip %s handed out twice", ip)
			handedOut[ip] = true
		}
		require.Len(t, handedOut, 6)

		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, true)
		require.NoError(t, err)
		require.Equal(t, uint64(6), prefix.acquiredips())

		// exactly the two former reservations become available, no
		// previously handed out address is given out a second time
		remaining := acquireAll(t, ipam, prefix.Cidr)
		require.Equal(t, []string{"10.94.0.0", "10.94.0.7"}, remaining)
		for _, ip := range remaining {
			require.False(t, handedOut[ip], "ip %s handed out twice", ip)
		}

		// once allocatable they are ordinary allocations and can be released
		require.NoError(t, ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, "10.94.0.0"))
		require.NoError(t, ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, "10.94.0.7"))
		err = ipam.ReleaseIPFromPrefix(ctx, prefix.Cidr, "10.94.0.7")
		require.ErrorIs(t, err, ErrNotFound)
	})
}

func TestSetPrefixNetworkAndBroadcastAllocatableUsage(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.89.0.0/29")
		require.NoError(t, err)
		_, err = ipam.AcquireIP(ctx, prefix.Cidr)
		require.NoError(t, err)
		prefix, err = ipam.PrefixFrom(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.Equal(t, "ip:1/6", usageString(prefix))

		// toggling changes the available count, not the acquired count
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, true)
		require.NoError(t, err)
		require.Equal(t, "ip:1/8", usageString(prefix))
		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.NoError(t, err)
		require.Equal(t, "ip:1/6", usageString(prefix))
	})
}

func TestSetPrefixNetworkAndBroadcastAllocatableErrors(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		_, err := ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, "10.88.0.0/29", true)
		require.ErrorIs(t, err, ErrNotFound)

		// the single address of a /32 is its network address
		prefix, err := ipam.NewPrefix(ctx, "10.88.0.4/32", WithNetworkAndBroadcastAllocatable())
		require.NoError(t, err)
		require.Equal(t, []string{"10.88.0.4"}, acquireAll(t, ipam, prefix.Cidr))
		_, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.ErrorIs(t, err, ErrAlreadyAllocated)

		// the failed attempt left the prefix untouched
		prefix, err = ipam.PrefixFrom(ctx, prefix.Cidr)
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())
		require.Equal(t, "ip:1/1", usageString(prefix))
	})
}

func TestSetPrefixNetworkAndBroadcastAllocatableNamespaced(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		const cidr = "10.87.0.0/29"
		const namespace = "allocatable"
		require.NoError(t, ipam.CreateNamespace(ctx, namespace))
		nsCtx := NewContextWithNamespace(ctx, namespace)
		t.Cleanup(func() {
			_, err := ipam.DeletePrefix(nsCtx, cidr)
			require.NoError(t, err)
			require.NoError(t, ipam.DeleteNamespace(ctx, namespace))
		})

		_, err := ipam.NewPrefix(ctx, cidr)
		require.NoError(t, err)
		_, err = ipam.NewPrefix(nsCtx, cidr)
		require.NoError(t, err)

		// only the prefix in the given namespace is modified
		prefix, err := ipam.SetPrefixNetworkAndBroadcastAllocatable(nsCtx, cidr, true)
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())

		prefix, err = ipam.PrefixFrom(nsCtx, cidr)
		require.NoError(t, err)
		require.True(t, prefix.NetworkAndBroadcastAllocatable())
		prefix, err = ipam.PrefixFrom(ctx, cidr)
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())
	})
}

// Data written by a version which allowed releasing the network or broadcast
// address can lack the reservation entries. Reserving an already reserved
// prefix restores them.
func TestSetPrefixNetworkAndBroadcastAllocatableRestoresReservation(t *testing.T) {
	ctx := t.Context()
	testWithBackends(t, func(t *testing.T, ipam *ipamer) {
		prefix, err := ipam.NewPrefix(ctx, "10.86.0.0/29")
		require.NoError(t, err)
		_, err = ipam.AcquireSpecificIP(ctx, prefix.Cidr, "10.86.0.1")
		require.NoError(t, err)
		tamperStoredPrefix(t, ipam, prefix.Cidr, func(p *Prefix) {
			delete(p.ips, "10.86.0.0")
			delete(p.ips, "10.86.0.7")
		})

		prefix, err = ipam.SetPrefixNetworkAndBroadcastAllocatable(ctx, prefix.Cidr, false)
		require.NoError(t, err)
		require.False(t, prefix.NetworkAndBroadcastAllocatable())
		stored, err := ipam.storage.ReadPrefix(ctx, prefix.Cidr, defaultNamespace)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{"10.86.0.0": true, "10.86.0.1": true, "10.86.0.7": true}, stored.ips)
		require.Equal(t, "ip:1/6", usageString(&stored))
		require.Len(t, acquireAll(t, ipam, prefix.Cidr), 5)
	})
}

func TestPrefixReserveAndUnreserveAddresses(t *testing.T) {
	newPrefix := func(allocatable bool, ips ...string) *Prefix {
		p := &Prefix{Cidr: "10.0.0.0/29", ips: map[string]bool{}, networkAndBroadcastAllocatable: allocatable}
		for _, ip := range ips {
			p.ips[ip] = true
		}
		return p
	}

	t.Run("reserve allocatable prefix", func(t *testing.T) {
		p := newPrefix(true, "10.0.0.1")
		changed, err := p.reserveAddresses()
		require.NoError(t, err)
		require.True(t, changed)
		require.False(t, p.networkAndBroadcastAllocatable)
		require.Equal(t, map[string]bool{"10.0.0.0": true, "10.0.0.1": true, "10.0.0.7": true}, p.ips)
	})
	t.Run("reserve fails while network or broadcast is allocated", func(t *testing.T) {
		for _, ip := range []string{"10.0.0.0", "10.0.0.7"} {
			p := newPrefix(true, ip)
			changed, err := p.reserveAddresses()
			require.ErrorIs(t, err, ErrAlreadyAllocated)
			require.False(t, changed)
			// left untouched
			require.True(t, p.networkAndBroadcastAllocatable)
			require.Equal(t, map[string]bool{ip: true}, p.ips)
		}
	})
	t.Run("reserve reserved prefix is a noop", func(t *testing.T) {
		p := newPrefix(false, "10.0.0.0", "10.0.0.7")
		changed, err := p.reserveAddresses()
		require.NoError(t, err)
		require.False(t, changed)
	})
	t.Run("reserve reserved prefix restores missing entries", func(t *testing.T) {
		p := newPrefix(false, "10.0.0.7")
		changed, err := p.reserveAddresses()
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, map[string]bool{"10.0.0.0": true, "10.0.0.7": true}, p.ips)
	})
	t.Run("reserve IPv6 prefix only reserves the network address", func(t *testing.T) {
		p := &Prefix{Cidr: "2001:db8::/126", ips: map[string]bool{"2001:db8::3": true}, networkAndBroadcastAllocatable: true}
		changed, err := p.reserveAddresses()
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, map[string]bool{"2001:db8::": true, "2001:db8::3": true}, p.ips)
	})
	t.Run("unreserve reserved prefix", func(t *testing.T) {
		p := newPrefix(false, "10.0.0.0", "10.0.0.1", "10.0.0.7")
		changed, err := p.unreserveAddresses()
		require.NoError(t, err)
		require.True(t, changed)
		require.True(t, p.networkAndBroadcastAllocatable)
		require.Equal(t, map[string]bool{"10.0.0.1": true}, p.ips)
	})
	t.Run("unreserve allocatable prefix keeps allocations", func(t *testing.T) {
		p := newPrefix(true, "10.0.0.0", "10.0.0.7")
		changed, err := p.unreserveAddresses()
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, map[string]bool{"10.0.0.0": true, "10.0.0.7": true}, p.ips)
	})
	t.Run("invalid cidr", func(t *testing.T) {
		p := &Prefix{Cidr: "invalid", ips: map[string]bool{}}
		_, err := p.unreserveAddresses()
		require.Error(t, err)
		require.False(t, p.networkAndBroadcastAllocatable)
		p.networkAndBroadcastAllocatable = true
		_, err = p.reserveAddresses()
		require.Error(t, err)
		require.True(t, p.networkAndBroadcastAllocatable)
	})
}
