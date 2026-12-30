/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package openapipipeline

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ArvinZJC/ctyun-cli/internal/regularfile"
	"github.com/ArvinZJC/ctyun-cli/internal/testenv"
)

// TestPromotionTracksFixtureCase checks the actual directory entry after a
// case-only rename, including on volumes where either spelling opens the file.
func TestPromotionTracksFixtureCase(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	catalog := loadCatalogFixture(t)
	target := filepath.Join(workspace.Root, "plugins", "ecs")
	writeCatalogAndGenerateDraft(t, workspace, "ecs", catalog)
	if err := workspace.PromoteDraft("ecs", target); err != nil {
		t.Fatal(err)
	}
	original := fixturePath(catalog.Operations[0])
	want := readFileBytes(t, filepath.Join(target, original))
	catalog.Operations[0].ID = "v4.ECS.instance.list"
	writeCatalogAndGenerateDraft(t, workspace, "ecs", catalog)
	renamed := fixturePath(catalog.Operations[0])
	for range 2 {
		if err := workspace.PromoteDraft("ecs", target); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(filepath.Join(target, "fixtures"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		if !slices.Contains(names, filepath.Base(renamed)) || slices.Contains(names, filepath.Base(original)) {
			t.Fatalf("expected %q to replace %q in %v", renamed, original, names)
		}
		if !bytes.Equal(readFileBytes(t, filepath.Join(target, renamed)), want) {
			t.Fatal("renaming the fixture changed its contents")
		}
	}
}

// TestPromotionTreeFailureRestoresRetiredFiles checks that an invalid draft
// root or a failed copy into a protected subdirectory leaves no files missing.
func TestPromotionTreeFailureRestoresRetiredFiles(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	accepted := filepath.Join(target, "old.json")
	draft := filepath.Join(source, "nested", "new.json")
	for _, path := range []string{accepted, draft} {
		if err := writeWorkspaceFile(path, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	blocked := filepath.Join(target, "nested")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	restrictPromotionDirectory(t, blocked, 0o500)
	p := promotion{backup: t.TempDir()}
	if err := p.syncJSONTree(draft, target); err == nil || len(p.changes) != 0 {
		t.Fatalf("file used as draft root: changes=%v, error=%v", p.changes, err)
	}
	err := p.syncJSONTree(source, target)
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("copy into protected directory: %v", err)
	}
	if _, statErr := os.Lstat(accepted); !os.IsNotExist(statErr) {
		t.Fatalf("old fixture was not moved aside before the failed copy: %v", statErr)
	}
	if result := p.finish(err); !errors.Is(result, err) || string(readFileBytes(t, accepted)) != "{}" {
		t.Fatalf("failed promotion did not restore the original fixture: %v", result)
	}
	if _, err := os.Stat(p.backup); !os.IsNotExist(err) {
		t.Fatalf("promotion backup after successful rollback: %v", err)
	}
}

// TestPromotionFailurePreservesAcceptedFiles exercises a late failure after
// replacing metadata, adding a fixture and retiring an obsolete directory.
func TestPromotionFailurePreservesAcceptedFiles(t *testing.T) {
	for _, failAt := range []string{"commands.json", "i18n", "baseline.json"} {
		t.Run(failAt, func(t *testing.T) {
			workspace := Workspace{Root: t.TempDir()}
			catalog := loadCatalogFixture(t)
			writeCatalogAndGenerateDraft(t, workspace, "ecs", catalog)
			target := filepath.Join(workspace.Root, "plugins", "ecs")
			if err := workspace.PromoteDraft("ecs", target); err != nil {
				t.Fatal(err)
			}
			manifest := filepath.Join(target, "plugin.json")
			previous := readFileBytes(t, manifest)
			stale := filepath.Join(target, "fixtures", "old", "accepted.json")
			if err := writeWorkspaceFile(stale, []byte("{}")); err != nil {
				t.Fatal(err)
			}
			added := filepath.Join(target, fixturePath(catalog.Operations[0]))
			if err := os.Remove(added); err != nil {
				t.Fatal(err)
			}
			catalog.Product.SourceRevision = "82"
			writeCatalogAndGenerateDraft(t, workspace, "ecs", catalog)
			collision := filepath.Join(target, failAt)
			if failAt == "baseline.json" {
				collision = workspace.ProductPath("ecs", failAt)
			}
			if err := os.Rename(collision, collision+".saved"); err != nil {
				t.Fatal(err)
			}
			if failAt == "i18n" {
				if err := os.WriteFile(collision, []byte("reserved"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(collision, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := workspace.PromoteDraft("ecs", target); err == nil {
				t.Fatal("promotion succeeded despite an unusable destination")
			}
			if !bytes.Equal(previous, readFileBytes(t, manifest)) {
				t.Error("failed promotion replaced the accepted manifest")
			}
			if _, err := os.Stat(added); !os.IsNotExist(err) {
				t.Errorf("new fixture left behind after failure: %v", err)
			}
			if string(readFileBytes(t, stale)) != "{}" {
				t.Error("lost the original fixture")
			}
			if err := os.Remove(collision); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(collision+".saved", collision); err != nil {
				t.Fatal(err)
			}
			if err := workspace.PromoteDraft("ecs", target); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if bytes.Equal(previous, readFileBytes(t, manifest)) {
				t.Fatal("retry did not install the new manifest")
			}
			if _, err := os.Stat(stale); !os.IsNotExist(err) {
				t.Fatalf("retry retained the obsolete fixture: %v", err)
			}
		})
	}
}

// restrictPromotionDirectory makes a temporary directory read-only (0500)
// or unreadable (0000) until the test finishes.
func restrictPromotionDirectory(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	restore, err := testenv.RestrictDirectory(path, mode)
	if err != nil {
		t.Fatalf("restrict promotion directory %q: %v", path, err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Errorf("restore promotion directory %q: %v", path, err)
		}
	})
}

// TestPromotionDirectoryFailures leaves an accepted bundle alone when the
// tool cannot prepare its parent, working directory or a nested directory.
func TestPromotionDirectoryFailures(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	parent := t.TempDir()
	restrictPromotionDirectory(t, parent, 0o500)
	for _, target := range []string{filepath.Join(parent, "plugins", "ecs"), filepath.Join(parent, "ecs")} {
		if err := workspace.PromoteDraft("ecs", target); !os.IsPermission(err) {
			t.Errorf("promotion into protected parent %q: %v", target, err)
		}
	}
	p := promotion{backup: t.TempDir()}
	if err := p.ensureDir(filepath.Join(parent, "nested")); !os.IsPermission(err) {
		t.Errorf("nested directory: %v", err)
	}
	source := workspace.ProductPath("ecs", "draft", "plugin.json")
	target := filepath.Join(t.TempDir(), "existing.json")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.backup = parent
	if err := p.copyJSONFileIfChanged(source, target); !os.IsPermission(err) || string(readFileBytes(t, target)) != "keep" {
		t.Errorf("failed backup changed the target or returned the wrong error: %v", err)
	}
}

// TestPromotionRetainsUnrestoredBackup checks the recovery path when another
// directory now occupies a displaced file's original name.
func TestPromotionRetainsUnrestoredBackup(t *testing.T) {
	p := promotion{backup: t.TempDir()}
	path := filepath.Join(t.TempDir(), "plugin.json")
	if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.save(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failed to promote")
	err := p.finish(failure)
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), p.backup) {
		t.Fatalf("missing cause or recovery directory: %v", err)
	}
	if string(readFileBytes(t, p.changes[0].backup)) != "previous" {
		t.Fatal("lost the recovery copy")
	}
}

// TestWorkspaceOutputFailures checks invalid paths and temporary file
// cleanup when a completed write cannot be renamed into place.
func TestWorkspaceOutputFailures(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	if err := os.WriteFile(filepath.Join(workspace.Root, "openapi-catalogs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := workspace.WriteCatalog(workspace.ProductPath("ecs", "source.json"), loadCatalogFixture(t)); err == nil {
		t.Fatal("accepted a file as a catalogue directory")
	}
	if err := writeWorkspaceFile(filepath.Join(t.TempDir(), "\x00"), nil); err == nil {
		t.Fatal("accepted a malformed filename")
	}
	parent := t.TempDir()
	dir := filepath.Join(parent, "blocked")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := replaceWorkspaceFile(dir, []byte("data"), 0o600); err == nil {
		t.Fatal("published a file over a directory")
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 || entries[0].Name() != "blocked" {
		t.Fatalf("failed write changed the directory: %v, %v", entries, err)
	}
}

// TestReviewRequiresDraftDirectory rejects a non-directory even if the
// source itself is intact.
func TestReviewRequiresDraftDirectory(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	if err := workspace.WriteCatalog(workspace.ProductPath("ecs", "source.json"), loadCatalogFixture(t)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workspace.ProductPath("ecs", "draft"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.ReviewDraft("ecs"); err == nil {
		t.Fatal("review accepted a regular file as the draft directory")
	}
}

// TestPromotionRespectsFilePermissions checks that replacing a name does
// not turn a protected plugin file into an editable or more public copy.
func TestPromotionRespectsFilePermissions(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	target := filepath.Join(workspace.Root, "plugins", "ecs")
	path := filepath.Join(target, "plugin.json")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("protected"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := workspace.PromoteDraft("ecs", target); err == nil || string(readFileBytes(t, path)) != "protected" {
		t.Error("replaced a read-only plugin file")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := workspace.PromoteDraft("ecs", target); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("private file permissions changed: %v, %v", info, err)
	}
}

// TestPromotionRejectsLinkedOutputs keeps managed writes inside the plugin
// and catalogue even when a file or directory points to other work.
func TestPromotionRejectsLinkedOutputs(t *testing.T) {
	for _, name := range []string{"plugin.json", "fixtures", "i18n", "baseline.json", "review.md", "plugin directory", "plugins", "openapi-catalogs", "product"} {
		t.Run(name, func(t *testing.T) {
			workspace := Workspace{Root: t.TempDir()}
			writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
			target := filepath.Join(workspace.Root, "plugins", "ecs")
			link := filepath.Join(target, name)
			switch name {
			case "baseline.json", "review.md":
				link = workspace.ProductPath("ecs", name)
			case "plugin directory":
				link = target
			case "plugins", "openapi-catalogs":
				link = filepath.Join(workspace.Root, name)
			case "product":
				link = workspace.ProductPath("ecs")
			}
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			external := t.TempDir()
			directory := name == "fixtures" || name == "i18n" || link == target || name == "plugins"
			catalogue := name == "openapi-catalogs" || name == "product"
			if catalogue {
				external = filepath.Join(external, "catalogue")
				if err := os.Rename(link, external); err != nil {
					t.Fatal(err)
				}
			} else if !directory {
				external = filepath.Join(external, "notes")
				if err := os.WriteFile(external, []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(external, link); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
			if err := workspace.PromoteDraft("ecs", target); err == nil {
				t.Error("promotion accepted a linked output")
			}
			if catalogue {
				if _, err := os.Stat(workspace.ProductPath("ecs", "review.md")); !os.IsNotExist(err) {
					t.Fatalf("review wrote through a linked directory: %v", err)
				}
			} else if directory {
				if entries, err := os.ReadDir(external); err != nil || len(entries) != 0 {
					t.Fatalf("wrote outside the workspace: %v, %v", entries, err)
				}
			} else if string(readFileBytes(t, external)) != "keep" {
				t.Fatal("overwrote unrelated work")
			}
		})
	}
}

// TestPromotionDisentanglesHardLinks preserves other names of existing files
// when promotion replaces the manifest and the accepted source snapshot.
func TestPromotionDisentanglesHardLinks(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	target := filepath.Join(workspace.Root, "plugins", "ecs")
	external := filepath.Join(workspace.Root, "notes")
	if err := os.WriteFile(external, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(target, "plugin.json"), workspace.ProductPath("ecs", "baseline.json")} {
		if err := os.Link(external, path); err != nil {
			t.Fatal(err)
		}
	}
	if err := workspace.PromoteDraft("ecs", target); err != nil {
		t.Fatal(err)
	}
	if string(readFileBytes(t, external)) != "keep" {
		t.Fatal("promotion overwrote unrelated work through a hard link")
	}
}

// TestDraftReviewRejectsUntrackedInputs protects both subtrees that promotion
// copies into a plugin archive. Review reports and old responses do not belong
// in the bundle, even if the referenced fixtures are valid.
func TestDraftReviewRejectsUntrackedInputs(t *testing.T) {
	for _, extra := range []string{"fixtures/changes.md", "fixtures/old.json", "i18n/review.md"} {
		t.Run(extra, func(t *testing.T) {
			workspace := Workspace{Root: t.TempDir()}
			writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
			path := workspace.ProductPath("ecs", "draft", extra)
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			report, err := workspace.ReviewDraft("ecs")
			if err != nil || report.Ready || !strings.Contains(report.Markdown(), extra) {
				t.Errorf("review did not identify %s: %+v, %v", extra, report, err)
			}
			target := filepath.Join(workspace.Root, "plugins", "ecs")
			if err := workspace.PromoteDraft("ecs", target); err == nil {
				t.Error("promoted an unreviewed draft file")
			}
			if _, err := os.Stat(filepath.Join(target, extra)); !os.IsNotExist(err) {
				t.Fatalf("unreviewed file reached the plugin: %v", err)
			}
		})
	}
}

// TestDraftReviewRejectsLinkedInputs keeps review and promotion consistent
// even when a link points to the original, otherwise valid draft data.
func TestDraftReviewRejectsLinkedInputs(t *testing.T) {
	for _, name := range []string{"plugin.json", "commands.json", "apis.json", "tables.json", "waiters.json", "fixtures", "i18n"} {
		t.Run(name, func(t *testing.T) {
			workspace := Workspace{Root: t.TempDir()}
			writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
			path := workspace.ProductPath("ecs", "draft", name)
			original := filepath.Join(workspace.Root, "original")
			if err := os.Rename(path, original); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(original, path); err != nil {
				t.Skipf("symbolic links unavailable: %v", err)
			}
			report, err := workspace.ReviewDraft("ecs")
			if err == nil && report.Ready {
				t.Errorf("review accepted a link at %s", name)
			}
			target := filepath.Join(workspace.Root, "plugins", "ecs")
			if err := workspace.PromoteDraft("ecs", target); err == nil {
				t.Errorf("promotion accepted a link at %s", name)
			}
		})
	}
}

// TestPromotionRejectsLinkedDraftFiles prevents a draft entry from turning
// unrelated files into ordinary files in a distributable plugin.
func TestPromotionRejectsLinkedDraftFiles(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	extra := workspace.ProductPath("ecs", "draft", "fixtures", "extra.json")
	if err := os.Symlink(workspace.ProductPath("ecs", "source.json"), extra); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	target := filepath.Join(workspace.Root, "plugins", "ecs")
	if err := workspace.PromoteDraft("ecs", target); err == nil {
		t.Error("accepted a link in the draft")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("left a partial plugin behind: %v", err)
	}
}

// TestCatalogueDiskInputsRequireRegularFiles distinguishes non-regular inputs from an
// empty or malformed JSON file without risking a blocking read in the suite.
func TestCatalogueDiskInputsRequireRegularFiles(t *testing.T) {
	workspace := Workspace{Root: t.TempDir()}
	writeCatalogAndGenerateDraft(t, workspace, "ecs", loadCatalogFixture(t))
	for _, path := range []string{
		workspace.ProductPath("ecs", "draft", "plugin.json"),
		filepath.Join(workspace.Root, "plugins", "ecs", "plugin.json"),
		workspace.ProductPath("ecs", "source.json"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if runtime.GOOS == "windows" {
			// A symlink to NUL resolves as a missing file on Windows.
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Symlink(os.DevNull, path); err != nil {
			t.Skipf("device links unavailable: %v", err)
		}
		var err error
		if path == workspace.ProductPath("ecs", "draft", "plugin.json") {
			_, err = workspace.ReviewDraft("ecs")
		} else {
			err = workspace.GenerateDraft("ecs")
		}
		if !errors.Is(err, regularfile.ErrNotRegular) {
			t.Errorf("%s: expected a file type error, got %v", path, err)
		}
	}
}
