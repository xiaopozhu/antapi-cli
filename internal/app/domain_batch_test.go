package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestNewBatchAndDomainCommandsUsePublishedGatewayContracts(t *testing.T) {
	t.Setenv("TEST_HOOK_SECRET", "whsec_cli_secret_123456")
	for _, tc := range []struct {
		name, method, path, query, body, result string
		status                                  int
		args                                    []string
		wantIdem                                string
	}{
		{
			name: "dns_batch", method: http.MethodPost, path: "/dns/v1/batch", status: http.StatusOK,
			body:     `{"domains":["antapi.dev","example.com"],"types":["A","MX"]}`,
			result:   `{"summary":{"submitted":2,"unique":2,"succeeded":2,"failed":0}}`,
			args:     []string{"dns", "batch", "antapi.dev", "ANTAPI.DEV.", "example.com", "--types", "a,mx", "--idempotency-key", "dns-b-1", "--json"},
			wantIdem: "dns-b-1",
		},
		{
			name: "ssl_check_all_ips", method: http.MethodPost, path: "/ssl/v1/inspect", status: http.StatusOK,
			body:   `{"domain":"antapi.dev","check_all_ips":true}`,
			result: `{"consistency":{"state":"consistent","checked_count":2}}`,
			args:   []string{"ssl", "inspect", "antapi.dev", "--check-all-ips", "--json"},
		},
		{
			name: "ssl_batch", method: http.MethodPost, path: "/ssl/v1/batch", status: http.StatusOK,
			body:     `{"domains":["antapi.dev","example.com"],"port":8443}`,
			result:   `{"summary":{"submitted":2,"unique":2,"succeeded":2,"failed":0,"port":8443}}`,
			args:     []string{"ssl", "batch", "antapi.dev,example.com", "--port", "8443", "--idempotency-key", "ssl-b-1", "--json"},
			wantIdem: "ssl-b-1",
		},
		{
			name: "domain_profile", method: http.MethodPost, path: "/domain/v1/profile", status: http.StatusOK,
			body:     `{"domain":"antapi.dev","port":443,"dkim_selectors":["google"],"analyze_spf":true,"check_all_ips":true}`,
			result:   `{"risk":{"level":"low","score":0,"evaluated_engines":4}}`,
			args:     []string{"domain", "profile", "antapi.dev", "--port", "443", "--dkim-selectors", "google", "--analyze-spf", "--check-all-ips", "--idempotency-key", "dom-1", "--json"},
			wantIdem: "dom-1",
		},
		{
			name: "whois_batch_create_webhook", method: http.MethodPost, path: "/whois/v1/batches", status: http.StatusAccepted,
			body:     `{"domains":["antapi.dev","example.com"],"webhook_url":"https://hooks.example.com/cb","webhook_secret":"whsec_cli_secret_123456"}`,
			result:   `{"job_id":"BatchABC0123_-xy","status":"queued"}`,
			args:     []string{"whois", "batch", "create", "antapi.dev", "example.com", "--webhook-url", "https://hooks.example.com/cb", "--webhook-secret-env", "TEST_HOOK_SECRET", "--idempotency-key", "wb-1", "--json"},
			wantIdem: "wb-1",
		},
		{
			name: "whois_batch_status", method: http.MethodGet, path: "/whois/v1/batches/BatchABC0123_-xy", status: http.StatusOK,
			result: `{"job_id":"BatchABC0123_-xy","status":"completed"}`,
			args:   []string{"whois", "batch", "status", "BatchABC0123_-xy", "--json"},
		},
		{
			name: "whois_batch_results", method: http.MethodGet, path: "/whois/v1/batches/BatchABC0123_-xy/results", query: "cursor=abc123&limit=50", status: http.StatusOK,
			result: `{"results":[],"has_more":false}`,
			args:   []string{"whois", "batch", "results", "BatchABC0123_-xy", "--cursor", "abc123", "--limit", "50", "--json"},
		},
		{
			name: "whois_batch_cancel", method: http.MethodPost, path: "/whois/v1/batches/BatchABC0123_-xy:cancel", status: http.StatusOK,
			body:   `{}`,
			result: `{"job_id":"BatchABC0123_-xy","status":"cancelled"}`,
			args:   []string{"whois", "batch", "cancel", "BatchABC0123_-xy", "--json"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != tc.method || r.URL.Path != tc.path || r.URL.RawQuery != tc.query || r.Header.Get("Authorization") != "Bearer "+testKey {
					t.Errorf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
				}
				if r.Header.Get("Idempotency-Key") != tc.wantIdem {
					t.Errorf("idempotency=%q want=%q", r.Header.Get("Idempotency-Key"), tc.wantIdem)
				}
				if tc.body != "" {
					var gotBody, wantBody map[string]any
					if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
						t.Error(err)
					}
					_ = json.Unmarshal([]byte(tc.body), &wantBody)
					if !reflect.DeepEqual(gotBody, wantBody) {
						t.Errorf("body=%v want=%v", gotBody, wantBody)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "req-new-1")
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"code":0,"data":%s}`, tc.result)
			}))
			defer server.Close()
			code, out, errOut := execute(t, context.Background(), setupProfile(t, server.URL, 5), tc.args...)
			if code != 0 || errOut != "" || calls.Load() != 1 {
				t.Fatalf("exit=%d calls=%d stderr=%q stdout=%q", code, calls.Load(), errOut, out)
			}
		})
	}
}

func TestNewCommandsValidationPrecedesConfiguration(t *testing.T) {
	t.Setenv("ANTAPI_API_KEY", "")
	missing := filepath.Join(t.TempDir(), "missing-config.json")
	for _, helpArgs := range [][]string{
		{"domain"}, {"domain", "--help"}, {"domain", "profile", "--help"},
		{"dns", "batch", "--help"}, {"ssl", "batch", "--help"},
		{"whois", "batch"}, {"whois", "batch", "create", "--help"}, {"whois", "batch", "status", "--help"},
		{"whois", "batch", "results", "--help"}, {"whois", "batch", "cancel", "--help"},
	} {
		code, out, errOut := execute(t, context.Background(), missing, helpArgs...)
		if code != 0 || out == "" || errOut != "" {
			t.Fatalf("help failed: args=%v code=%d stderr=%q", helpArgs, code, errOut)
		}
	}
	for _, invalidArgs := range [][]string{
		{"dns", "batch"},
		{"dns", "batch", "localhost"},
		{"ssl", "batch"},
		{"ssl", "batch", "antapi.dev", "--port", "22"},
		{"domain", "profile"},
		{"domain", "profile", "127.0.0.1"},
		{"whois", "batch", "create", "antapi.dev", "--webhook-url", "http://hooks.example.com/cb"},
		{"whois", "batch", "create", "antapi.dev", "--webhook-url", "https://127.0.0.1/cb"},
		{"whois", "batch", "create", "antapi.dev", "--webhook-secret-env", "MY_SECRET"},
		{"whois", "batch", "status", "short"},
		{"whois", "batch", "results", "BatchABC0123_-xy", "--limit", "501"},
		{"whois", "batch", "cancel", "bad/id"},
	} {
		code, out, errOut := execute(t, context.Background(), missing, invalidArgs...)
		if code != 2 || out != "" || errOut == "" {
			t.Fatalf("expected exit 2 for %v, got code=%d stdout=%q stderr=%q", invalidArgs, code, out, errOut)
		}
	}
}
