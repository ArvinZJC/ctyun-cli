/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package release

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestUpgradeLongExecutableNames checks repeated upgrades of two renamed
// binaries that fill a directory entry and differ only at the end.
func TestUpgradeLongExecutableNames(t *testing.T) {
	dir := t.TempDir()
	prefix := strings.Repeat("x", 250)
	for _, suffix := range []string{"a.exe", "b.exe"} {
		target := filepath.Join(dir, prefix+suffix)
		if err := os.WriteFile(target, []byte("original"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, content := range []string{"first-" + suffix, "second-" + suffix} {
			archive := writeTarGz(t, []tarEntry{{name: binaryNameForTest(), body: content}})
			if err := InstallArtifact(InstallOptions{CurrentExecutable: target, ArchivePath: archive, BinaryName: binaryNameForTest()}); err != nil {
				t.Fatalf("upgrade to %q: %v", content, err)
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != content {
				t.Fatalf("installed %q, want %q: %v", data, content, err)
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// The two executables share the parent but keep separate backups.
		if len(entries) != 3 {
			t.Fatalf("found %d entries after upgrades, want two executables and one backup directory", len(entries))
		}
		entries, err = os.ReadDir(filepath.Join(dir, ".ctyun-previous"))
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(entries) != 2 {
		t.Fatalf("found %d entries after upgrades, want two", len(entries))
	}
}

// failingArchiveOutput retains the real destination and models deferred storage failures.
type failingArchiveOutput struct {
	io.WriteCloser
	writeErr, closeErr error
	closed             bool
}

// Write injects a destination write failure when configured.
func (f *failingArchiveOutput) Write(data []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.WriteCloser.Write(data)
}

// Close closes the destination and optionally reports failure flushing its data.
func (f *failingArchiveOutput) Close() error {
	f.closed = true
	err := f.WriteCloser.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

// TestExtractBinaryFilesystemConflicts rejects collisions while preserving existing files.
func TestExtractBinaryFilesystemConflicts(t *testing.T) {
	for _, kind := range []string{"directory parent", "file parent", "output directory"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			blocked := filepath.Join(root, "blocked")
			entries := []tarEntry{{name: "blocked/ctyun", body: "new"}}
			if kind == "output directory" {
				if err := os.Mkdir(blocked, 0700); err != nil {
					t.Fatal(err)
				}
				entries = []tarEntry{{name: "blocked", body: "new"}}
			} else {
				if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
				if kind == "directory parent" {
					entries = []tarEntry{{name: "blocked/subdir", dir: true}}
				}
			}
			if _, err := ExtractBinary(writeTarGz(t, entries), root, "ctyun"); err == nil {
				t.Fatal("conflicting extraction succeeded")
			}
			if kind != "output directory" {
				data, err := os.ReadFile(blocked)
				if err != nil || string(data) != "keep" {
					t.Fatalf("existing file changed: %q, %v", data, err)
				}
			}
		})
	}
}

// TestInstallRejectsBadGzipChecksum keeps the current executable when only the gzip trailer is corrupt.
func TestInstallRejectsBadGzipChecksum(t *testing.T) {
	current := filepath.Join(t.TempDir(), binaryNameForTest())
	if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := writeTarGz(t, []tarEntry{{name: filepath.Base(current), body: "new"}})
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-8] ^= 1 // The gzip trailer starts with the four-byte CRC.
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallArtifact(InstallOptions{CurrentExecutable: current, ArchivePath: archive}); !errors.Is(err, gzip.ErrChecksum) {
		t.Errorf("expected a gzip checksum error, got %v", err)
	}
	if got, err := os.ReadFile(current); err != nil || string(got) != "old" {
		t.Fatalf("current executable after failed upgrade = %q, %v", got, err)
	}
}

// TestExtractBinaryInvalidTar rejects valid gzip data that cannot form a tar header.
func TestExtractBinaryInvalidTar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(f)
	if _, err := writer.Write([]byte("invalid tar")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractBinary(path, t.TempDir(), "ctyun"); err == nil {
		t.Fatal("invalid tar accepted")
	}
}

// TestInstallArtifactStorageFailures preserves the current executable and removes staging.
func TestInstallArtifactStorageFailures(t *testing.T) {
	originalOpen, originalChmod := openArchiveOutput, chmodInstalledBinary
	t.Cleanup(func() { openArchiveOutput = originalOpen; chmodInstalledBinary = originalChmod })
	failure := errors.New("storage failure")
	for _, stage := range []string{"create output", "write", "close", "chmod", "temporary directory"} {
		t.Run(stage, func(t *testing.T) {
			openArchiveOutput = originalOpen
			chmodInstalledBinary = originalChmod
			root := t.TempDir()
			current := filepath.Join(root, "ctyun")
			if err := os.WriteFile(current, []byte("old"), 0700); err != nil {
				t.Fatal(err)
			}
			archive := writeTarGz(t, []tarEntry{{name: "ctyun", body: "new"}})
			var output *failingArchiveOutput
			options := InstallOptions{CurrentExecutable: current, ArchivePath: archive, BinaryName: "ctyun"}
			switch stage {
			case "temporary directory":
				options.TempDir = filepath.Join(root, "missing")
			case "chmod":
				chmodInstalledBinary = func(string, os.FileMode) error { return failure }
			default:
				openArchiveOutput = func(path string, flag int, mode os.FileMode) (io.WriteCloser, error) {
					if stage == "create output" {
						return nil, failure
					}
					f, err := os.OpenFile(path, flag, mode)
					if err != nil {
						return nil, err
					}
					output = &failingArchiveOutput{WriteCloser: f}
					if stage == "write" {
						output.writeErr = failure
					} else {
						output.closeErr = failure
					}
					return output, nil
				}
			}
			err := InstallArtifact(options)
			if err == nil || stage != "temporary directory" && !errors.Is(err, failure) {
				t.Fatalf("install error=%v", err)
			}
			data, readErr := os.ReadFile(current)
			if readErr != nil || string(data) != "old" {
				t.Fatalf("current binary=%q, %v", data, readErr)
			}
			entries, readErr := os.ReadDir(root)
			if readErr != nil || len(entries) != 1 || entries[0].Name() != "ctyun" {
				t.Fatalf("staging remains: %v, %v", entries, readErr)
			}
			if output != nil && !output.closed {
				t.Error("destination handle leaked")
			}
		})
	}
}

// TestInstallArtifactChecksTargetAfterExtraction protects a replacement that
// arrives while the staged executable is being prepared.
func TestInstallArtifactChecksTargetAfterExtraction(t *testing.T) {
	for _, change := range []string{"replace", "rewrite", "remove", "directory"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			current := filepath.Join(root, binaryNameForTest())
			if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			archive := writeTarGz(t, []tarEntry{{name: binaryNameForTest(), body: "update"}})
			original := chmodInstalledBinary
			t.Cleanup(func() { chmodInstalledBinary = original })
			changed := false
			chmodInstalledBinary = func(path string, mode os.FileMode) error {
				if err := original(path, mode); err != nil {
					t.Fatal(err)
				}
				if change != "rewrite" {
					if err := os.Rename(current, current+".saved"); err != nil {
						t.Fatal(err)
					}
				}
				switch change {
				case "replace", "rewrite":
					if err := os.WriteFile(current, []byte("other installer"), 0o755); err != nil {
						t.Fatal(err)
					}
				case "directory":
					if err := os.Mkdir(current, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				changed = true
				return nil
			}
			err := InstallArtifact(InstallOptions{CurrentExecutable: current, ArchivePath: archive})
			if err == nil || !changed {
				t.Errorf("target changed during extraction: changed=%t, error=%v", changed, err)
			}
			switch change {
			case "remove":
				if _, err := os.Lstat(current); !os.IsNotExist(err) {
					t.Fatalf("recreated removed executable: %v", err)
				}
			case "directory":
				if info, err := os.Stat(current); err != nil || !info.IsDir() {
					t.Fatalf("replaced directory: %v", err)
				}
			default:
				if data, err := os.ReadFile(current); err != nil || string(data) != "other installer" {
					t.Fatalf("lost concurrent update: %q, %v", data, err)
				}
			}
		})
	}
}

// TestCompetingUpgradesPublishOnce gives every installer the same snapshot.
// Only the first publisher may replace that image.
func TestCompetingUpgradesPublishOnce(t *testing.T) {
	current := filepath.Join(t.TempDir(), binaryNameForTest())
	if err := os.WriteFile(current, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	expected, err := ExecutableSnapshot(current)
	if err != nil {
		t.Fatal(err)
	}
	opts := InstallOptions{CurrentExecutable: current, ExpectedExecutable: expected,
		ArchivePath: writeTarGz(t, []tarEntry{{name: binaryNameForTest(), body: "updated"}})}
	const attempts = 8
	results := make(chan error, attempts)
	for range attempts {
		go func() { results <- InstallArtifact(opts) }()
	}
	applied := 0
	for range attempts {
		if err := <-results; err == nil {
			applied++
		} else if err.Error() != "error.upgrade_executable_changed" {
			t.Errorf("unexpected competing upgrade error: %v", err)
		}
	}
	if data, err := os.ReadFile(current); applied != 1 || err != nil || string(data) != "updated" {
		t.Fatalf("applied %d times, executable = %q, %v", applied, data, err)
	}
}

// TestInstallArtifactReportsRollbackFailure preserves both causes when the original binary can only be recovered from its backup.
func TestInstallArtifactReportsRollbackFailure(t *testing.T) {
	current := filepath.Join(t.TempDir(), "ctyun")
	if err := os.WriteFile(current, []byte("original"), 0755); err != nil {
		t.Fatal(err)
	}
	archive := writeTarGz(t, []tarEntry{{name: "ctyun", body: "updated"}})
	replaceErr, restoreErr := errors.New("replace failed"), errors.New("restore failed")
	var backup string
	err := InstallArtifact(InstallOptions{CurrentExecutable: current, ArchivePath: archive, Rename: func(from, to string) error {
		switch from {
		case current:
			backup = to
			return os.Rename(from, to)
		case backup:
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: restoreErr}
		default:
			return replaceErr
		}
	}})
	if !errors.Is(err, replaceErr) || !errors.Is(err, restoreErr) {
		t.Fatalf("missing replacement or rollback cause: %v", err)
	}
	data, err := os.ReadFile(backup)
	if err != nil || string(data) != "original" {
		t.Fatalf("backup=%q err=%v", data, err)
	}
}
