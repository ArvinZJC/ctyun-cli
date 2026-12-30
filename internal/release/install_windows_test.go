/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package release

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/ArvinZJC/ctyun-cli/internal/testenv"
)

// TestWindowsLongNameBackup checks that changing the case of an executable's
// name on a case-insensitive volume still rotates the same previous image.
func TestWindowsLongNameBackup(t *testing.T) {
	dir := t.TempDir()
	base := strings.Repeat("m", 242) + ".exe"
	current := filepath.Join(dir, base)
	alternate := filepath.Join(dir, strings.ToUpper(base))
	if err := os.WriteFile(current, []byte("first"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(alternate); errors.Is(err, os.ErrNotExist) {
		t.Skip("this directory treats different spellings as separate files")
	} else if err != nil {
		t.Fatal(err)
	}
	slot := filepath.Join(dir, ".ctyun-previous", base)
	previous := "first"
	for i, target := range []string{current, alternate, current} {
		staged := filepath.Join(dir, "next.exe")
		next := fmt.Sprint(i)
		if err := os.WriteFile(staged, []byte(next), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := publishExecutable(target, staged, os.Rename); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 2 {
			t.Fatalf("after upgrade %d, found %d entries, want the executable and one backup directory: %v", i+1, len(entries), err)
		}
		files, err := os.ReadDir(slot)
		if err != nil || len(files) != 1 {
			t.Fatalf("backup contents after upgrade %d: %v, %v", i+1, files, err)
		}
		if data, err := os.ReadFile(filepath.Join(slot, files[0].Name())); err != nil || string(data) != previous {
			t.Fatalf("previous image = %q, want %q: %v", data, previous, err)
		}
		previous = next
	}
}

// TestWindowsLongNameBackupFailures checks cleanup of a newly created parent
// and preservation of unrelated files when the backup path is unavailable.
func TestWindowsLongNameBackupFailures(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, strings.Repeat("m", 242)+".exe")
	staged := filepath.Join(dir, "next.exe")
	parent := filepath.Join(dir, ".ctyun-previous")
	for file, content := range map[string]string{current: "current", staged: "next"} {
		if err := os.WriteFile(file, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	failure := errors.New("cannot move the executable")
	if err := publishExecutable(current, staged, func(string, string) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("move failure: %v", err)
	}
	if _, err := os.Lstat(parent); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty backup parent left after failed upgrade: %v", err)
	}
	restore, err := testenv.RestrictDirectory(dir, 0o500)
	if err != nil {
		t.Fatal(err)
	}
	err = publishExecutable(current, staged, os.Rename)
	if restoreErr := restore(); restoreErr != nil {
		t.Fatal(restoreErr)
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("backup parent creation: %v", err)
	}
	if err := os.WriteFile(parent, []byte("user file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishExecutable(current, staged, os.Rename); err == nil {
		t.Fatal("accepted a file as a backup parent")
	}
	for file, want := range map[string]string{current: "current", staged: "next", parent: "user file"} {
		if data, err := os.ReadFile(file); err != nil || string(data) != want {
			t.Fatalf("%s now contains %q, %v", file, data, err)
		}
	}
}

// TestWindowsBackupFailures leaves both images in place if the backup slot
// cannot be created or its previous image cannot be verified.
func TestWindowsBackupFailures(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "app.exe")
	staged := filepath.Join(dir, "next.exe")
	slot := filepath.Join(dir, ".app.exe.previous")
	if err := clearPreviousImage(slot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing slot: %v", err)
	}
	if _, err := previousImageName(dir); err == nil {
		t.Fatal("hashed a directory as an executable")
	}
	if err := os.WriteFile(staged, []byte("next"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishExecutable(current, staged, os.Rename); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing current image: %v", err)
	}
	if err := os.WriteFile(current, []byte("current"), 0600); err != nil {
		t.Fatal(err)
	}

	restore, err := testenv.RestrictDirectory(dir, 0500)
	if err != nil {
		t.Fatal(err)
	}
	err = publishExecutable(current, staged, os.Rename)
	if restoreErr := restore(); restoreErr != nil {
		t.Fatal(restoreErr)
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("backup creation: %v", err)
	}
	if err := os.Mkdir(slot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := clearPreviousImage(slot); err != nil {
		t.Fatalf("empty slot: %v", err)
	}

	name, err := previousImageName(current)
	if err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(slot, name)
	if err := os.WriteFile(previous, []byte("current"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := windows.UTF16PtrFromString(previous)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = publishExecutable(current, staged, os.Rename)
	if closeErr := windows.CloseHandle(handle); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("unreadable backup: %v", err)
	}
	for file, want := range map[string]string{current: "current", previous: "current", staged: "next"} {
		if data, err := os.ReadFile(file); err != nil || string(data) != want {
			t.Errorf("%s now contains %q, %v", file, data, err)
		}
	}
}

// TestWindowsUpgradeOfRunningExecutable keeps the replaced image running
// until the parent verifies the backup, then retries the blocked upgrade.
func TestWindowsUpgradeOfRunningExecutable(t *testing.T) {
	current, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if archive := os.Getenv("CTYUN_TEST_RUNNING_UPGRADE_ARCHIVE"); archive != "" {
		if err := InstallArtifact(InstallOptions{CurrentExecutable: current, ArchivePath: archive, BinaryName: "ctyun.exe"}); err != nil {
			t.Fatal(err)
		}
		fmt.Println("installed")
		if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
			t.Fatal(err)
		}
		return
	}
	original, err := os.ReadFile(current)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "ctyun.exe")
	if err := os.WriteFile(target, original, 0o755); err != nil {
		t.Fatal(err)
	}
	archive := writeTarGz(t, []tarEntry{{name: "ctyun.exe", body: "new release"}})
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, target, "-test.run=^TestWindowsUpgradeOfRunningExecutable$")
	command.Env = append(os.Environ(), "CTYUN_TEST_RUNNING_UPGRADE_ARCHIVE="+archive)
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		// Without Start or Wait, neither end of the input pipe is closed by exec.
		if reader, ok := command.Stdin.(io.Closer); ok {
			err = errors.Join(err, reader.Close())
		}
		t.Fatal(errors.Join(err, input.Close()))
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if command.ProcessState == nil {
			cancel()
			_ = command.Wait()
		}
	}()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || line != "installed\n" {
		t.Fatalf("self-upgrade: %q, %v", line, err)
	}
	next := InstallOptions{CurrentExecutable: target, ArchivePath: writeTarGz(t, []tarEntry{{name: "ctyun.exe", body: "third release"}})}
	if err := InstallArtifact(next); err == nil {
		t.Fatal("replaced the current binary while the previous executable was still running")
	}
	backupDir := filepath.Join(dir, ".ctyun.exe.previous")
	backups, err := os.ReadDir(backupDir)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, %v", backups, err)
	}
	previous, err := os.ReadFile(filepath.Join(backupDir, backups[0].Name()))
	if err != nil || !bytes.Equal(original, previous) {
		t.Fatalf("original image was not retained: %v", err)
	}
	updated, err := os.ReadFile(target)
	if err != nil || string(updated) != "new release" {
		t.Fatalf("updated image = %q, %v", updated, err)
	}
	if err := input.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := InstallArtifact(next); err != nil {
		t.Fatalf("retry after previous process exited: %v", err)
	}
}

// TestWindowsUpgradeRotatesOnlyItsPreviousImage checks busy, modified and unrelated backup files before replacement.
func TestWindowsUpgradeRotatesOnlyItsPreviousImage(t *testing.T) {
	for _, condition := range []string{"rotate", "busy", "modified", "unrelated", "extra", "directory collision"} {
		t.Run(condition, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "custom.exe")
			backupDir := filepath.Join(dir, ".custom.exe.previous")
			if err := os.WriteFile(target, []byte("first"), 0o755); err != nil {
				t.Fatal(err)
			}
			install := func(content string) error {
				return InstallArtifact(InstallOptions{CurrentExecutable: target, BinaryName: "ctyun.exe", ArchivePath: writeTarGz(t, []tarEntry{{name: "ctyun.exe", body: content}})})
			}
			if condition == "directory collision" {
				if err := os.WriteFile(backupDir, []byte("user file"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := install("second"); err == nil {
					t.Fatal("unrelated destination accepted")
				}
				if data, err := os.ReadFile(backupDir); err != nil || string(data) != "user file" {
					t.Fatalf("unrelated file changed: %q, %v", data, err)
				}
				return
			}
			if err := install("second"); err != nil {
				t.Fatal(err)
			}
			previous := filepath.Join(backupDir, fmt.Sprintf("ctyun-updater-v1-%x.exe", sha256.Sum256([]byte("first"))))
			original := "first"
			switch condition {
			case "busy":
				f, err := os.Open(previous)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = f.Close() })
			case "modified":
				original = "edited by user"
				if err := os.WriteFile(previous, []byte(original), 0o600); err != nil {
					t.Fatal(err)
				}
			case "unrelated":
				other := filepath.Join(backupDir, "user.exe")
				if err := os.Rename(previous, other); err != nil {
					t.Fatal(err)
				}
				previous = other
			case "extra":
				if err := os.WriteFile(filepath.Join(backupDir, "notes.txt"), []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := install("third")
			want := "second"
			if condition == "rotate" {
				want = "third"
				if err != nil {
					t.Fatal(err)
				}
				entries, err := os.ReadDir(backupDir)
				if err != nil || len(entries) != 1 {
					t.Fatalf("retained %v backups: %v", entries, err)
				}
				previous = filepath.Join(backupDir, entries[0].Name())
				original = "second"
			} else if err == nil {
				t.Fatal("replaced the current binary despite an occupied backup")
			}
			if data, err := os.ReadFile(previous); err != nil || string(data) != original {
				t.Fatalf("previous=%q, want %q: %v", data, original, err)
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != want {
				t.Fatalf("current=%q, want %q: %v", data, want, err)
			}
		})
	}
}
