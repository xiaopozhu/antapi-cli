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

func TestSSLCommandUsesPublishedGatewayContract(t *testing.T) {
	for _, tc := range []struct {
		name, body, result string
		args               []string
	}{
		{"inspect_defaults", `{"domain":"antapi.dev"}`, `{"domain":{"normalized":"antapi.dev","port":443},"verification":{"trusted":true},"summary":{"grade":"A","score":100,"status":"valid"}}`, []string{"inspect", "antapi.dev", "--json"}},
		{"inspect_unicode", `{"domain":"例子.中国"}`, `{"domain":{"normalized":"xn--fsqu00a.xn--fiqs8s","port":443},"summary":{"grade":"A","score":100,"status":"valid"}}`, []string{"inspect", "例子.中国", "--json"}},
		{"inspect_port_and_idempotency", `{"domain":"antapi.dev","port":8443,"include_pem":true}`, `{"domain":{"normalized":"antapi.dev","port":8443},"connection":{"tls_version":"TLS 1.3"},"chain_pem":"-----BEGIN CERTIFICATE-----\nTEST\n-----END CERTIFICATE-----\n","summary":{"grade":"A","score":100,"status":"valid"}}`, []string{"inspect", "antapi.dev", "--port", "8443", "--include-pem", "--idempotency-key", "ssl-job-1", "--json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/ssl/v1/inspect" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer "+testKey || r.Header.Get("Content-Type") != "application/json" {
					t.Error("request does not match the public SSL contract")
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
				if tc.name == "inspect_port_and_idempotency" {
					wantKey = "ssl-job-1"
				}
				if r.Header.Get("Idempotency-Key") != wantKey {
					t.Error("unexpected idempotency key")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "req-ssl-1")
				w.Header().Set("X-AntAPI-Receipt-ID", "9007199254740994")
				w.Header().Set("X-AntAPI-Debit-Atoms", "2000000")
				fmt.Fprintf(w, `{"code":0,"data":%s}`, tc.result)
			}))
			defer server.Close()
			args := append([]string{"ssl"}, tc.args...)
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
			if !reflect.DeepEqual(data, wantData) || got.Code != 0 || got.Metadata.HTTPStatus != 200 || got.Metadata.RequestID != "req-ssl-1" || got.Metadata.ReceiptID != "9007199254740994" || got.Metadata.DebitAtoms != "2000000" {
				t.Fatalf("response data or metadata was not preserved: %s", out)
			}
		})
	}
}

func TestSSLHelpAndValidationPrecedeConfiguration(t *testing.T) {
	t.Setenv("ANTAPI_API_KEY", "")
	missing := filepath.Join(t.TempDir(), "missing-config.json")
	for _, args := range [][]string{{"ssl"}, {"ssl", "--help"}, {"ssl", "inspect", "--help"}} {
		code, out, errOut := execute(t, context.Background(), missing, args...)
		if code != 0 || out == "" || errOut != "" {
			t.Fatalf("help read configuration: args=%v code=%d stderr=%s", args, code, errOut)
		}
	}
	invalid := [][]string{
		{"inspect"}, {"inspect", "example.com", "extra"}, {"unknown"},
		{"inspect", "example.com", "--port", "22"},
		{"inspect", "example.com", "--port", "80"},
		{"inspect", "example.com", "--port", "0"},
		{"inspect", "example.com", "--port", "-1"},
		{"inspect", "example.com", "--port", "abc"},
		{"inspect", "example.com", "--port", "443", "--port", "8443"},
		{"inspect", "example.com", "--idempotency-key", "unsafe key"},
	}
	for _, domain := range []string{"http://example.com", "192.0.2.1", "localhost", "a.local", "example.internal", "svc.lan", "example.123", "a..com", "a.com/path", "example.com:443", "_acme.example.com", "$(secret).com"} {
		invalid = append(invalid, []string{"inspect", domain})
	}
	for _, args := range invalid {
		code, out, errOut := execute(t, context.Background(), missing, append([]string{"ssl"}, args...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "Invalid command or options") || strings.Contains(errOut, "secret") || strings.Contains(errOut, "CLI_CONFIGURATION_ERROR") {
			t.Fatalf("invalid SSL input must fail before configuration: args=%v code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestSSLFailuresAreSafeAndNotRetried(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusGatewayTimeout} {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(status)
				fmt.Fprintf(w, `{"code":1400,"error":%q}`, testKey)
			}))
			defer server.Close()
			code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), "ssl", "inspect", "example.com", "--idempotency-key", "ssl-safe-1", "--json")
			if code != 1 || out != "" || calls.Load() != 1 || !strings.Contains(errOut, "CLI_PLATFORM_ERROR") || strings.Contains(errOut, testKey) {
				t.Fatalf("unsafe failure handling: exit=%d calls=%d stderr=%q", code, calls.Load(), errOut)
			}
		})
	}
}

func TestSSLResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"padding":%q}}`, strings.Repeat("x", 513<<10))
	}))
	defer server.Close()
	code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), "ssl", "inspect", "example.com", "--json")
	if code != 1 || out != "" || !strings.Contains(errOut, "CLI_INVALID_RESPONSE") {
		t.Fatalf("oversized SSL response was not rejected: exit=%d stderr=%q", code, errOut)
	}
}

func TestSSLRootHelpIsDiscoverable(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run(context.Background(), []string{"antapi", "--help"}, &out, &errOut, BuildInfo{})
	if code != 0 || !strings.Contains(out.String(), "ssl") {
		t.Fatal("SSL is missing from root help")
	}
}
