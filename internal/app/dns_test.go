package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDNSCommandsUsePublishedGatewayContract(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, result string
		args                     []string
	}{
		{"lookup_defaults", "/dns/v1/lookup", `{"domain":"例子.中国"}`, `{"domain":{"normalized":"xn--fsqu00a.xn--fiqs8s"},"summary":{"status":"nxdomain","total_records":0}}`, []string{"lookup", "例子.中国", "--json"}},
		{"compare", "/dns/v1/lookup", `{"domain":"example.com","types":["MX"],"compare_resolvers":true}`, `{"comparison":{"state":"consistent"}}`, []string{"lookup", "example.com", "--compare-resolvers", "--types", "MX", "--json"}},
		{"spf", "/dns/v1/email-security", `{"domain":"example.com","dkim_selectors":["google"],"analyze_spf":true}`, `{"spf":{"analysis":{"state":"complete"}}}`, []string{"email-security", "example.com", "--analyze-spf", "--dkim-selectors", "google", "--json"}},
		{"compare_off", "/dns/v1/lookup", `{"domain":"example.com"}`, `{}`, []string{"lookup", "example.com", "--compare-resolvers=false"}},
		{"lookup_types", "/dns/v1/lookup", `{"domain":"_acme-challenge.example.com","types":["A","MX","TXT"]}`, `{"records":{"a":[{"value":"192.0.2.1","ttl":300}]}}`, []string{"lookup", "_acme-challenge.example.com", "--types", "a, MX,TXT,A", "--json"}},
		{"email_defaults", "/dns/v1/email-security", `{"domain":"antapi.dev"}`, `{"summary":{"score":30,"grade":"F","issues":[]}}`, []string{"email-security", "antapi.dev", "--json"}},
		{"email_selectors", "/dns/v1/email-security", `{"domain":"antapi.dev","dkim_selectors":["google","selector1","mail._a"]}`, `{"dkim":[{"selector":"google","found":true}],"summary":{"score":60,"grade":"C"}}`, []string{"email-security", "antapi.dev", "--dkim-selectors", "Google, selector1,GOOGLE,mail._a", "--idempotency-key", "dns-job-1", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != tc.path || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer "+testKey || r.Header.Get("Content-Type") != "application/json" {
					t.Error("request does not match the public DNS contract")
				}
				var body, want map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				_ = json.Unmarshal([]byte(tc.body), &want)
				if !reflect.DeepEqual(body, want) {
					t.Errorf("payload=%v, want=%v", body, want)
				}
				wantKey := ""
				if tc.name == "email_selectors" {
					wantKey = "dns-job-1"
				}
				if r.Header.Get("Idempotency-Key") != wantKey {
					t.Error("unexpected idempotency key")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "req-dns-1")
				w.Header().Set("X-AntAPI-Receipt-ID", "9007199254740993")
				w.Header().Set("X-AntAPI-Debit-Atoms", "3000000")
				fmt.Fprintf(w, `{"code":0,"data":%s}`, tc.result)
			}))
			defer server.Close()
			args := append([]string{"dns"}, tc.args...)
			code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), args...)
			if code != 0 || errOut != "" || calls.Load() != 1 {
				t.Fatalf("exit=%d calls=%d stderr=%s", code, calls.Load(), errOut)
			}
			var got struct {
				Code     uint32          `json:"code"`
				Data     json.RawMessage `json:"data"`
				Metadata struct {
					HTTPStatus int    `json:"http_status"`
					RequestID  string `json:"request_id"`
					ReceiptID  string `json:"receipt_id"`
					DebitAtoms string `json:"debit_atoms"`
				} `json:"metadata"`
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			var data, wantData any
			_ = json.Unmarshal(got.Data, &data)
			_ = json.Unmarshal([]byte(tc.result), &wantData)
			if !reflect.DeepEqual(data, wantData) || got.Code != 0 || got.Metadata.HTTPStatus != 200 || got.Metadata.RequestID != "req-dns-1" || got.Metadata.ReceiptID != "9007199254740993" || got.Metadata.DebitAtoms != "3000000" {
				t.Fatalf("response data or metadata was not preserved: %s", out)
			}
		})
	}
}

