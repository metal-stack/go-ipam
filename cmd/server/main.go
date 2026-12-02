package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"

	goipam "github.com/metal-stack/go-ipam"
	"github.com/metal-stack/v"
	"github.com/urfave/cli/v3"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	flagGrpcServerEndpoint = &cli.StringFlag{
		Name:    "grpc-server-endpoint",
		Value:   ":9090",
		Usage:   "gRPC server endpoint",
		Sources: cli.EnvVars("GOIPAM_GRPC_SERVER_ENDPOINT"),
	}
	flagMetricsEndpoint = &cli.StringFlag{
		Name:    "metrics-endpoint",
		Value:   ":2112",
		Usage:   "metrics endpoint",
		Sources: cli.EnvVars("GOIPAM_METRICS_ENDPOINT"),
	}
	flagLogLevel = &cli.StringFlag{
		Name:    "log-level",
		Value:   "info",
		Usage:   "log-level can be one of error|warn|info|debug",
		Sources: cli.EnvVars("GOIPAM_LOG_LEVEL"),
	}
	flagFilePath = &cli.StringFlag{
		Name:        "path",
		Value:       goipam.DefaultLocalFilePath,
		DefaultText: "~/.local/share/go-ipam/ipam-db.json",
		Usage:       "path to the file",
		Sources:     cli.EnvVars("GOIPAM_FILE_PATH"),
	}
	flagPgHost = &cli.StringFlag{
		Name:    "host",
		Value:   "localhost",
		Usage:   "postgres db hostname",
		Sources: cli.EnvVars("GOIPAM_PG_HOST"),
	}
	flagPgPort = &cli.StringFlag{
		Name:    "port",
		Value:   "5432",
		Usage:   "postgres db port",
		Sources: cli.EnvVars("GOIPAM_PG_PORT"),
	}
	flagPgUser = &cli.StringFlag{
		Name:    "user",
		Value:   "go-ipam",
		Usage:   "postgres db user",
		Sources: cli.EnvVars("GOIPAM_PG_USER"),
	}
	flagPgPassword = &cli.StringFlag{
		Name:    "password",
		Value:   "secret",
		Usage:   "postgres db password",
		Sources: cli.EnvVars("GOIPAM_PG_PASSWORD"),
	}
	flagPgDbname = &cli.StringFlag{
		Name:    "dbname",
		Value:   "goipam",
		Usage:   "postgres db name",
		Sources: cli.EnvVars("GOIPAM_PG_DBNAME"),
	}
	flagPgSslmode = &cli.StringFlag{
		Name:    "sslmode",
		Value:   "disable",
		Usage:   "postgres sslmode, possible values: disable|require|verify-ca|verify-full",
		Sources: cli.EnvVars("GOIPAM_PG_SSLMODE"),
	}
	flagRedisHost = &cli.StringFlag{
		Name:    "host",
		Value:   "localhost",
		Usage:   "redis db hostname",
		Sources: cli.EnvVars("GOIPAM_REDIS_HOST"),
	}
	flagRedisPort = &cli.StringFlag{
		Name:    "port",
		Value:   "6379",
		Usage:   "redis db port",
		Sources: cli.EnvVars("GOIPAM_REDIS_PORT"),
	}
	flagEtcdHost = &cli.StringFlag{
		Name:    "host",
		Value:   "localhost",
		Usage:   "etcd db hostname",
		Sources: cli.EnvVars("GOIPAM_ETCD_HOST"),
	}
	flagEtcdPort = &cli.StringFlag{
		Name:    "port",
		Value:   "2379",
		Usage:   "etcd db port",
		Sources: cli.EnvVars("GOIPAM_ETCD_PORT"),
	}
	flagEtcdCertFile = &cli.StringFlag{
		Name:    "cert-file",
		Value:   "cert.pem",
		Usage:   "etcd cert file",
		Sources: cli.EnvVars("GOIPAM_ETCD_CERT_FILE"),
	}
	flagEtcdKeyFile = &cli.StringFlag{
		Name:    "key-file",
		Value:   "key.pem",
		Usage:   "etcd key file",
		Sources: cli.EnvVars("GOIPAM_ETCD_KEY_FILE"),
	}
	flagEtcdInsecureSkipVerify = &cli.BoolFlag{
		Name:    "insecure-skip-verify",
		Value:   false,
		Usage:   "skip tls certification verification",
		Sources: cli.EnvVars("GOIPAM_ETCD_INSECURE_SKIP_VERIFY"),
	}
	flagMongoHost = &cli.StringFlag{
		Name:    "host",
		Value:   "localhost",
		Usage:   "mongodb db hostname",
		Sources: cli.EnvVars("GOIPAM_MONGODB_HOST"),
	}
	flagMongoPort = &cli.StringFlag{
		Name:    "port",
		Value:   "27017",
		Usage:   "mongodb db port",
		Sources: cli.EnvVars("GOIPAM_MONGODB_PORT"),
	}
	flagMongoDbName = &cli.StringFlag{
		Name:    "db-name",
		Value:   "go-ipam",
		Usage:   "mongodb db name",
		Sources: cli.EnvVars("GOIPAM_MONGODB_DB_NAME"),
	}
	flagMongoCollectionName = &cli.StringFlag{
		Name:    "collection-name",
		Value:   "prefixes",
		Usage:   "mongodb db collection name",
		Sources: cli.EnvVars("GOIPAM_MONGODB_COLLECTION_NAME"),
	}
	flagMongoUser = &cli.StringFlag{
		Name:    "user",
		Value:   "mongodb",
		Usage:   "mongodb db user",
		Sources: cli.EnvVars("GOIPAM_MONGODB_USER"),
	}
	flagMongoPassword = &cli.StringFlag{
		Name:    "password",
		Value:   "mongodb",
		Usage:   "mongodb db password",
		Sources: cli.EnvVars("GOIPAM_MONGODB_PASSWORD"),
	}
)

