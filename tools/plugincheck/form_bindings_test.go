/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/cli"
)

// TestServiceFormBindings decodes each request as a server would. A JSON
// object with a form media type can pass fixture checks while losing every field.
func TestServiceFormBindings(t *testing.T) {
	root := repoPath(t, "plugins")
	work := t.TempDir()
	for _, name := range []string{"dms", "mse"} {
		if err := os.CopyFS(filepath.Join(work, "plugins", name), os.DirFS(filepath.Join(root, name))); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)
	for _, tc := range []struct {
		name, path, media, status string
		args                      []string
		fields                    url.Values
	}{
		{
			"DMS organisation", "/teledb-dms/v1/tenant/editTenant", "multipart/form-data", "200",
			[]string{"dms", "organization", "update", "--dms-tenant-id", "1", "--dms-tenant-name", "研发 + A&B"},
			url.Values{"dmsTenantId": {"1"}, "dmsTenantName": {"研发 + A&B"}},
		},
		{
			"MSE lane", "/msgc/v1/swimming/removeSwimming", "application/x-www-form-urlencoded", "2000",
			[]string{"mse", "governance", "lane", "delete", "--group-id", "101", "--swimming-id", "201"},
			url.Values{"groupId": {"101"}, "swimmingId": {"201"}},
		},
		{
			"MSE lane group", "/msgc/v1/swimming/removeGroup", "application/x-www-form-urlencoded", "2000",
			[]string{"mse", "governance", "lane-group", "delete", "--group-id", "1"},
			url.Values{"groupId": {"1"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"--yes"}, tc.args...)
			if tc.args[0] == "mse" {
				args = append(args, "--region", "region-test", "--msnamespace", "ns-test")
			}
			calls := 0
			transport := nativeWireTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || media != tc.media || r.Method != http.MethodPost || r.URL.Path != tc.path || r.URL.RawQuery != "" {
					t.Fatalf("unexpected request: %s %s %q (%v)", r.Method, r.URL, media, err)
				}
				if media == "multipart/form-data" {
					if err := r.ParseMultipartForm(1 << 20); err != nil {
						t.Fatal(err)
					}
					if err := r.MultipartForm.RemoveAll(); err != nil {
						t.Fatal(err)
					}
				} else {
					if r.Header.Get("regionId") != "region-test" || r.Header.Get("msnamespace") != "ns-test" {
						t.Fatal("missing MSE scope headers")
					}
					if err := r.ParseForm(); err != nil {
						t.Fatal(err)
					}
				}
				if !reflect.DeepEqual(r.PostForm, tc.fields) {
					t.Fatalf("form fields = %v, want %v", r.PostForm, tc.fields)
				}
				body := `{"statusCode":` + tc.status + `,"returnObj":[]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			err := cli.Run(cli.Config{
				Args: args, Stdout: io.Discard, Stderr: io.Discard, PluginRoot: t.TempDir(), HTTPTransport: transport,
				Env: func(key string) string { return map[string]string{"CTYUN_AK": "test-ak", "CTYUN_SK": "test-sk"}[key] },
			})
			if err != nil || calls != 1 {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
		})
	}
}