func TestDNSHelpAndValidationPrecedeConfiguration(t *testing.T) {
	t.Setenv("ANTAPI_API_KEY", "")
	missing := filepath.Join(t.TempDir(), "missing-config.json")
	for _, args := range [][]string{{"dns"}, {"dns", "--help"}, {"dns", "lookup", "--help"}, {"dns", "email-security", "--help"}} {
		code, out, errOut := execute(t, context.Background(), missing, args...)
		if len(args) == 3 {
			flag := map[string]string{"lookup": "--compare-resolvers", "email-security": "--analyze-spf"}[args[1]]
			if !strings.Contains(out, flag) {
				t.Errorf("help is missing %s", flag)
			}
		}
		if code != 0 || out == "" || errOut != "" {
			t.Fatalf("help read configuration: args=%v code=%d stderr=%s", args, code, errOut)
		}
	}
	invalid := [][]string{
		{"lookup", "example.com", "--analyze-spf"}, {"email-security", "example.com", "--compare-resolvers"},
		{"lookup", "example.com", "--compare-resolvers", "--compare-resolvers"},
		{"email-security", "example.com", "--analyze-spf", "--analyze-spf"},
		{"lookup"}, {"lookup", "example.com", "extra"}, {"unknown"},
		{"lookup", "example.com", "--types", "ANY"}, {"lookup", "example.com", "--types", ""},
		{"lookup", "example.com", "--types", "A,,TXT"},
		{"lookup", "example.com", "--types", "A,A,A,A,A,A,A,A,A"},
		{"lookup", "example.com", "--types", "A", "--types", "MX"},
		{"lookup", "example.com", "--idempotency-key", "unsafe key"},
		{"email-security"}, {"email-security", "example.com", "--dkim-selectors", ""},
		{"email-security", "example.com", "--dkim-selectors", "a,b,c,d,e,f"},
		{"email-security", "example.com", "--dkim-selectors", "-selector"},
		{"email-security", "example.com", "--dkim-selectors", strings.Repeat("x", 64)},
		{"email-security", "example.com", "--dkim-selectors", "a/b"},
		{"email-security", "example.com", "--types", "MX"},
	}
	for _, domain := range []string{"http://example.com", "192.0.2.1", "localhost", "a.local", "example.internal", "example.123", "a..com", "a.com/path", "$(secret).com"} {
		invalid = append(invalid, []string{"lookup", domain}, []string{"email-security", domain})
	}
	for _, args := range invalid {
		code, out, errOut := execute(t, context.Background(), missing, append([]string{"dns"}, args...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "Invalid command or options") || strings.Contains(errOut, "secret") || strings.Contains(errOut, "CLI_CONFIGURATION_ERROR") {
			t.Fatalf("invalid DNS input must fail before configuration: args=%v code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestDNSFailuresAreSafeAndNotRetried(t *testing.T) {
	for _, operation := range []string{"lookup", "email-security"} {
		for _, status := range []int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusTooManyRequests, http.StatusGatewayTimeout} {
			t.Run(fmt.Sprintf("%s_%d", operation, status), func(t *testing.T) {
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					w.WriteHeader(status)
					fmt.Fprintf(w, `{"code":1400,"error":%q}`, testKey)
				}))
				defer server.Close()
				code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), "dns", operation, "example.com", "--idempotency-key", "dns-safe-1", "--json")
				if code != 1 || out != "" || calls.Load() != 1 || !strings.Contains(errOut, "CLI_PLATFORM_ERROR") || strings.Contains(errOut, testKey) {
					t.Fatalf("unsafe failure handling: exit=%d calls=%d stderr=%q", code, calls.Load(), errOut)
				}
			})
		}
	}
}

func TestDNSResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"padding":%q}}`, strings.Repeat("x", 513<<10))
	}))
	defer server.Close()
	code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), "dns", "lookup", "example.com", "--json")
	if code != 1 || out != "" || !strings.Contains(errOut, "CLI_INVALID_RESPONSE") {
		t.Fatalf("oversized DNS response was not rejected: exit=%d stderr=%q", code, errOut)
	}
}

func TestDNSRootHelpIsDiscoverable(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run(context.Background(), []string{"antapi", "--help"}, &out, &errOut, BuildInfo{})
	if code != 0 || !strings.Contains(out.String(), "dns") {
		t.Fatal("DNS is missing from root help")
	}
}
