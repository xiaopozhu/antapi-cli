# AntAPI CLI

[English](README.md) | [简体中文](README.zh-CN.md)

The official AntAPI command-line client for terminal users and scripts. It uses your platform API key and USD balance through the public Gateway.

## Status

WHOIS lookup, TLD coverage, and async batch jobs (`whois`), DNS lookup, batch lookup, and email security (`dns`), SSL/TLS certificate inspection, multi-IP consistency, and batch inspection (`ssl`), IP & ASN intelligence (`ip`), composite Domain Intelligence & Risk Profile (`domain`), Web Search & Fetch (`web`), Document OCR (`ocr`), Speech-to-Text (`asr`), Text-to-Speech (`tts`), profiles, JSON output, and five-platform release-candidate packaging are implemented. Development builds report `dev`. Login and automatic retries are not implemented.

## First use

Run `antapi setup` for platform-specific hidden-input instructions, create your project key in Console, then configure it locally and run `antapi doctor`. No Gateway setting or configuration file is needed for the official service.

```bash
antapi setup
antapi doctor
antapi whois tlds --json
```

`setup` prints guidance without reading or saving keys. `doctor` checks configuration locally, hides credentials, and makes no network request; `doctor --json` is available for scripts. A successful local check does not verify remote key permissions or service availability. The hidden-input environment setting lasts for the current terminal; repeat it in a new terminal or use your secret manager. The final TLD command makes a free authenticated API request when you choose to run it. Paid domain lookups require reviewing endpoint pricing first.

## Usage

```bash
antapi --help
antapi version --json
antapi whois lookup example.com --json
antapi whois lookup 例子.中国 --json
antapi whois tlds --json
antapi whois batch create example.com example.net --webhook-url https://hooks.example.com/whois --idempotency-key wb-001 --json
antapi whois batch status <job-id> --json
antapi whois batch results <job-id> --limit 100 --json
antapi whois batch cancel <job-id> --json
antapi dns lookup example.com --json
antapi dns lookup example.com --types A,AAAA,MX,TXT --compare-resolvers --json
antapi dns batch example.com antapi.dev --types A,MX --json
antapi dns email-security example.com --dkim-selectors google,selector1 --analyze-spf --json
antapi ssl inspect example.com --json
antapi ssl inspect example.com --port 8443 --include-pem --check-all-ips --json
antapi ssl batch example.com antapi.dev --json
antapi ip lookup 1.1.1.1 --include-ptr --json
antapi ip batch 1.1.1.1 8.8.8.8 2606:4700:4700::1111 --json
antapi domain profile antapi.dev --check-all-ips --json
antapi web search "antapi docs" --count 5 --need-content --json
antapi web fetch https://antapi.dev --json
antapi ocr recognize ./document.pdf --purpose text_recognition --json
antapi asr transcribe ./recording.wav --json
antapi tts synthesize --text "Hello AntAPI" --voice stella --output ./speech.wav --json
```

Configure only `ANTAPI_API_KEY` privately in your local environment. The CLI defaults to `https://api.antapi.dev` and needs no configuration file for the official service.

Root flags `--config PATH`, `--profile NAME`, `--gateway-url ORIGIN`, and `--core-url ORIGIN` override non-secret settings. Put them before the product subcommand (`whois`, `dns`, `ssl`, `web`, `ocr`, `asr`, or `tts`). API keys are never command-line arguments.

Commands call only public Gateway paths (`/whois/v1/domains/{domain}`, `/whois/v1/tlds`, `/dns/v1/lookup`, `/dns/v1/email-security`, `/ssl/v1/inspect`, `/web/v1/search`, `/web/v1/fetch`, `/ocr/v1/recognize`, `/asr/v1/transcribe`, and `/tts/v1/synthesize`). They do not access databases or the internal Own API. Paid POST commands accept an optional `--idempotency-key` header and never automatically retry with a different key. The optional `core_url` setting is reserved for future public Catalog checks; commands do not call Core API or send keys there.

Add `--compare-resolvers` to `dns lookup` to compare answers across public resolvers, ignoring TTL differences. Add `--analyze-spf` to `dns email-security` to trace static SPF include and redirect dependencies. Both options are off by default.

`dns lookup` queries all eight record types by default; `--types` selects a comma-separated subset of `A,AAAA,CNAME,MX,TXT,NS,SOA,CAA`. `dns email-security` checks email authentication and transport DNS configuration; `--dkim-selectors` optionally supplies up to five distinct selectors. Lists ignore case and normalize duplicate entries. DNS hostnames may contain underscores, such as `_acme-challenge.example.com`; IP literals and private/reserved suffixes are rejected. Both commands are paid API calls, preserve the platform response and receipt metadata, and accept `--json` and `--idempotency-key`. A conclusive NXDOMAIN result is a successful billable lookup; consult the published API reference for pricing and retry rules.

`ssl inspect` performs a live read-only TLS handshake inspection on port `443` by default, returning certificate chain details, expiry countdown, trust verification, TLS version, cipher suite, and an A–F security grade. `--port` optionally selects an allowlisted TLS port (`443`, `8443`, `465`, `993`, `995`, `636`, `853`). IP literals and private/reserved suffixes are rejected before networking; `--json` and `--idempotency-key` are supported.

Unicode and Punycode domains are supported, including Unicode dot separators (`。`, `．`, `｡`). The API performs full IDNA normalization. The CLI checks input safety and bare-domain structure, rejecting URL schemes, paths, empty labels, spaces, control characters, ports, percent escapes, and queries. Help, version, and argument validation run before configuration, credentials, or networking.

## Configuration

