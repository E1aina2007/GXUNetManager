package daemon

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	m := newMonitor(nil)
	m.loadSettings(path)
	if err := m.setInterval(15); err != nil {
		t.Fatal(err)
	}
	select {
	case <-m.changed:
	default:
		t.Fatal("timer not notified")
	}
	if err := m.setInterval(0); err == nil {
		t.Fatal("invalid period")
	}
	after := newMonitor(nil)
	after.loadSettings(path)
	if s := after.snapshot(); s.ConfigReadOnly || s.Settings.CheckIntervalSeconds != 15 || s.Settings != m.snapshot().Settings {
		t.Fatalf("%+v", s)
	}
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	after.loadSettings(path)
	if !after.snapshot().ConfigReadOnly || after.setInterval(20) == nil {
		t.Fatal("broken settings must not be overwritten")
	}
}
