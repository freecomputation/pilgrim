// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ecne = "ID=trisquel\nVERSION_ID=\"12.0\"\nVERSION_CODENAME=ecne"

func TestPlatform(t *testing.T) {
	for _, tt := range []struct {
		release, arch, cpu, boot string
		accept                   bool
	}{
		{ecne, "amd64", "amd64", "root=/dev/vda rw", true},
		{ecne + "\nVARIANT_ID=trinity", "amd64", "amd64", "ro", true},
		{ecne, "i386", "amd64", "ro", false},
		{ecne, "amd64", "arm64", "ro", false},
		{ecne + "\nID=trisquel", "amd64", "amd64", "ro", false},
		{ecne + "\nVERSION_ID=13", "amd64", "amd64", "ro", false},
		{"ID=trisquel\nVERSION_ID=12.0", "amd64", "amd64", "ro", false},
		{strings.Replace(ecne, "ecne", "aramo", 1), "amd64", "amd64", "ro", false},
		{ecne, "amd64", "amd64", "", false},
		{ecne, "amd64", "amd64", "rw boot=casper quiet", false},
		{ecne, "amd64", "amd64", "rw boot=live", false},
		{ecne, "amd64", "amd64", "only-ubiquity", false},
	} {
		got := platform(tt.release, tt.arch, tt.cpu, tt.boot)
		if (got.level == okLevel) != tt.accept {
			t.Errorf("%+v gave %v", tt, got)
		}
	}
}

func fixture(t *testing.T, base string, files map[string]string) {
	t.Helper()
	for name, value := range files {
		p := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSupply(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		files map[string]string
		level string
	}{
		{nil, warn},
		{map[string]string{"mouse/type": "Battery", "mouse/scope": "Device", "mouse/capacity": "2"}, warn},
		{map[string]string{"BAT0/type": "Battery", "BAT0/present": "0"}, warn},
		{map[string]string{"BAT0/present": "1"}, hold},
		{map[string]string{"BAT0/capacity": "-1"}, hold},
		{map[string]string{"BAT0/capacity": "20"}, hold},
		{map[string]string{"BAT0/capacity": "21"}, warn},
		{map[string]string{"BAT1/type": "Battery", "BAT1/capacity": "1"}, hold},
		{map[string]string{"external/type": "Mains", "external/online": "1"}, okLevel},
	} {
		fixture(t, dir, tt.files)
		if got := power(dir); got.level != tt.level {
			t.Errorf("%v got %v", tt, got)
		}
	}
}

func TestCoolingUsesNearestReportedTrip(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, map[string]string{"thermal_zone0/temp": "62000", "thermal_zone0/trip_point_0_temp": "61000", "thermal_zone0/trip_point_0_type": "active"})
	if got := cooling(dir); got.level != warn {
		t.Fatal(got)
	}
	fixture(t, dir, map[string]string{"thermal_zone0/trip_point_0_type": "passive", "thermal_zone0/trip_point_0_temp": "90000"})
	if got := cooling(dir); got.level != okLevel {
		t.Fatal(got)
	}
	fixture(t, dir, map[string]string{"thermal_zone1/temp": "49000", "thermal_zone1/trip_point_2_type": "critical", "thermal_zone1/trip_point_2_temp": "54000"})
	if got := cooling(dir); got.level != warn {
		t.Fatal(got)
	}
	fixture(t, dir, map[string]string{"thermal_zone1/temp": "54000"})
	if got := cooling(dir); got.level != hold {
		t.Fatal(got)
	}
}

func TestMemoryUnitsAndLimits(t *testing.T) {
	for _, tt := range []struct{ input, level string }{
		{"", warn}, {"MemFree: 1 kB", warn}, {"MemAvailable: -1 kB", warn},
		{"MemAvailable: 1 GB", warn}, {"MemAvailable: 131071 kB", hold},
		{"MemAvailable: 131072 kB", warn}, {"MemAvailable: 524288 kB", okLevel},
	} {
		if got := memory(tt.input); got.level != tt.level {
			t.Errorf("%v got %v", tt, got)
		}
	}
	if (report{{warn, "", ""}, {note, "", ""}}).blocked() || !(report{{okLevel, "", ""}, {hold, "", ""}}).blocked() {
		t.Fatal("incorrect hold state")
	}
	if space(filepath.Join(t.TempDir(), "absent"), 1).level != hold {
		t.Fatal("missing path passes")
	}
}

func TestLUKSRequiresAllSlavesAndDoesNotExposeIdentifier(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, map[string]string{"slaves/a/dm/uuid": "CRYPT-LUKS2-private", "slaves/b/dm/uuid": "LVM-private"})
	if luks(dir, 0) {
		t.Fatal("partial coverage")
	}
	fixture(t, dir, map[string]string{"slaves/b/slaves/c/dm/uuid": "CRYPT-LUKS1-private"})
	if !luks(dir, 0) || luks(dir, 13) {
		t.Fatal("nested mapping or depth limit")
	}
}

func TestPackageInventory(t *testing.T) {
	var records strings.Builder
	add := func(name, status, arch string) {
		fmt.Fprintf(&records, "Package: %s\nStatus: %s\nArchitecture: %s\nDescription: synthetic\n Package: sudo\n\n", name, status, arch)
	}
	add("git", "install ok installed", "amd64")
	add("guix", "install ok half-configured", "amd64")
	add("sudo", "install ok installed", "i386")
	add("private-inventory", "install ok installed", "amd64")
	add("mate-panel", "hold ok installed", "all")
	got, err := packages(strings.NewReader(strings.TrimSpace(records.String())))
	if err != nil || len(got) != 2 || !got["git"] || !got["mate-panel"] {
		t.Fatal(got, err)
	}
	if a := missing(got, []string{"git", "sudo", "guix"}); strings.Join(a, " ") != "sudo guix" {
		t.Fatal(a)
	}
	if _, err = packages(strings.NewReader(strings.Repeat("x", 1<<17))); err == nil {
		t.Fatal("unbounded record")
	}
}

func TestBounds(t *testing.T) {
	dir := t.TempDir()
	fixture(t, dir, map[string]string{"long": strings.Repeat("p", 32768)})
	if readSmall(filepath.Join(dir, "long")) != "" {
		t.Fatal("unbounded file")
	}
	out := &limited{max: 8}
	// Use a reader without WriteTo so an accidental promoted ReadFrom
	// method cannot bypass the limit in os/exec.
	src := struct{ io.Reader }{bytes.NewReader(make([]byte, 80))}
	if _, err := io.Copy(out, src); err == nil || out.buf.Len() > 8 {
		t.Fatal("unbounded subprocess")
	}
}
