package app

import (
	"context"
	"encoding/json"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/antapi-dev/antapi-cli/internal/i18n"
)

const maxDomainProfileResponseBytes = 512 << 10

func domainCommand(stdout io.Writer, usageError cli.OnUsageErrorFunc) *cli.Command {
	invalid := func() error { return cli.Exit(i18n.InvalidInvocation, 2) }
	return &cli.Command{
		Name: "domain", Usage: i18n.DomainUsage, OnUsageError: usageError,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return invalid()
			}
			return cli.ShowSubcommandHelp(c)
		},
		Commands: []*cli.Command{
			{
				Name: "profile", Usage: i18n.DomainProfileUsage, ArgsUsage: i18n.DomainArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "port", Usage: i18n.SSLPortUsage, DefaultText: "443", OnlyOnce: true},
					&cli.StringFlag{Name: "dkim-selectors", Usage: i18n.DKIMSelectorsUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "analyze-spf", Usage: i18n.AnalyzeSPFUsage, OnlyOnce: true},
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
					if c.IsSet("dkim-selectors") {
						selectors, ok := dnsDKIMSelectors(c.String("dkim-selectors"))
						if !ok {
							return invalid()
						}
						payload["dkim_selectors"] = selectors
					}
					if c.Bool("analyze-spf") {
						payload["analyze_spf"] = true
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
					result, err := gatewayPOSTJSON(ctx, config, "/domain/v1/profile", body, c.String("idempotency-key"), maxDomainProfileResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
		},
	}
}
