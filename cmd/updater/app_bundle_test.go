//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceAppBundle(t *testing.T) {
	source := filepath.Join(t.TempDir(), "Gopeed.app")
	target := filepath.Join(t.TempDir(), "Gopeed.app")
	writeBundleFixture(t, source, "new-font")
	writeBundleFixture(t, target, "old-font")

	if err := replaceAppBundle(source, target); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "Contents", "old-font")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale resource survived replacement: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "Contents", "new-font")); err != nil || string(data) != "new-font" {
		t.Fatalf("new resource missing: %q, %v", data, err)
	}
	link, err := os.Readlink(filepath.Join(target, "Contents", "Current"))
	if err != nil || link != "new-font" {
		t.Fatalf("bundle symlink was not preserved: %q, %v", link, err)
	}
}

func TestReplaceAppBundleCopyFailureKeepsExistingBundle(t *testing.T) {
	target := filepath.Join(t.TempDir(), "Gopeed.app")
	writeBundleFixture(t, target, "old-font")

	if err := replaceAppBundle(filepath.Join(t.TempDir(), "missing.app"), target); err == nil {
		t.Fatal("expected replacing from a missing source to fail")
	}
	if data, err := os.ReadFile(filepath.Join(target, "Contents", "old-font")); err != nil || string(data) != "old-font" {
		t.Fatalf("original bundle was not preserved: %q, %v", data, err)
	}
}

func TestReplaceAppBundleRestoresExistingBundleOnInstallFailure(t *testing.T) {
	source := filepath.Join(t.TempDir(), "Gopeed.app")
	target := filepath.Join(t.TempDir(), "Gopeed.app")
	writeBundleFixture(t, source, "new-font")
	writeBundleFixture(t, target, "old-font")

	// Report copy success without staging a bundle to exercise the install rename failure.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "cp"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	if err := replaceAppBundle(source, target); err == nil {
		t.Fatal("expected rename of missing staged bundle to fail")
	}
	if _, err := os.Stat(filepath.Join(target, "Contents", "old-font")); err != nil {
		t.Fatalf("original bundle was not restored: %v", err)
	}
}

func writeBundleFixture(t *testing.T, bundle, resource string) {
	t.Helper()
	dir := filepath.Join(bundle, "Contents")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, resource), []byte(resource), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(resource, filepath.Join(dir, "Current")); err != nil {
		t.Fatal(err)
	}
}
