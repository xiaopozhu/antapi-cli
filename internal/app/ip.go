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
	maxIPResponseBytes = 512 << 10
	maxIPBatchItems    = 100
)

func parseIPLiteral(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 64 || strings.ContainsAny(trimmed, " \t\r\n/%?#@") {
		return "", false
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return "", false
	}
	return addr.Unmap().String(), true
}

func parseIPOrDomainTarget(raw string) (string, bool) {
	if ip, ok := parseIPLiteral(raw); ok {
		return ip, true
	}
	trimmed := strings.TrimSpace(raw)
	if validDNSDomain(trimmed) {
		return strings.TrimSuffix(trimmed, "."), true
	}
	return "", false
}

func parseBatchIPArgs(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, false
	}
	seen := make(map[string]struct{}, len(args))
	out := make([]string, 0, len(args))
	total := 0
	for _, arg := range args {
		for _, part := range strings.Split(arg, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				return nil, false
			}
			total++
			if total > maxIPBatchItems {
				return nil, false
			}
			ip, ok := parseIPLiteral(part)
			if !ok {
				return nil, false
			}
			if _, dup := seen[ip]; dup {
				continue
			}
			seen[ip] = struct{}{}
			out = append(out, ip)
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func ipCommand(stdout io.Writer, usageError cli.OnUsageErrorFunc) *cli.Command {
	invalid := func() error { return cli.Exit(i18n.InvalidInvocation, 2) }
	return &cli.Command{
		Name: "ip", Usage: i18n.IPUsage, OnUsageError: usageError,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return invalid()
			}
			return cli.ShowSubcommandHelp(c)
		},
		Commands: []*cli.Command{
			{
				Name: "lookup", Usage: i18n.IPLookupUsage, ArgsUsage: i18n.IPArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "include-ptr", Usage: i18n.IPIncludePTRUsage, OnlyOnce: true},
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					target, ok := parseIPOrDomainTarget(c.Args().First())
					if !ok {
						return invalid()
					}
					payload := map[string]any{"ip": target}
					if c.Bool("include-ptr") {
						payload["include_ptr"] = true
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(payload)
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/ip/v1/lookup", body, c.String("idempotency-key"), maxIPResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
			{
				Name: "batch", Usage: i18n.IPBatchUsage, ArgsUsage: i18n.IPBatchArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() == 0 || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					ips, ok := parseBatchIPArgs(c.Args().Slice())
					if !ok {
						return invalid()
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(map[string]any{"ips": ips})
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/ip/v1/batch", body, c.String("idempotency-key"), maxIPResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
		},
	}
}
