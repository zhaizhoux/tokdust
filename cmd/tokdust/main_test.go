package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIDemoCheckIgnoreAndHTML(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// --demo text output
	if code := run([]string{"--demo"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run --demo exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Token dust:") {
		t.Fatalf("unexpected --demo output:\n%s", stdout.String())
	}

	// check --demo fails due to error-severity dust
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", "--demo"}, &stdout, &stderr); code != 1 {
		t.Fatalf("check --demo exited %d, want 1", code)
	}

	// check --demo with large budget and --format sarif passes if budget > total
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"check", "--demo", "--budget", "10m", "--format", "sarif"}, &stdout, &stderr); code != 0 {
		t.Fatalf("check --demo --budget 10m exited %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"version": "2.1.0"`) {
		t.Fatal("expected SARIF 2.1.0 output")
	}

	// HTML report output
	htmlPath := filepath.Join(t.TempDir(), "report.html")
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--demo", "--html", htmlPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("--demo --html exited %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(data), "<!DOCTYPE html>") {
		t.Fatalf("HTML report missing or invalid: %v", err)
	}

	// ignore --write on real temp dir
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte(`{"lockfileVersion":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"ignore", "--target", "cursor", "--write", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("ignore --write exited %d: %s", code, stderr.String())
	}
	igBytes, err := os.ReadFile(filepath.Join(dir, ".cursorignore"))
	if err != nil || !strings.Contains(string(igBytes), "package-lock.json") {
		t.Fatalf("expected .cursorignore to contain package-lock.json, got %q (%v)", string(igBytes), err)
	}

	// models & version commands
	stdout.Reset()
	if code := run([]string{"models"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "claude-sonnet") {
		t.Fatalf("models failed: code=%d out=%s", code, stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"version"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "tokdust v") {
		t.Fatalf("version failed: code=%d out=%s", code, stdout.String())
	}
}
