package app

import (
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"regexp"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/antapi-dev/antapi-cli/internal/i18n"
)

const (
	maxDNSResponseBytes      = 512 << 10
	maxDNSBatchResponseBytes = 2 << 20
	maxDNSBatchDomains       = 50
)

var dnsSelectorPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9._-]{0,61}[a-z0-9])?$`)

func validDNSDomain(value string) bool {
	// DNS 记录名允许下划线；复用既有裸域名安全检查，完整 IDNA 映射仍由 API 执行。
	if !validDomain(strings.ReplaceAll(value, "_", "a")) {
		return false
	}
	value = strings.NewReplacer("。", ".", "．", ".", "｡", ".").Replace(value)
	value = strings.TrimSuffix(value, ".")
	if _, err := netip.ParseAddr(value); err == nil {
		return false
	}
	tld := strings.ToLower(value[strings.LastIndexByte(value, '.')+1:])
	switch tld {
	case "localhost", "local", "internal", "localdomain", "home", "arpa":
		return false
	}
	return strings.IndexFunc(tld, func(r rune) bool { return r < '0' || r > '9' }) >= 0
}

func dnsRecordTypes(value string) ([]string, bool) {
	raw := strings.Split(value, ",")
	if len(raw) > 8 {
		return nil, false
	}
	seen := make(map[string]bool, len(raw))
	var result []string
	for _, item := range raw {
		item = strings.ToUpper(strings.TrimSpace(item))
		switch item {
		case "A", "AAAA", "CNAME", "MX", "TXT", "NS", "SOA", "CAA":
		default:
			return nil, false
		}
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result, true
}

func dnsDKIMSelectors(value string) ([]string, bool) {
	seen := map[string]bool{}
	var result []string
	for _, item := range strings.Split(value, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		if !dnsSelectorPattern.MatchString(item) {
			return nil, false
		}
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
			if len(result) > 5 {
				return nil, false
			}
		}
	}
	return result, true
}

func parseBatchDomainArgs(args []string, maxCount int, validator func(string) bool) ([]string, bool) {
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
			if total > maxCount || !validator(part) {
				return nil, false
			}
			key := strings.ToLower(strings.TrimSuffix(part, "."))
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func dnsCommand(stdout io.Writer, usageError cli.OnUsageErrorFunc) *cli.Command {
	invalid := func() error { return cli.Exit(i18n.InvalidInvocation, 2) }
	flags := func(option *cli.StringFlag, extra *cli.BoolFlag) []cli.Flag {
		return []cli.Flag{option, extra,
			&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
			&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
		}
	}
	action := func(emailSecurity bool) cli.ActionFunc {
		return func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 1 || !validDNSDomain(c.Args().First()) || !validIdempotencyKey(c.String("idempotency-key")) {
				return invalid()
			}
			path, option, field := "/dns/v1/lookup", "types", "types"
			parse := dnsRecordTypes
			if emailSecurity {
				path, option, field = "/dns/v1/email-security", "dkim-selectors", "dkim_selectors"
				parse = dnsDKIMSelectors
			}
			payload := map[string]any{"domain": c.Args().First()}
			if c.IsSet(option) {
				values, ok := parse(c.String(option))
				if !ok {
					return invalid()
				}
				payload[field] = values
			}
			if emailSecurity && c.Bool("analyze-spf") {
				payload["analyze_spf"] = true
			}
			if !emailSecurity && c.Bool("compare-resolvers") {
				payload["compare_resolvers"] = true
			}
			config, err := commandConfig(c)
			if err != nil {
				return err
			}
			body, err := json.Marshal(payload)
			if err != nil {
				return invalid()
			}
			result, err := gatewayPOSTJSON(ctx, config, path, body, c.String("idempotency-key"), maxDNSResponseBytes)
			if err != nil {
				return err
			}
			return json.NewEncoder(stdout).Encode(result)
		}
	}
	return &cli.Command{
		Name: "dns", Usage: i18n.DNSUsage, OnUsageError: usageError,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() != 0 {
				return invalid()
			}
			return cli.ShowSubcommandHelp(c)
		},
		Commands: []*cli.Command{
			{Name: "lookup", Usage: i18n.DNSLookupUsage, ArgsUsage: i18n.DomainArgument, OnUsageError: usageError,
				Flags: flags(
					&cli.StringFlag{Name: "types", Usage: i18n.DNSRecordTypesUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "compare-resolvers", Usage: i18n.CompareDNSUsage, OnlyOnce: true},
				), Action: action(false)},
			{Name: "email-security", Usage: i18n.DNSEmailUsage, ArgsUsage: i18n.DomainArgument, OnUsageError: usageError,
				Flags: flags(
					&cli.StringFlag{Name: "dkim-selectors", Usage: i18n.DKIMSelectorsUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "analyze-spf", Usage: i18n.AnalyzeSPFUsage, OnlyOnce: true},
				), Action: action(true)},
			{Name: "batch", Usage: i18n.DNSBatchUsage, ArgsUsage: i18n.DNSBatchArgument, OnUsageError: usageError,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "types", Usage: i18n.DNSRecordTypesUsage, OnlyOnce: true},
					&cli.StringFlag{Name: "idempotency-key", Usage: i18n.IdempotencyUsage, OnlyOnce: true},
					&cli.BoolFlag{Name: "json", Usage: i18n.JSONUsage, OnlyOnce: true},
				},
				Action: func(ctx context.Context, c *cli.Command) error {
					if c.Args().Len() == 0 || !validIdempotencyKey(c.String("idempotency-key")) {
						return invalid()
					}
					domains, ok := parseBatchDomainArgs(c.Args().Slice(), maxDNSBatchDomains, validDNSDomain)
					if !ok {
						return invalid()
					}
					payload := map[string]any{"domains": domains}
					if c.IsSet("types") {
						values, ok := dnsRecordTypes(c.String("types"))
						if !ok {
							return invalid()
						}
						payload["types"] = values
					}
					config, err := commandConfig(c)
					if err != nil {
						return err
					}
					body, err := json.Marshal(payload)
					if err != nil {
						return invalid()
					}
					result, err := gatewayPOSTJSON(ctx, config, "/dns/v1/batch", body, c.String("idempotency-key"), maxDNSBatchResponseBytes)
					if err != nil {
						return err
					}
					return json.NewEncoder(stdout).Encode(result)
				},
			},
		},
	}
}