func main() {
	app := &cli.Command{
		Name:    "go-ipam server",
		Usage:   "grpc server for go ipam",
		Version: v.V.String(),
		Flags: []cli.Flag{
			flagGrpcServerEndpoint,
			flagMetricsEndpoint,
			flagLogLevel,
		},
		Commands: []*cli.Command{
			{
				Name:    "memory",
				Aliases: []string{"m"},
				Usage:   "start with memory backend",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					c.Storage = goipam.NewMemory(ctx)
					s := newServer(c)
					return s.Run()
				},
			},
			{
				Name:    "file",
				Aliases: []string{"f", "local"},
				Usage:   "start with local JSON file backend",
				Flags: []cli.Flag{
					flagFilePath,
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					c.Storage = goipam.NewLocalFile(ctx, cmd.String(flagFilePath.Name))
					s := newServer(c)
					return s.Run()
				},
			},
			{
				Name:    "postgres",
				Aliases: []string{"pg"},
				Usage:   "start with postgres backend",
				Flags: []cli.Flag{
					flagPgHost,
					flagPgPort,
					flagPgUser,
					flagPgPassword,
					flagPgDbname,
					flagPgSslmode,
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					host := cmd.String(flagPgHost.Name)
					port := cmd.String(flagPgPort.Name)
					user := cmd.String(flagPgUser.Name)
					password := cmd.String(flagPgPassword.Name)
					dbname := cmd.String(flagPgDbname.Name)
					sslmode := cmd.String(flagPgSslmode.Name)
					pgStorage, err := goipam.NewPostgresStorage(host, port, user, password, dbname, goipam.SSLMode(sslmode))
					if err != nil {
						return err
					}
					c.Storage = pgStorage
					s := newServer(c)
					return s.Run()
				},
			},
			{
				Name:  "redis",
				Usage: "start with redis backend",
				Flags: []cli.Flag{
					flagRedisHost,
					flagRedisPort,
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					host := cmd.String(flagRedisHost.Name)
					port := cmd.String(flagRedisPort.Name)
					var err error
					c.Storage, err = goipam.NewRedis(ctx, host, port)
					if err != nil {
						return err
					}

					s := newServer(c)
					return s.Run()
				},
			},
			{
				Name:  "etcd",
				Usage: "start with etcd backend",
				Flags: []cli.Flag{
					flagEtcdHost,
					flagEtcdPort,
					flagEtcdCertFile,
					flagEtcdKeyFile,
					flagEtcdInsecureSkipVerify,
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					host := cmd.String(flagEtcdHost.Name)
					port := cmd.String(flagEtcdPort.Name)
					certFile := cmd.String(flagEtcdCertFile.Name)
					keyFile := cmd.String(flagEtcdKeyFile.Name)
					cert, err := os.ReadFile(certFile)
					if err != nil {
						return err
					}
					key, err := os.ReadFile(keyFile)
					if err != nil {
						return err
					}
					insecureSkip := cmd.Bool(flagEtcdInsecureSkipVerify.Name)

					c.Storage, err = goipam.NewEtcd(ctx, host, port, cert, key, insecureSkip)
					if err != nil {
						return err
					}
					s := newServer(c)
					return s.Run()
				},
			},
			{
				Name:  "mongodb",
				Usage: "start with mongodb backend",
				Flags: []cli.Flag{
					flagMongoHost,
					flagMongoPort,
					flagMongoDbName,
					flagMongoCollectionName,
					flagMongoUser,
					flagMongoPassword,
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					c := getConfig(cmd)
					host := cmd.String(flagMongoHost.Name)
					port := cmd.String(flagMongoPort.Name)
					user := cmd.String(flagMongoUser.Name)
					password := cmd.String(flagMongoPassword.Name)
					dbname := cmd.String(flagMongoDbName.Name)

					opts := options.Client()
					opts.ApplyURI(fmt.Sprintf(`mongodb://%s:%s`, host, port))
					opts.Auth = &options.Credential{
						AuthMechanism: `SCRAM-SHA-1`,
						Username:      user,
						Password:      password,
					}

					mongocfg := goipam.MongoConfig{
						DatabaseName:       dbname,
						MongoClientOptions: opts,
					}
					db, err := goipam.NewMongo(ctx, mongocfg)
					if err != nil {
						return err
					}
					c.Storage = db

					s := newServer(c)
					return s.Run()
				},
			},
		},
	}

	err := app.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatalf("unable to start ipam service: %v", err)
	}
}

func getConfig(cmd *cli.Command) config {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}
	switch cmd.String(flagLogLevel.Name) {
	case "debug":
		opts.Level = slog.LevelDebug
	case "error":
		opts.Level = slog.LevelError
	}

	return config{
		GrpcServerEndpoint: cmd.String(flagGrpcServerEndpoint.Name),
		MetricsEndpoint:    cmd.String(flagMetricsEndpoint.Name),
		Log:                slog.New(slog.NewJSONHandler(os.Stdout, opts)),
	}
}
