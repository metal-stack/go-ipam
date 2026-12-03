package service

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"connectrpc.com/connect"
	goipam "github.com/metal-stack/go-ipam"
	v1 "github.com/metal-stack/go-ipam/api/v1"
	"github.com/metal-stack/go-ipam/api/v1/apiv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIpamService(t *testing.T) {
	t.Parallel()
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	mux := http.NewServeMux()
	mux.Handle(apiv1connect.NewIpamServiceHandler(
		New(log, goipam.New(t.Context())),
	))
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	connectClient := apiv1connect.NewIpamServiceClient(
		server.Client(),
		server.URL,
	)
	grpcClient := apiv1connect.NewIpamServiceClient(
		server.Client(),
		server.URL,
		connect.WithGRPC(),
	)
	clients := []apiv1connect.IpamServiceClient{connectClient, grpcClient}

	t.Run("CreateDeleteGetPrefix", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{
				Cidr: fmt.Sprintf("192.169.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, result.GetPrefix().GetCidr(), fmt.Sprintf("192.169.%d.0/24", counter))

			getresult, err := client.GetPrefix(t.Context(), &v1.GetPrefixRequest{
				Cidr: fmt.Sprintf("192.169.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, getresult.GetPrefix().GetCidr(), fmt.Sprintf("192.169.%d.0/24", counter))

			deleteresult, err := client.DeletePrefix(t.Context(), &v1.DeletePrefixRequest{
				Cidr: fmt.Sprintf("192.169.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, deleteresult.GetPrefix().GetCidr(), fmt.Sprintf("192.169.%d.0/24", counter))

			_, err = client.GetPrefix(t.Context(), &v1.GetPrefixRequest{
				Cidr: fmt.Sprintf("192.169.%d.0/24", counter),
			})
			// FIXME with PrefixFrom returns error refactoring
			// nolint:testifylint
			require.Error(t, err, fmt.Errorf("prefix:'192.169.%d.0/24' not found", counter))

			counter++
		}
	})

	t.Run("AcquireReleaseChildPrefix", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{
				Cidr: fmt.Sprintf("192.167.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, result.GetPrefix().GetCidr(), fmt.Sprintf("192.167.%d.0/24", counter))

			acquireresult, err := client.AcquireChildPrefix(t.Context(), &v1.AcquireChildPrefixRequest{
				Cidr:   fmt.Sprintf("192.167.%d.0/24", counter),
				Length: 28,
			})
			require.NoError(t, err)
			assert.Equal(t, acquireresult.GetPrefix().GetCidr(), fmt.Sprintf("192.167.%d.0/28", counter))

			releaseresult, err := client.ReleaseChildPrefix(t.Context(), &v1.ReleaseChildPrefixRequest{
				Cidr: acquireresult.GetPrefix().GetCidr(),
			})
			require.NoError(t, err)
			assert.Equal(t, releaseresult.GetPrefix().GetCidr(), acquireresult.GetPrefix().GetCidr())

			counter++
		}
	})

	t.Run("AcquireReleaseIP", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{
				Cidr: fmt.Sprintf("192.166.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, result.GetPrefix().GetCidr(), fmt.Sprintf("192.166.%d.0/24", counter))

			acquireresult, err := client.AcquireIP(t.Context(), &v1.AcquireIPRequest{
				PrefixCidr: fmt.Sprintf("192.166.%d.0/24", counter),
			})
			require.NoError(t, err)
			assert.Equal(t, acquireresult.GetIp().GetIp(), fmt.Sprintf("192.166.%d.1", counter))

			releaseresult, err := client.ReleaseIP(t.Context(), &v1.ReleaseIPRequest{
				PrefixCidr: fmt.Sprintf("192.166.%d.0/24", counter),
				Ip:         acquireresult.GetIp().GetIp(),
			})
			require.NoError(t, err)
			assert.Equal(t, releaseresult.GetIp().GetIp(), fmt.Sprintf("192.166.%d.1", counter))

			counter++
		}
	})

	t.Run("CreateDeleteGetPrefixNamespaced", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			namespace := fmt.Sprintf("testns-%d", counter)
			_, err := client.CreateNamespace(t.Context(), &v1.CreateNamespaceRequest{Namespace: namespace})
			require.NoError(t, err)

			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{
				Cidr:      "192.169.0.0/24",
				Namespace: &namespace,
			})
			require.NoError(t, err)
			assert.Equal(t, "192.169.0.0/24", result.GetPrefix().GetCidr())

			getresult, err := client.GetPrefix(t.Context(), &v1.GetPrefixRequest{
				Cidr:      "192.169.0.0/24",
				Namespace: &namespace,
			})
			require.NoError(t, err)
			assert.Equal(t, "192.169.0.0/24", getresult.GetPrefix().GetCidr())

			deleteresult, err := client.DeletePrefix(t.Context(), &v1.DeletePrefixRequest{
				Cidr:      "192.169.0.0/24",
				Namespace: &namespace,
			})
			require.NoError(t, err)
			assert.Equal(t, "192.169.0.0/24", deleteresult.GetPrefix().GetCidr())

			_, err = client.GetPrefix(t.Context(), &v1.GetPrefixRequest{
				Cidr:      "192.169.0.0/24",
				Namespace: &namespace,
			})
			require.Error(t, err, "prefix:'192.169.0.0/24' not found")
			counter++
		}
	})
	t.Run("NetworkAndBroadcastAllocatable", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			cidr := fmt.Sprintf("10.77.%d.0/29", counter)
			network := fmt.Sprintf("10.77.%d.0", counter)
			broadcast := fmt.Sprintf("10.77.%d.7", counter)

			// created without reservation, network and broadcast are allocatable
			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{
				Cidr:                           cidr,
				NetworkAndBroadcastAllocatable: true,
			})
			require.NoError(t, err)
			assert.True(t, result.GetPrefix().GetNetworkAndBroadcastAllocatable())

			getresult, err := client.GetPrefix(t.Context(), &v1.GetPrefixRequest{Cidr: cidr})
			require.NoError(t, err)
			assert.True(t, getresult.GetPrefix().GetNetworkAndBroadcastAllocatable())

			for _, ip := range []string{network, broadcast} {
				ipresult, err := client.AcquireIP(t.Context(), &v1.AcquireIPRequest{
					PrefixCidr: cidr,
					Ip:         &ip,
				})
				require.NoError(t, err)
				assert.Equal(t, ip, ipresult.GetIp().GetIp())
			}
			listresult, err := client.ListIPs(t.Context(), &v1.ListIPsRequest{PrefixCidr: cidr})
			require.NoError(t, err)
			assert.ElementsMatch(t, []string{network, broadcast}, listresult.GetIp())

			usage, err := client.PrefixUsage(t.Context(), &v1.PrefixUsageRequest{Cidr: cidr})
			require.NoError(t, err)
			assert.Equal(t, uint64(8), usage.GetAvailableIps())
			assert.Equal(t, uint64(2), usage.GetAcquiredIps())

			// they are ordinary allocations and can be released
			_, err = client.ReleaseIP(t.Context(), &v1.ReleaseIPRequest{
				PrefixCidr: cidr,
				Ip:         network,
			})
			require.NoError(t, err)
			counter++
		}
	})
	t.Run("NetworkAndBroadcastReservedByDefault", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			cidr := fmt.Sprintf("10.78.%d.0/29", counter)
			network := fmt.Sprintf("10.78.%d.0", counter)
			broadcast := fmt.Sprintf("10.78.%d.7", counter)

			result, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{Cidr: cidr})
			require.NoError(t, err)
			assert.False(t, result.GetPrefix().GetNetworkAndBroadcastAllocatable())

			usage, err := client.PrefixUsage(t.Context(), &v1.PrefixUsageRequest{Cidr: cidr})
			require.NoError(t, err)
			assert.Equal(t, uint64(6), usage.GetAvailableIps())
			assert.Equal(t, uint64(0), usage.GetAcquiredIps())

			var connectErr *connect.Error
			for _, reserved := range []string{network, broadcast} {
				_, err = client.AcquireIP(t.Context(), &v1.AcquireIPRequest{
					PrefixCidr: cidr,
					Ip:         &reserved,
				})
				require.Error(t, err)
				require.ErrorAs(t, err, &connectErr)
				assert.Equal(t, connect.CodeAlreadyExists, connectErr.Code())

				// a reserved address is not an allocation and cannot be released
				_, err = client.ReleaseIP(t.Context(), &v1.ReleaseIPRequest{
					PrefixCidr: cidr,
					Ip:         reserved,
				})
				require.Error(t, err)
				require.ErrorAs(t, err, &connectErr)
				assert.Equal(t, connect.CodeInvalidArgument, connectErr.Code())
			}
			counter++
		}
	})
	t.Run("SetPrefixNetworkAndBroadcastAllocatable", func(t *testing.T) {
		counter := 0
		for _, client := range clients {
			cidr := fmt.Sprintf("10.79.%d.0/29", counter)
			network := fmt.Sprintf("10.79.%d.0", counter)
			broadcast := fmt.Sprintf("10.79.%d.7", counter)

			_, err := client.CreatePrefix(t.Context(), &v1.CreatePrefixRequest{Cidr: cidr})
			require.NoError(t, err)

			// making the addresses allocatable is always possible
			setresult, err := client.SetPrefixNetworkAndBroadcastAllocatable(t.Context(), &v1.SetPrefixNetworkAndBroadcastAllocatableRequest{
				Cidr:                           cidr,
				NetworkAndBroadcastAllocatable: true,
			})
			require.NoError(t, err)
			assert.True(t, setresult.GetPrefix().GetNetworkAndBroadcastAllocatable())

			ipresult, err := client.AcquireIP(t.Context(), &v1.AcquireIPRequest{
				PrefixCidr: cidr,
				Ip:         &network,
			})
			require.NoError(t, err)
			assert.Equal(t, network, ipresult.GetIp().GetIp())

			// reserving fails while the network address is allocated
			_, err = client.SetPrefixNetworkAndBroadcastAllocatable(t.Context(), &v1.SetPrefixNetworkAndBroadcastAllocatableRequest{
				Cidr: cidr,
			})
			require.Error(t, err)
			var connectErr *connect.Error
			require.ErrorAs(t, err, &connectErr)
			assert.Equal(t, connect.CodeAlreadyExists, connectErr.Code())

			// after releasing it, reserving works and both addresses are blocked
			_, err = client.ReleaseIP(t.Context(), &v1.ReleaseIPRequest{
				PrefixCidr: cidr,
				Ip:         network,
			})
			require.NoError(t, err)
			setresult, err = client.SetPrefixNetworkAndBroadcastAllocatable(t.Context(), &v1.SetPrefixNetworkAndBroadcastAllocatableRequest{
				Cidr: cidr,
			})
			require.NoError(t, err)
			assert.False(t, setresult.GetPrefix().GetNetworkAndBroadcastAllocatable())

			_, err = client.AcquireIP(t.Context(), &v1.AcquireIPRequest{
				PrefixCidr: cidr,
				Ip:         &broadcast,
			})
			require.Error(t, err)

			// unknown prefix
			_, err = client.SetPrefixNetworkAndBroadcastAllocatable(t.Context(), &v1.SetPrefixNetworkAndBroadcastAllocatableRequest{
				Cidr:                           fmt.Sprintf("10.80.%d.0/29", counter),
				NetworkAndBroadcastAllocatable: true,
			})
			require.Error(t, err)
			require.ErrorAs(t, err, &connectErr)
			assert.Equal(t, connect.CodeNotFound, connectErr.Code())
			counter++
		}
	})
}

func TestIpamService_ListPrefixesNamespaced(t *testing.T) {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	mux := http.NewServeMux()
	mux.Handle(apiv1connect.NewIpamServiceHandler(
		New(log, goipam.New(t.Context())),
	))
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	client := apiv1connect.NewIpamServiceClient(server.Client(), server.URL)

	ctx := t.Context()

	_, err := client.CreatePrefix(ctx, &v1.CreatePrefixRequest{Cidr: "10.100.0.0/14"})
	require.NoError(t, err)

	namespace := "p1"
	_, err = client.CreateNamespace(ctx, &v1.CreateNamespaceRequest{Namespace: namespace})
	require.NoError(t, err)
	_, err = client.CreatePrefix(ctx, &v1.CreatePrefixRequest{Cidr: "10.100.0.0/22", Namespace: &namespace})
	require.NoError(t, err)

	resp, err := client.ListPrefixes(ctx, &v1.ListPrefixesRequest{Namespace: &namespace})
	require.NoError(t, err)
	require.Len(t, resp.GetPrefixes(), 1)
	assert.Equal(t, "10.100.0.0/22", resp.GetPrefixes()[0].GetCidr())
}
