package app

import (
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/antapi-dev/antapi-cli/internal/i18n"
)

const (
	maxSSLResponseBytes      = 512 << 10
	maxSSLBatchResponseBytes = 2 << 20
	maxSSLBatchDomains       = 20
)

func validSSLDomain(value string) bool {
	if !validDomain(value) {
		return false
	}
	value = strings.NewReplacer("。", ".", "．", ".", "｡", ".").Replace(value)
	value = strings.TrimSuffix(value, ".")
	if _, err := netip.ParseAddr(value); err == nil {
		return false
	}
	tld := strings.ToLower(value[strings.LastIndexByte(value, '.')+1:])
	switch tld {
	case "localhost", "local", "internal", "localdomain", "home", "lan", "arpa":
		return false
	}
	return strings.IndexFunc(tld, func(r rune) bool { return r < '0' || r > '9' }) >= 0
}

func validSSLPort(port int) bool {
	switch port {
	case 443, 8443, 465, 993, 995, 636, 853:
		return true
	default:
		return false
	}
}

func sslCommand(stdout io.Writer, usageError cli.OnUsageErrorFunc) *cli.Command {
	invalid := func() error { return cli.Exit(i18n.InvalidInvocation, 2) }
	return &cli.Command{
		Name: "ssl", Usage: i18n.SSLUsage, OnUsageError: usageError,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return invalid()
			}
			return cli.ShowSubcommandHelp(c)
		},
		Commands: []*cli.Command{
			{
				Name: "inspect", Usage: i18n.SSLInspectUsage, ArgsUsage: i18n.DomainArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "port", Usage: i18n.SSLPortUsage, DefaultText: "443", OnlyOnce: true},
					&cli.BoolFlag{Name: "include-pem", Usage: i18n.SSLIncludePEMUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "check-all-ips", Usage: i18n.SSLCheckAllIPsUsage, OnlyOnce: true},
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 || !validSSLDomain(c.Args().First()) || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					payload := map[string]any{"domain": c.Args().First()}
					if c.IsSet("port") {
						port := c.Int("port")
						if !validSSLPort(port) {
							return invalid()
						}
						payload["port"] = port
					}
					if c.Bool("include-pem") {
						payload["include_pem"] = true
					}
					if c.Bool("check-all-ips") {
						payload["check_all_ips"] = true
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(payload)
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/ssl/v1/inspect", body, c.String("idempotency-key"), maxSSLResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
			{
				Name: "batch", Usage: i18n.SSLBatchUsage, ArgsUsage: i18n.SSLBatchArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "port", Usage: i18n.SSLPortUsage, DefaultText: "443", OnlyOnce: true},
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() == 0 || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					domains, ok := parseBatchDomainArgs(c.Args().Slice(), maxSSLBatchDomains, validSSLDomain)
					if !ok {
						return invalid()
					}
					payload := map[string]any{"domains": domains}
					if c.IsSet("port") {
						port := c.Int("port")
						if !validSSLPort(port) {
							return invalid()
						}
						payload["port"] = port
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(payload)
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/ssl/v1/batch", body, c.String("idempotency-key"), maxSSLBatchResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
		},
	}
}
