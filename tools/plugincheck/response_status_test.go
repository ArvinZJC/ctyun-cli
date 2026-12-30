/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package plugincheck

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/cli"
	"github.com/ArvinZJC/ctyun-cli/internal/client"
	"github.com/ArvinZJC/ctyun-cli/internal/jsonvalue"
	"github.com/ArvinZJC/ctyun-cli/internal/plugin"
)

// checkResponseStatus exercises the live JSON decoder with an HTTP success.
// A successful HTTP exchange can still carry a service error.
func checkResponseStatus(t *testing.T, id string, op plugin.Operation, body string, want bool) {
	t.Helper()
	response := &client.HTTPResponse{Status: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
	spec := client.RequestSpec{Method: op.Method, Response: op.Response}
	if _, err := client.DecodeHTTPResponse(response, spec); (err == nil) != want {
		t.Errorf("%s response %s: success = %t, want %t (error %v)", id, body, err == nil, want, err)
	}
}

// TestCloudFunctionResponseStatus checks zero as success for every Cloud Function
// operation, including acknowledgements without a result object.
func TestCloudFunctionResponseStatus(t *testing.T) {
	bundle := loadStorageReviewContext(t, "cf").bundle
	for id, op := range bundle.APIs.Operations {
		checkResponseStatus(t, id, op, `{"statusCode":0,"error":"CF_0","message":""}`, true)
		checkResponseStatus(t, id, op, `{"statusCode":0,"returnObj":{"status":"completed"}}`, true)
		checkResponseStatus(t, id, op, `{"statusCode":800,"returnObj":true}`, false)
		checkResponseStatus(t, id, op, `{"statusCode":1,"error":"CF_1"}`, false)
		checkResponseStatus(t, id, op, `{"returnObj":true}`, false)
	}
}

// TestECPCResponseStatus distinguishes the shared image and traffic monitor
// response fields while retaining the same table selector.
func TestECPCResponseStatus(t *testing.T) {
	ctx := loadStorageReviewContext(t, "ecpc")
	for _, id := range []string{
		"v4.ecpc.image.describe-share-images",
		"v4.ecpc.image.accept-share-mirrors",
		"v4.ecpc.image.reject-share-mirrors",
		"v4.ecpc.bandwidth.describe-bandwidth-traffic-monitor",
	} {
		field := "statusCode"
		if id == "v4.ecpc.bandwidth.describe-bandwidth-traffic-monitor" {
			field = "code"
		}
		op := ctx.bundle.APIs.Operations[id]
		checkResponseStatus(t, id, op, `{"`+field+`":0}`, true)
		checkResponseStatus(t, id, op, `{"`+field+`":1}`, false)
		checkResponseStatus(t, id, op, `{"statusCode":800}`, false)
		checkResponseStatus(t, id, op, `{"data":{}}`, false)
		table := ctx.bundle.Tables.Tables[ctx.commands[id].Table]
		if len(table.Columns) == 0 || table.Columns[0].Key != "code" || table.Columns[0].Path != field {
			t.Errorf("%s: expected the code selector to read %s", id, field)
		}
	}
}

// TestSQLServerDiskStatus checks the documented status of the disk type
// lookup, including responses with an otherwise valid list of disk types.
func TestSQLServerDiskStatus(t *testing.T) {
	const id = "v1.rds-sqlserver.disk-type.list"
	op := loadStorageReviewContext(t, "rds-sqlserver").bundle.APIs.Operations[id]
	checkResponseStatus(t, id, op, `{"statusCode":"200","returnObj":{"data":[]}}`, true)
	checkResponseStatus(t, id, op, `{"statusCode":200,"returnObj":{"data":[]}}`, true)
	checkResponseStatus(t, id, op, `{"statusCode":500,"returnObj":{"data":[]}}`, false)
	checkResponseStatus(t, id, op, `{"statusCode":800,"returnObj":{"data":[]}}`, false)
}

// TestWrappedServiceStatus checks the documented status inside the HTTP
// envelope used by the captured backup, recovery and storage responses.
func TestWrappedServiceStatus(t *testing.T) {
	for _, tc := range []struct{ name, id string }{
		{"vbs", "v4.vbs.task.list"},
		{"cdr", "v4.cdr.protection-group.show"},
		{"cdr", "v4.cdr.protection-group.create"},
		{"zos", "v4.zos.bucket-statistics.show"},
	} {
		op := loadStorageReviewContext(t, tc.name).bundle.APIs.Operations[tc.id]
		checkResponseStatus(t, tc.id, op, `{"httpstatus":200,"httpresult":{"statusCode":800}}`, true)
		checkResponseStatus(t, tc.id, op, `{"httpstatus":200,"httpresult":{"statusCode":900,"returnObj":{}}}`, false)
	}
}

// TestVBSTaskResponseShapes uses both the published response schema and the
// wrapped example. The table and waiter must agree without changing JSON output.
func TestVBSTaskResponseShapes(t *testing.T) {
	const task = "21bad727-43de-484b-af69-2b38864bc99c"
	const result = `{"statusCode":800,"returnObj":{"backupTaskList":[{"taskID":"` + task + `","status":"success"}]}}`
	for _, body := range []string{result, `{"httpstatus":200,"httpresult":` + result + `}`} {
		for _, format := range []string{"table", "json"} {
			calls := 0
			transport := nativeWireTransport(func(*http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					t.Fatal("unexpected extra poll")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			args := []string{"--lang", "en-GB", "--output", format, "--wait", "vbs.task.completed", "vbs", "task", "list", "--region", "test", "--task-id", task}
			if format == "table" {
				args = append(args, "--cols", "task_id,status")
			}
			var out, warnings bytes.Buffer
			err := cli.Run(cli.Config{Args: args, Config: []byte("{}"), PluginRoot: t.TempDir(), Stdout: &out, Stderr: &warnings, HTTPTransport: transport, Env: func(k string) string { return map[string]string{"CTYUN_AK": "test-ak", "CTYUN_SK": "test-sk"}[k] }})
			if err != nil || calls != 1 || !strings.Contains(out.String(), task) {
				t.Errorf("%s calls=%d output=%q error=%v", format, calls, out.String(), err)
				continue
			}
			status := out.String()
			if format == "json" {
				status = warnings.String()
				want, err := client.DecodeResponse([]byte(body))
				if err != nil {
					t.Fatal(err)
				}
				if got, err := client.DecodeResponse(out.Bytes()); err != nil || !jsonvalue.Equal(got, want) {
					t.Errorf("changed JSON response: %s (%v)", out.String(), err)
				}
			}
			if !strings.Contains(status, `waiter "vbs.task.completed": success`) {
				t.Errorf("%s: missing waiter success: %s", format, status)
			}
		}
	}
}
