package app

import (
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

func TestIPCommandsUsePublishedGatewayContract(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, result string
		args                     []string
	}{
		{
			name:   "lookup_default",
			path:   "/ip/v1/lookup",
			body:   `{"ip":"1.1.1.1"}`,
			result: `{"ip":"1.1.1.1","version":4,"scope":"public","is_public":true,"asn":{"number":13335,"organization":"CLOUDFLARENET"}}`,
			args:   []string{"lookup", "1.1.1.1", "--json"},
		},
		{
			name:   "lookup_domain",
			path:   "/ip/v1/lookup",
			body:   `{"ip":"antapi.dev"}`,
			result: `{"ip":"104.21.48.10","version":4,"scope":"public","is_public":true,"resolution":{"input":"antapi.dev","normalized":"antapi.dev","selected_ip":"104.21.48.10","total_addresses":2}}`,
			args:   []string{"lookup", "antapi.dev", "--json"},
		},
		{
			name:   "lookup_v6_ptr_and_idempotency",
			path:   "/ip/v1/lookup",
			body:   `{"ip":"2606:4700:4700::1111","include_ptr":true}`,
			result: `{"ip":"2606:4700:4700::1111","version":6,"scope":"public","reverse_dns":{"status":"ok","hostnames":["one.one.one.one"]}}`,
			args:   []string{"lookup", "2606:4700:4700::1111", "--include-ptr", "--idempotency-key", "ip-job-1", "--json"},
		},
		{
			name:   "batch_deduplicated",
			path:   "/ip/v1/batch",
			body:   `{"ips":["1.1.1.1","8.8.8.8"]}`,
			result: `{"results":[{"ip":"1.1.1.1"},{"ip":"8.8.8.8"}],"summary":{"requested":2,"unique":2,"returned":2}}`,
			args:   []string{"batch", "1.1.1.1,::ffff:1.1.1.1", "8.8.8.8", "--idempotency-key", "ip-batch-1", "--json"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != tc.path || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer "+testKey || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				var gotBody, wantBody map[string]any
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Error(err)
				}
				_ = json.Unmarshal([]byte(tc.body), &wantBody)
				if !reflect.DeepEqual(gotBody, wantBody) {
					t.Errorf("payload=%v, want=%v", gotBody, wantBody)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Request-ID", "req-ip-1")
				w.Header().Set("X-AntAPI-Receipt-ID", "9007199254740995")
				w.Header().Set("X-AntAPI-Debit-Atoms", "1000000")
				fmt.Fprintf(w, `{"code":0,"data":%s}`, tc.result)
			}))
			defer server.Close()
			args := append([]string{"ip"}, tc.args...)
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
			if !reflect.DeepEqual(data, wantData) || got.Code != 0 || got.Metadata.HTTPStatus != 200 || got.Metadata.RequestID != "req-ip-1" {
				t.Fatalf("response data or metadata was not preserved: %s", out)
			}
		})
	}
}

func TestIPHelpAndValidationPrecedeConfiguration(t *testing.T) {
	t.Setenv("ANTAPI_API_KEY", "")
	missing := filepath.Join(t.TempDir(), "missing-config.json")
	for _, args := range [][]string{{"ip"}, {"ip", "--help"}, {"ip", "lookup", "--help"}, {"ip", "batch", "--help"}} {
		code, out, errOut := execute(t, context.Background(), missing, args...)
		if code != 0 || out == "" || errOut != "" {
			t.Fatalf("help read configuration: args=%v code=%d stderr=%s", args, code, errOut)
		}
	}
	tooMany := make([]string, 0, maxIPBatchItems+2)
	tooMany = append(tooMany, "batch")
	for i := 0; i < maxIPBatchItems+1; i++ {
		tooMany = append(tooMany, "1.1.1.1")
	}
	invalid := [][]string{
		{"lookup"}, {"lookup", "1.1.1.1", "8.8.8.8"}, {"unknown"},
		{"lookup", "notadomain"},
		{"lookup", "internal.local"},
		{"lookup", "1.1.1.1/24"},
		{"lookup", "1.1.1.1:443"},
		{"lookup", "fe80::1%eth0"},
		{"lookup", "1.1.1.1", "--idempotency-key", "unsafe key"},
		{"batch"},
		{"batch", "1.1.1.1,bad-ip"},
		{"batch", "1.1.1.1,"},
		tooMany,
	}
	for _, args := range invalid {
		code, out, errOut := execute(t, context.Background(), missing, append([]string{"ip"}, args...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "Invalid command or options") || strings.Contains(errOut, "CLI_CONFIGURATION_ERROR") {
			t.Fatalf("invalid IP input must fail before configuration: args=%v code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}
