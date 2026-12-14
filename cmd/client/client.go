package main

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"connectrpc.com/connect"
	compress "github.com/klauspost/connect-compress/v2"
	v1 "github.com/metal-stack/go-ipam/api/v1"
	"github.com/metal-stack/go-ipam/api/v1/apiv1connect"
	"github.com/metal-stack/v"
	"github.com/urfave/cli/v3"
)

const (
	metadataHTTPClient = "http-client"
)

// Flag definitions shared by all commands. Use the vars to look up a flag value
// by its name, e.g. cmd.String(flagCidr.Name).
// Note: cli/v3 stores parse state inside the flag structs, so the app must not
// be run concurrently, e.g. from parallel tests.
var (
	flagServerEndpoint = &cli.StringFlag{
		Name:    "grpc-server-endpoint",
		Value:   "http://localhost:9090",
		Usage:   "gRPC server endpoint",
		Sources: cli.EnvVars("GOIPAM_CLI_GRPC_SERVER_ENDPOINT"),
	}
	flagNamespace = &cli.StringFlag{
		Name:    "namespace",
		Usage:   "namespace to operate in",
		Sources: cli.EnvVars("GOIPAM_CLI_NAMESPACE"),
	}
	flagCidr = &cli.StringFlag{
		Name:  "cidr",
		Usage: "cidr of the prefix",
	}
	flagNetworkAndBroadcastAllocatable = &cli.BoolFlag{
		Name:  "network-and-broadcast-allocatable",
		Usage: "make the network and (IPv4) broadcast address of the prefix allocatable",
	}
	flagSetNetworkAndBroadcastAllocatable = &cli.BoolFlag{
		Name:     "network-and-broadcast-allocatable",
		Usage:    "make the network and (IPv4) broadcast address of the prefix allocatable (true) or reserved (false)",
		Required: true,
	}
	flagParent = &cli.StringFlag{
		Name:  "parent",
		Usage: "parent prefix to acquire the child prefix from",
	}
	flagLength = &cli.UintFlag{
		Name:  "length",
		Usage: "length of the child prefix to acquire",
	}
	flagChildCidr = &cli.StringFlag{
		Name:  "child-cidr",
		Usage: "specific child cidr to acquire instead of a length",
	}
	flagPrefix = &cli.StringFlag{
		Name:  "prefix",
		Usage: "prefix the ip belongs to",
	}
	flagIP = &cli.StringFlag{
		Name:  "ip",
		Usage: "ip to acquire or release, acquires the next available one if omitted",
	}
	flagFile = &cli.StringFlag{
		Name:  "file",
		Usage: "file containing the json dump to restore",
	}
)

func main() {
	err := newApp().Run(context.Background(), os.Args)
	if err != nil {
		fmt.Println(err.Error())
		os.Exit(1)
	}
}

