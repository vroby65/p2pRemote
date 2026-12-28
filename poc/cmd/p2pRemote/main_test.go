// SPDX-License-Identifier: AGPL-3.0
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoArgumentsOpensAdjacentDialog(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "p2pRemote")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	script := filepath.Join(dir, "p2premote-dialog.py")
	if err := os.WriteFile(script, []byte("import pathlib,sys\npathlib.Path(__file__).with_suffix('.called').write_text('\\n'.join(sys.argv[1:]))\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("bare command failed: %v: %s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "p2premote-dialog.called"))
	if err != nil || string(raw) != "--config-dir\n"+filepath.Join(dir, "p2pRemote") {
		t.Fatal("bare command did not dispatch the dialog with the user configuration")
	}
	if strings.Contains(string(raw), "start") {
		t.Fatal("dialog dispatch changed into a terminal host command")
	}
}

func TestServiceStartKeepsSettingsSeparateAndDoesNotLogShareLink(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "p2pRemote")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	config := filepath.Join(dir, "config")
	init := exec.Command(bin, "-config-dir", config, "init", "-signal", "https://signal.example")
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("init: %v: %s", err, out)
	}
	native := filepath.Join(dir, "p2premote-native")
	if err := os.WriteFile(native, []byte("#!/bin/sh\nprintf '%s\\n' \"$P2PREMOTE_CONFIG_DIR\" \"$TAILREMOTE_SETTINGS_PATH\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("P2PREMOTE_CONFIG_DIR", "/original/other-application")
	t.Setenv("TAILREMOTE_SETTINGS_PATH", "/original/tailremote/settings.json")
	out, err := exec.Command(bin, "-config-dir", config, "start").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	expected := config + "\n" + filepath.Join(config, "runtime", "settings.json") + "\n"
	if string(out) != expected {
		t.Fatal("service inherited other application paths or logged invitation credentials")
	}
}
