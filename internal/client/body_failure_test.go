/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package client

import (
	"io"
	"os"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/staging"
)

// faultSnapshot injects disk write, stat and close failures while retaining real cleanup paths.
type faultSnapshot struct {
	*os.File
	writeErr, statErr, closeErr error
	afterClose                  func(string) error
}

// Write emulates a failed spool write when configured.
func (f faultSnapshot) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.File.Write(p)
}

// Stat emulates a lost descriptor when configured.
func (f faultSnapshot) Stat() (os.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	return f.File.Stat()
}

// Close releases the real descriptor before reporting a configured close failure.
func (f faultSnapshot) Close() error {
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	if err == nil && f.afterClose != nil {
		return f.afterClose(f.Name())
	}
	return err
}

// TestSnapshotDiskFailures removes partial snapshots after every filesystem failure.
func TestSnapshotDiskFailures(t *testing.T) {
	for _, kind := range []string{"write", "stat", "close", "removed", "replaced"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			var path string
			err := staging.WithFile(dir+string(os.PathSeparator), "spool", func(f staging.File) error {
				path = f.Name()
				wrapped := faultSnapshot{File: f.File}
				switch kind {
				case "write":
					wrapped.writeErr = io.ErrShortWrite
				case "stat":
					wrapped.statErr = io.ErrClosedPipe
				case "close":
					wrapped.closeErr = io.ErrClosedPipe
				case "removed":
					wrapped.afterClose = os.Remove
				case "replaced":
					wrapped.afterClose = func(path string) error {
						other := path + ".other"
						if err := os.WriteFile(other, []byte("different"), 0600); err != nil {
							t.Fatal(err)
						}
						return os.Rename(other, path)
					}
				}
				body, err := encodeBody(BodyInput{Encoding: "multipart", Parts: []BodyPart{{Name: "value", Value: "data"}}}, wrapped)
				if body != nil {
					if closeErr := body.Close(); closeErr != nil {
						t.Error(closeErr)
					}
				}
				return err
			})
			if err == nil || path == "" {
				t.Fatal("disk failure ignored")
			}
			if kind == "replaced" {
				if data, readErr := os.ReadFile(path); readErr != nil || string(data) != "different" {
					t.Errorf("replacement after failure = %q, %v", data, readErr)
				}
				return
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("partial spool retained")
			}
		})
	}
}