func newApp() *cli.Command {
	return &cli.Command{
		Name:    "cli",
		Usage:   "cli for go-ipam",
		Version: v.V.String(),
		Flags: []cli.Flag{
			flagServerEndpoint,
		},
		Commands: []*cli.Command{
			{
				Name:    "prefix",
				Aliases: []string{"p"},
				Usage:   "prefix manipulation",
				Commands: []*cli.Command{
					{
						Name:  "create",
						Usage: "create a prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
							flagNetworkAndBroadcastAllocatable,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.CreatePrefix(ctx, &v1.CreatePrefixRequest{
								Cidr:                           cmd.String(flagCidr.Name),
								Namespace:                      namespace(cmd),
								NetworkAndBroadcastAllocatable: cmd.Bool(flagNetworkAndBroadcastAllocatable.Name),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "prefix:%q created\n", result.GetPrefix().GetCidr())
							return nil
						},
					},
					{
						Name:  "get",
						Usage: "get a prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.GetPrefix(ctx, &v1.GetPrefixRequest{
								Cidr:      cmd.String(flagCidr.Name),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "prefix:%q parent:%q network and broadcast allocatable:%t\n", result.GetPrefix().GetCidr(), result.GetPrefix().GetParentCidr(), result.GetPrefix().GetNetworkAndBroadcastAllocatable())
							return nil
						},
					},
					{
						Name:  "update",
						Usage: "update a prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
							flagSetNetworkAndBroadcastAllocatable,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.SetPrefixNetworkAndBroadcastAllocatable(ctx, &v1.SetPrefixNetworkAndBroadcastAllocatableRequest{
								Cidr:                           cmd.String(flagCidr.Name),
								Namespace:                      namespace(cmd),
								NetworkAndBroadcastAllocatable: cmd.Bool(flagSetNetworkAndBroadcastAllocatable.Name),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "prefix:%q network and broadcast allocatable:%t\n", result.GetPrefix().GetCidr(), result.GetPrefix().GetNetworkAndBroadcastAllocatable())
							return nil
						},
					},
					{
						Name:  "acquire",
						Usage: "acquire a child prefix",
						Flags: []cli.Flag{
							flagParent,
							flagLength,
							flagChildCidr,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.AcquireChildPrefix(ctx, &v1.AcquireChildPrefixRequest{
								Cidr:      cmd.String(flagParent.Name),
								Length:    uint32(cmd.Uint(flagLength.Name)), // nolint:gosec
								ChildCidr: optionalString(cmd, flagChildCidr.Name),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "child prefix:%q from %q created\n", result.GetPrefix().GetCidr(), result.GetPrefix().GetParentCidr())
							return nil
						},
					},
					{
						Name:  "release",
						Usage: "release a child prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.ReleaseChildPrefix(ctx, &v1.ReleaseChildPrefixRequest{
								Cidr:      cmd.String(flagCidr.Name),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							if result == nil || result.GetPrefix() == nil {
								return fmt.Errorf("result contains no prefix")
							}
							printOut(cmd, "child prefix:%q from %q released\n", result.GetPrefix().GetCidr(), result.GetPrefix().GetParentCidr())
							return nil
						},
					},
					{
						Name:  "list",
						Usage: "list all prefixes",
						Flags: []cli.Flag{
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.ListPrefixes(ctx, &v1.ListPrefixesRequest{
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							for _, p := range result.GetPrefixes() {
								printOut(cmd, "Prefix:%q parent:%q\n", p.GetCidr(), p.GetParentCidr())
							}
							return nil
						},
					},
					{
						Name:  "usage",
						Usage: "get the usage of a prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.PrefixUsage(ctx, &v1.PrefixUsageRequest{
								Cidr:      cmd.String(flagCidr.Name),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "prefix:%q available ips:%d acquired ips:%d available smallest prefixes:%d acquired prefixes:%d\n",
								cmd.String(flagCidr.Name),
								result.GetAvailableIps(),
								result.GetAcquiredIps(),
								result.GetAvailableSmallestPrefixes(),
								result.GetAcquiredPrefixes(),
							)
							for _, p := range result.GetAvailablePrefixes() {
								printOut(cmd, "available prefix:%q\n", p)
							}
							return nil
						},
					},
					{
						Name:  "delete",
						Usage: "delete a prefix",
						Flags: []cli.Flag{
							flagCidr,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.DeletePrefix(ctx, &v1.DeletePrefixRequest{
								Cidr:      cmd.String(flagCidr.Name),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "prefix:%q deleted\n", result.GetPrefix().GetCidr())
							return nil
						},
					},
				},
			},
			{
				Name:    "ip",
				Aliases: []string{"i"},
				Usage:   "ip manipulation",
				Commands: []*cli.Command{
					{
						Name:  "acquire",
						Usage: "acquire a ip",
						Flags: []cli.Flag{
							flagPrefix,
							flagIP,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.AcquireIP(ctx, &v1.AcquireIPRequest{
								PrefixCidr: cmd.String(flagPrefix.Name),
								Ip:         optionalString(cmd, flagIP.Name),
								Namespace:  namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "ip:%q acquired\n", result.GetIp().GetIp())
							return nil
						},
					},
					{
						Name:  "release",
						Usage: "release a ip",
						Flags: []cli.Flag{
							flagIP,
							flagPrefix,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.ReleaseIP(ctx, &v1.ReleaseIPRequest{
								Ip:         cmd.String(flagIP.Name),
								PrefixCidr: cmd.String(flagPrefix.Name),
								Namespace:  namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "ip:%q released\n", result.GetIp().GetIp())
							return nil
						},
					},
					{
						Name:  "list",
						Usage: "list all ips of a prefix",
						Flags: []cli.Flag{
							flagPrefix,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.ListIPs(ctx, &v1.ListIPsRequest{
								PrefixCidr: cmd.String(flagPrefix.Name),
								Namespace:  namespace(cmd),
							})

							if err != nil {
								return err
							}
							for _, ip := range result.GetIp() {
								printOut(cmd, "ip:%q parent:%q\n", ip, result.GetParentPrefix())
							}
							return nil
						},
					},
				},
			},
			{
				Name:    "namespace",
				Aliases: []string{"ns"},
				Usage:   "namespace manipulation",
				Commands: []*cli.Command{
					{
						Name:  "create",
						Usage: "create a namespace",
						Flags: []cli.Flag{
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							_, err := c.CreateNamespace(ctx, &v1.CreateNamespaceRequest{
								Namespace: cmd.String(flagNamespace.Name),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "namespace:%q created\n", cmd.String(flagNamespace.Name))
							return nil
						},
					},
					{
						Name:  "list",
						Usage: "list all namespaces",
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.ListNamespaces(ctx, &v1.ListNamespacesRequest{})

							if err != nil {
								return err
							}
							for _, n := range result.GetNamespace() {
								printOut(cmd, "namespace:%q\n", n)
							}
							return nil
						},
					},
					{
						Name:  "delete",
						Usage: "delete a namespace",
						Flags: []cli.Flag{
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							_, err := c.DeleteNamespace(ctx, &v1.DeleteNamespaceRequest{
								Namespace: cmd.String(flagNamespace.Name),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "namespace:%q deleted\n", cmd.String(flagNamespace.Name))
							return nil
						},
					},
				},
			},
			{
				Name:  "backup",
				Usage: "create and restore a backup",
				Commands: []*cli.Command{
					{
						Name:  "create",
						Usage: "create a json file of the whole ipam db for backup purpose",
						Flags: []cli.Flag{
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							result, err := c.Dump(ctx, &v1.DumpRequest{
								Namespace: namespace(cmd),
							})
							if err != nil {
								return err
							}
							printOut(cmd, "%s\n", result.GetDump())
							return nil
						},
					},
					{
						Name:  "restore",
						Usage: "load the whole ipam db from json file, previously created, only works if database is already empty",
						Flags: []cli.Flag{
							flagFile,
							flagNamespace,
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							c := client(cmd)
							json, err := os.ReadFile(cmd.String(flagFile.Name))
							if err != nil {
								return err
							}
							_, err = c.Load(ctx, &v1.LoadRequest{
								Dump:      string(json),
								Namespace: namespace(cmd),
							})

							if err != nil {
								return err
							}
							printOut(cmd, "database restored\n")
							return nil
						},
					},
				},
			},
			{
				Name:  "version",
				Usage: "print the version of the server",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := client(cmd)
					result, err := c.Version(ctx, &v1.VersionRequest{})
					if err != nil {
						return err
					}
					printOut(cmd, "version:%q revision:%q gitsha1:%q builddate:%q\n",
						result.GetVersion(),
						result.GetRevision(),
						result.GetGitSha1(),
						result.GetBuildDate(),
					)
					return nil
				},
			},
		},
	}
}

func printOut(cmd *cli.Command, format string, args ...any) {
	_, _ = fmt.Fprintf(cmd.Root().Writer, format, args...)
}

// namespace returns the namespace if it was set, nil otherwise. This keeps the
// optional namespace semantics of the underlying protobuf messages intact.
func namespace(cmd *cli.Command) *string {
	if !cmd.IsSet(flagNamespace.Name) {
		return nil
	}
	value := cmd.String(flagNamespace.Name)
	if value == "" {
		return nil
	}
	return &value
}

// optionalString returns a pointer to the flag value, or nil if it is unset.
// It is used for optional string fields that must not be sent when empty.
func optionalString(cmd *cli.Command, flag string) *string {
	if !cmd.IsSet(flag) {
		return nil
	}
	value := cmd.String(flag)
	if value == "" {
		return nil
	}
	return &value
}

func client(cmd *cli.Command) apiv1connect.IpamServiceClient {
	httpClient := http.DefaultClient
	if c, ok := cmd.Root().Metadata[metadataHTTPClient].(*http.Client); ok && c != nil {
		httpClient = c
	}

	return apiv1connect.NewIpamServiceClient(
		httpClient,
		cmd.String(flagServerEndpoint.Name),
		connect.WithGRPC(),
		compress.WithAll(compress.LevelBalanced),
	)
}
