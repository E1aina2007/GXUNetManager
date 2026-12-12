package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "校园网 配置", "config.json")
	s, err := Load(path)
	if err != nil || s != Default() {
		t.Fatalf("%+v %v", s, err)
	}
	for _, seconds := range []int{MinSeconds, 120, MaxSeconds} {
		s.CheckIntervalSeconds = seconds
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		got, err := Load(path)
		if err != nil || got != s || got.Interval() != time.Duration(seconds)*time.Second {
			t.Fatalf("%+v %v", got, err)
		}
	}
	invalid := s
	invalid.CheckIntervalSeconds = 0
	if !errors.Is(Save(path, invalid), ErrInvalid) {
		t.Fatal("invalid period accepted")
	}
	if old, _ := Load(path); old != s {
		t.Fatal("last good version lost")
	}
	if files, _ := os.ReadDir(filepath.Dir(path)); len(files) != 1 {
		t.Fatal("temporary file left behind")
	}
}

func TestInvalidDataNotReplaced(t *testing.T) {
	for _, bad := range []string{"{", "null", "{}", `{"version":1,"checkIntervalSeconds":4}`, `{"version":2,"checkIntervalSeconds":30}`, `{"version":1,"checkIntervalSeconds":30,"unexpected":"value"}`, `{"version":1,"checkIntervalSeconds":30}{}`} {
		p := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(p, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		settings, err := Load(p)
		if settings != Default() || !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: %v", bad, err)
		}
		value, _ := os.ReadFile(p)
		if string(value) != bad {
			t.Fatal("invalid file overwritten")
		}
	}
}
