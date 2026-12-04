package gameconfig

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const original = "\ufeff<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n" +
	"<hardware_settings_config version='2'>\r\n" +
	"  <!-- <udp port='ignored'/> -->\r\n" +
	"  <audio><udp port='42'/></audio>\r\n" +
	"  <motion_platform enabled = 'false' device='старый &amp; новый'>\r\n" +
	"    <custom_udp enabled='true' port='9000'/>\r\n" +
	"    <udp extra=\"port='leave' &gt; 5\" enabled='false' ip='10.1.1.5' port = '20777' delay='2'/>\r\n" +
	"  </motion_platform>\r\n</hardware_settings_config>\r\n"

func TestConfigureSavesOriginalAndOnlyPatchesUDP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hardware_settings_config.xml")
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := configureFile(path, "20778")
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	want := strings.Replace(original, "enabled = 'false'", "enabled = 'true'", 1)
	want = strings.Replace(want, "enabled='false' ip='10.1.1.5' port = '20777' delay='2'", "enabled='true' ip='127.0.0.1' port = '20778' delay='1' extradata=\"3\"", 1)
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("config = %q, err=%v", got, err)
	}
	before, _ := os.Stat(path)
	changed, err = configureFile(path, "20778")
	after, _ := os.Stat(path)
	if err != nil || changed || !os.SameFile(before, after) {
		t.Fatal("second apply rewrote config", changed, err)
	}
	if changed, err = configureFile(path, "20901"); err != nil || !changed {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path + ".rallycrew.bak")
	if err != nil || string(backup) != original {
		t.Fatal("backup no longer contains original")
	}
}

func TestAmbiguousInvalidOrLockedConfigIsPreserved(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(original, "<custom_udp", "<udp", 1),
		strings.Replace(original, "</motion_platform>", "</motion_platform><motion_platform/>", 1),
		strings.Replace(original, "<udp extra=", "<udp port='broken' extra=", 1),
		original + "<second/>",
		strings.TrimSuffix(original, "</hardware_settings_config>\r\n"),
		"<audio><motion_platform><udp/></motion_platform></audio>",
	} {
		path := filepath.Join(t.TempDir(), "hardware_settings_config.xml")
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := configureFile(path, "20777"); err == nil {
			t.Fatal("invalid configuration accepted", bad)
		}
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, []byte(bad)) {
			t.Fatal("invalid config modified")
		}
		if _, err := os.Stat(path + ".rallycrew.bak"); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("unexpected backup", err)
		}
	}
	path := filepath.Join(t.TempDir(), "hardware_settings_config.xml")
	os.WriteFile(path, []byte(original), 0600)
	for _, port := range []string{"0", "65536", "1.5", "port"} {
		if _, err := configureFile(path, port); err == nil {
			t.Fatal("accepted port", port)
		}
	}
	p, _ := syscall.UTF16PtrFromString(path)
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := configureFile(path, "20777"); err == nil {
		t.Fatal("wrote locked file")
	}
	syscall.CloseHandle(h)
	got, _ := os.ReadFile(path)
	if string(got) != original {
		t.Fatal("locked file modified")
	}
}

func TestMissingConfigInRedirectedDocuments(t *testing.T) {
	docs := filepath.Join(t.TempDir(), "OneDrive", "Документы")
	file := configPath(docs)
	if file != filepath.Join(docs, "My Games", "DiRT Rally 2.0", "hardwaresettings", "hardware_settings_config.xml") {
		t.Fatal(file)
	}
	if _, err := configureFile(file, "20777"); err == nil || !strings.Contains(err.Error(), "запустите") {
		t.Fatalf("missing first launch guidance: %v", err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("game config was created without the game")
	}
}

func TestAddsMissingUDPWithoutChangingOtherDevices(t *testing.T) {
	const udp = "<udp enabled=\"true\" extradata=\"3\" ip=\"127.0.0.1\" port=\"30000\" delay=\"1\" />"
	for _, motion := range []struct{ before, after string }{
		{"<motion_platform/>", "<motion_platform>" + udp + "</motion_platform>"},
		{"<motion_platform><custom_udp enabled='true'/></motion_platform>", "<motion_platform><custom_udp enabled='true'/>" + udp + "</motion_platform>"},
	} {
		prefix, suffix := "<hardware_settings_config>", "</hardware_settings_config>"
		got, err := udpXML([]byte(prefix+motion.before+suffix), "30000")
		if err != nil || string(got) != prefix+motion.after+suffix {
			t.Fatalf("%v %s", err, got)
		}
		again, err := udpXML(got, "30000")
		if err != nil || !bytes.Equal(again, got) {
			t.Fatal("not idempotent", err)
		}
	}
}

func TestBackupFailureLeavesOriginalUntouched(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hardware_settings_config.xml")
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".rallycrew.bak", 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := configureFile(path, "20778"); err == nil {
		t.Fatal("continued without valid backup")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != original {
		t.Fatal("file changed before backup succeeded")
	}
}
