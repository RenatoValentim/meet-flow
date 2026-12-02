package pgtest

import (
	"context"
	"fmt"
	"net/netip"
	"os"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	postgresImage        = "postgres:18-alpine"
	postgresPort         = "5432/tcp"
	superuserPassword    = "disposable"
	containerNamePrefix  = "meet-flow-pgtest-"
	dataDirectory        = "/var/lib/postgresql"
	sslModeDisabled      = "sslmode=disable"
	settingFlag          = "-c"
	anyFreeHostPort      = "0"
	reconnectionVariable = "RYUK_RECONNECTION_TIMEOUT"
	reconnectionWindow   = "30s"
)

func startContainer(ctx context.Context) (string, error) {
	if os.Getenv(reconnectionVariable) == "" {
		if err := os.Setenv(reconnectionVariable, reconnectionWindow); err != nil {
			return "", fmt.Errorf("configure container reaper: %w", err)
		}
	}
	port, err := network.ParsePort(postgresPort)
	if err != nil {
		return "", fmt.Errorf("parse postgres port: %w", err)
	}
	started, err := postgres.Run(ctx, postgresImage,
		postgres.WithPassword(superuserPassword),
		postgres.BasicWaitStrategies(),
		testcontainers.WithReuseByName(containerNamePrefix+testcontainers.SessionID()),
		testcontainers.WithTmpfs(map[string]string{dataDirectory: ""}),
		testcontainers.WithHostConfigModifier(publishOnLoopback(port)),
		testcontainers.WithCmdArgs(
			settingFlag, "synchronous_commit=off",
			settingFlag, "full_page_writes=off",
			settingFlag, "max_connections=300",
		),
	)
	if err != nil {
		return "", fmt.Errorf("start postgres container: %w", err)
	}
	dsn, err := started.ConnectionString(ctx, sslModeDisabled)
	if err != nil {
		return "", fmt.Errorf("read postgres address: %w", err)
	}
	return dsn, nil
}

func publishOnLoopback(port network.Port) func(*container.HostConfig) {
	return func(hostConfig *container.HostConfig) {
		hostConfig.PortBindings = network.PortMap{
			port: {{HostIP: netip.AddrFrom4([4]byte{127, 0, 0, 1}), HostPort: anyFreeHostPort}},
		}
	}
}