For optional profiles and overrides, the default configuration path is `$HOME/.antapi/config.json` (`%USERPROFILE%\.antapi\config.json` on Windows). `XDG_CONFIG_HOME` does not change this location. Use `--config` to override the path; file-based credentials are read from `credentials.json` beside the selected config file.

Example local development profile:

```json
{
  "default_profile": "local",
  "profiles": {
    "local": {
      "gateway_url": "http://127.0.0.1:9000",
      "core_url": "http://127.0.0.1:9001",
      "development": true,
      "timeout_seconds": 30
    }
  }
}
```

The official Gateway is `https://api.antapi.dev`. Use `--gateway-url` or a profile only to select another environment; explicit malformed or missing configuration remains an error. HTTP is allowed only for localhost or loopback IPs with explicit `development: true`. Origins require a hostname, an optional port in 1–65535, and no user information, query, fragment, or path other than `/`.

Provision `ANTAPI_API_KEY` through your private local environment; do not put the real value in shell history or chat. It takes precedence over `credentials.json` beside the configuration file:

```json
{"profiles":{"local":{"api_key":"<platform-ak>"}}}
```

Replace the placeholder locally. The credentials file must be a regular, non-symlink file with POSIX mode `0600`; never commit it. Windows requires environment credentials because it does not provide this POSIX permission contract.

Requests use a configurable timeout from 1–240 seconds (defaults: 30s for WHOIS/DNS, 40s for Web, 240s for OCR/ASR/TTS). JSON response limits are 512 KiB for DNS, 1 MiB for WHOIS and 4 MiB for Web/OCR/ASR; TTS streams WAV audio atomically to `--output` (up to ~82.4 MiB) and writes metadata JSON to stdout. Requests do not follow redirects or automatically retry. HTTP/1 and disabled connection reuse prevent transparent transport retries. A timeout or disconnect does not establish whether execution or billing completed; check existing Console request records.

## Output

`--json` writes one JSON object to stdout on success. Omitting it currently produces the same structure. Success requires HTTP 2xx and platform `code: 0` (or binary `audio/wav` for `tts synthesize`). Simplified illustrative response:

```json
{"code":0,"data":{"domain":{"queried":"example.com"},"registration":{"registered":true}},"metadata":{"http_status":200,"request_id":"req-123","receipt_id":"123","debit_atoms":"1000000"}}
```

`data` preserves the public API result (or `{output, bytes, content_type}` for `tts synthesize`). IDs, `*_id`/`*_ids`, and `*_atoms` are strings to preserve precision. Metadata includes only available, allowed Request ID, Receipt ID, and USD debit atoms (`X-AntAPI-Debit-Atoms`, plus legacy `X-AntAPI-Credits-Debit-Atoms` if returned). The CLI does not calculate prices or expose the server's raw `error` body.

On failure, stdout is empty. Stderr uses `CLI_CONFIGURATION_ERROR`, `CLI_NETWORK_ERROR`, `CLI_INVALID_RESPONSE`, `CLI_PLATFORM_ERROR`, or `CLI_EXECUTION_FAILED`, optionally with a numeric `api_code` and safe Request ID. Raw exceptions, arguments, keys, and response bodies are excluded.

| Exit code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | Configuration, network, or platform error |
| `2` | Invalid arguments |

## Development and release candidates

Requires Go 1.27.2 and Make. Packaging also requires Git, Bash, and Python 3.9+. The CLI uses `urfave/cli/v3` and does not import private server packages. User-facing messages live in `internal/i18n/`. Code comments and engineering notes are Chinese; README files are English and Chinese.

```bash
make verify
make build
bash scripts/build-release.sh v0.1.0 <full-source-commit> /absolute/path/outside-checkout/candidate
```

`make verify` runs formatting checks, tests, vet, and compilation. Tests use local HTTP/TLS servers and temporary Git fixtures, never production keys or paid API calls. `go test -short ./...` skips only the slower five-target cross-compilation test.

The builder requires a clean tracked source tree at the exact 40-character lowercase commit, a canonical `vX.Y.Z` version, and an output directory outside the checkout. It builds from `git archive`, excluding untracked files, with `CGO_ENABLED=0`, Go 1.27.2, `-trimpath`, and the commit's UTC timestamp. It injects `main.version`, `main.commit`, and `main.builtAt`.

Targets: macOS and Linux on amd64/arm64, plus Windows on amd64. Archives are named `antapi_vX.Y.Z_OS_ARCH.tar.gz` (Windows: `.zip`) and contain `antapi` or `antapi.exe` at the root. `SHA256SUMS` covers all five archives. `manifest.json` records the version, commit, timestamp, toolchain, and artifact hashes/targets.

Repeating the same inputs verifies and reuses the existing files; mismatched inputs, hashes, or file sets fail. Packaging does not create tags or publish releases. See the [Chinese README](README.zh-CN.md) for the complete artifact layout.

## Releases

API and CLI use independent versions. Release archives pin a source commit and checksums.

The `CI` workflow (`.github/workflows/ci.yml`) validates changes on push, pull requests, and manual dispatch. The `Release` workflow (`.github/workflows/release.yml`) runs on canonical `vX.Y.Z` tag pushes and manual `workflow_dispatch`: it verifies the pinned commit, builds the five-platform candidate via `scripts/build-release.sh`, uploads the candidate as a workflow artifact, and publishes an immutable GitHub Release (with `SHA256SUMS` and `manifest.json`) without overwriting existing versions. Supported API products are declared in `supported-apis.json`; when `ANTAPI_SYNC_TOKEN` is configured, publishing a release automatically dispatches a `cli-release-published` event to `antapi-dev/antapi` so Core API `client_releases`, Admin, Console, and Site stay in sync without manual edits.
