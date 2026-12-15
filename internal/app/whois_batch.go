package app

import (
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/antapi-dev/antapi-cli/internal/i18n"
)

const (
	maxWhoisBatchDomains  = 10000
	maxWhoisBatchPageSize = 500
)

var (
	whoisBatchJobIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16}$`)
	envVarNamePattern      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
)

func validWebhookURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 || strings.ContainsAny(trimmed, " \t\r\n") {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			return false
		}
		return true
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	switch labels[len(labels)-1] {
	case "localhost", "local", "internal", "localdomain", "home", "lan", "arpa":
		return false
	}
	return true
}

func validWebhookSecret(secret string) bool {
	if len(secret) < 16 || len(secret) > 128 {
		return false
	}
	for i := range len(secret) {
		if secret[i] < 0x21 || secret[i] > 0x7e {
			return false
		}
	}
	return true
}

func parseWhoisBatchDomains(args []string) ([]string, bool) {
	if len(args) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(args))
	for _, arg := range args {
		for _, part := range strings.Split(arg, ",") {
			part = strings.TrimSpace(part)
			if part == "" || !validDomain(part) {
				return nil, false
			}
			out = append(out, part)
			if len(out) > maxWhoisBatchDomains {
				return nil, false
			}
		}
	}
	return out, len(out) > 0
}

func whoisBatchCommand(stdout io.Writer, usageError cli.OnUsageErrorFunc) *cli.Command {
	invalid := func() error { return cli.Exit(i18n.InvalidInvocation, 2) }
	return &cli.Command{
		Name: "batch", Usage: i18n.WhoisBatchUsage, OnUsageError: usageError,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return invalid()
			}
			return cli.ShowSubcommandHelp(c)
		},
		Commands: []*cli.Command{
			{
				Name: "create", Usage: i18n.WhoisBatchCreateUsage, ArgsUsage: i18n.WhoisBatchDomainsArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "webhook-url", Usage: i18n.WhoisBatchWebhookURLUsage, OnlyOnce: true},
					&cli.StringFlag{Name: "webhook-secret-env", Usage: i18n.WhoisBatchWebhookSecretUsage, OnlyOnce: true},
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() == 0 || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					domains, ok := parseWhoisBatchDomains(c.Args().Slice())
					if !ok {
						return invalid()
					}
					payload := map[string]any{"domains": domains}
					if c.IsSet("webhook-url") {
						webhookURL := strings.TrimSpace(c.String("webhook-url"))
						if !validWebhookURL(webhookURL) {
							return invalid()
						}
						payload["webhook_url"] = webhookURL
					}
					if c.IsSet("webhook-secret-env") {
						if !c.IsSet("webhook-url") {
							return invalid()
						}
						envName := strings.TrimSpace(c.String("webhook-secret-env"))
						if !envVarNamePattern.MatchString(envName) {
							return invalid()
						}
						secret := strings.TrimSpace(os.Getenv(envName))
						if !validWebhookSecret(secret) {
							return &runtimeError{Code: i18n.ConfigurationError}
						}
						payload["webhook_secret"] = secret
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(payload)
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/whois/v1/batches", body, c.String("idempotency-key"), maxResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
			{
				Name: "status", Usage: i18n.WhoisBatchStatusUsage, ArgsUsage: i18n.WhoisBatchJobIDArgument, OnUsageError: usageError,
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true}},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 || !whoisBatchJobIDPattern.MatchString(c.Args().First()) {
						return invalid()
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					result, err := gatewayGET(ctx, config, "/whois/v1/batches/"+c.Args().First())
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
			{
				Name: "results", Usage: i18n.WhoisBatchResultsUsage, ArgsUsage: i18n.WhoisBatchJobIDArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "cursor", Usage: i18n.WhoisBatchCursorUsage, OnlyOnce: true},
					&cli.IntFlag{Name: "limit", Usage: i18n.WhoisBatchLimitUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 || !whoisBatchJobIDPattern.MatchString(c.Args().First()) {
						return invalid()
					}
					query := url.Values{}
					if c.IsSet("cursor") {
						cursor := strings.TrimSpace(c.String("cursor"))
						if cursor == "" || len(cursor) > 128 || strings.ContainsAny(cursor, " \t\r\n") {
							return invalid()
						}
						query.Set("cursor", cursor)
					}
					if c.IsSet("limit") {
						limit := c.Int("limit")
						if limit < 1 || limit > maxWhoisBatchPageSize {
							return invalid()
						}
						query.Set("limit", strconv.Itoa(limit))
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					path := "/whois/v1/batches/" + c.Args().First() + "/results"
					if encoded := query.Encode(); encoded != "" {
						path += "?" + encoded
					}
					result, err := gatewayGET(ctx, config, path)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
			{
				Name: "cancel", Usage: i18n.WhoisBatchCancelUsage, ArgsUsage: i18n.WhoisBatchJobIDArgument, OnUsageError: usageError,
				Flags: []cli.Flag{&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true}},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() != 1 || !whoisBatchJobIDPattern.MatchString(c.Args().First()) {
						return invalid()
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					result, err := gatewayPOSTJSON(ctx, config, "/whois/v1/batches/"+c.Args().First()+":cancel", []byte("{}"), "", maxResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
		},
	}
}
