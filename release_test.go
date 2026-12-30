// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fixtureSigner = "0123456789ABCDEF0123456789ABCDEF01234567"

func TestReleaseStatus(t *testing.T) {
	const status = "[GNUPG:] NEWSIG\n[GNUPG:] KEY_CONSIDERED " + fixtureSigner + " 0\n[GNUPG:] SIG_ID fixture 2026-01-01 100\n" +
		"[GNUPG:] GOODSIG 89ABCDEF01234567 Synthetic\n[GNUPG:] VALIDSIG " + fixtureSigner + " 2026-01-01 100 300 4 0 1 8 00 " + fixtureSigner
	if !validReleaseStatus(status, fixtureSigner, 200) || !validReleaseStatus(strings.Replace(status, "100 300", "100 0", 1), fixtureSigner, 200) {
		t.Fatal("valid signature status rejected")
	}
	for _, bad := range []string{
		"", "untrusted", status + "\n" + status, status + "\n[GNUPG:] BADSIG bad", status + "\n[GNUPG:] REVKEYSIG bad",
		status + "\n[GNUPG:] EXPKEYSIG bad", status + "\n[GNUPG:] EXPSIG bad", status + "\n[GNUPG:] ERRSIG bad",
		strings.Replace(status, "VALIDSIG "+fixtureSigner, "VALIDSIG "+strings.Repeat("A", 40), 1),
		strings.Replace(status, "100 300", "100 200", 1), strings.Replace(status, "100 300", "201 0", 1),
		strings.Replace(status, "100 300", "xx 0", 1), strings.Replace(status, "100 300", "100 bad", 1),
		strings.Replace(status, " 8 00 ", " 2 00 ", 1), strings.Replace(status, " 8 00 ", " 8 01 ", 1),
		strings.Replace(status, "GOODSIG", "NEWSIG", 1), strings.Replace(status, "VALIDSIG", "NEWSIG", 1),
	} {
		if validReleaseStatus(bad, fixtureSigner, 200) {
			t.Fatal("invalid signature accepted")
		}
	}
	for _, bad := range []string{"", strings.ToLower(fixtureSigner), fixtureSigner[:16], strings.Repeat("Z", 40)} {
		if validReleaseStatus(status, bad, 200) {
			t.Fatal("invalid signer")
		}
	}
}

// No signing key, real release, or trust override is needed by these tests.
func TestReleaseRequiresIndependentApproval(t *testing.T) {
	exe, deb := []byte("fixture executable"), []byte("fixture archive")
	sums := releaseSums(exe, deb)
	approval := []byte(fmt.Sprintf("%s\n%x\nX200 recovery tested\n", fixtureSigner, sha256.Sum256(sums)))
	files := map[string][]byte{kitProgram: exe, kitDeb: deb, kitSums: sums, kitSignature: []byte("fixture signature"),
		kitRecovery: recoveryGuide, approvalFile: approval, publicKeys: []byte("fixture keyring")}
	for _, test := range []string{"ok", "refused", "foreign-program", "missing-approval", "extra-record", "wrong-pin", "wrong-release", "no-recovery",
		kitSignature, kitProgram, kitDeb, kitSums, kitRecovery, publicKeys, "wrong-deb", "wrong-guide", "extra-member"} {
		t.Run(test, func(t *testing.T) {
			verified := false
			read := func(name string, limit int64) ([]byte, error) {
				b, ok := files[name]
				if !ok || int64(len(b)) > limit {
					t.Fatal("unexpected release read", name)
				}
				if name == test || (test == "missing-approval" && name == approvalFile) {
					return nil, os.ErrNotExist
				}
				if name == approvalFile {
					switch test {
					case "extra-record":
						return append(slices.Clone(b), '\n'), nil
					case "wrong-pin":
						return bytes.Replace(b, []byte(fixtureSigner), []byte(strings.Repeat("A", 40)), 1), nil
					case "wrong-release":
						return bytes.Replace(b, []byte(fmt.Sprintf("%x", sha256.Sum256(sums))), []byte(strings.Repeat("0", 64)), 1), nil
					case "no-recovery":
						return bytes.TrimSuffix(b, []byte("X200 recovery tested\n")), nil
					}
				}
				if (test == "wrong-deb" && name == kitDeb) || (test == "wrong-guide" && name == kitRecovery) || (test == "extra-member" && name == kitSums) {
					return append(slices.Clone(b), 'x'), nil
				}
				return b, nil
			}
			verify := func(signer string) bool { verified = true; return signer == fixtureSigner && test != "refused" }
			running := exe
			if test == "foreign-program" {
				running = []byte("other executable")
			}
			digest, err := checkRelease(running, read, verify)
			if test == "ok" {
				if err != nil || !verified || digest != sha256.Sum256(deb) {
					t.Fatal("valid fixture", err)
				}
			} else if err == nil || digest != ([32]byte{}) {
				t.Fatal("accepted incomplete release")
			}
			if (test == "missing-approval" || test == "no-recovery" || test == "wrong-release") && verified {
				t.Fatal("ignored local approval")
			}
		})
	}
}

func TestX200ReleaseFiles(t *testing.T) {
	for _, test := range []string{"ok", "parent", "symlink", "parent-link", "hardlink", "writable", "owner", "large", "missing", "executable", "unclean"} {
		t.Run(test, func(t *testing.T) {
			root := t.TempDir()
			name := kitDeb
			path := filepath.Join(root, name)
			uid := uint32(os.Getuid())
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			check(os.MkdirAll(filepath.Dir(path), 0700))
			check(os.WriteFile(path, []byte("abc"), 0600))
			check(os.Chmod(path, 0644))
			switch test {
			case "parent":
				check(os.Chmod(filepath.Dir(path), 0777))
			case "symlink":
				check(os.Rename(path, path+".orig"))
				check(os.Symlink(path+".orig", path))
			case "parent-link":
				dir := filepath.Dir(path)
				check(os.Rename(dir, dir+".orig"))
				check(os.Symlink(dir+".orig", dir))
			case "hardlink":
				check(os.Link(path, path+".other"))
			case "writable":
				check(os.Chmod(path, 0666))
			case "owner":
				uid++
			case "large":
				check(os.WriteFile(path, []byte("abcd"), 0644))
			case "missing":
				check(os.Remove(path))
			case "executable":
				check(os.Chmod(path, 0755))
			case "unclean":
				name = kitDir + "/./trinity-workstation.deb"
			}
			got, err := releaseRead(root, name, uid, 3)
			if (err == nil) != (test == "ok") || (err == nil && string(got) != "abc") {
				t.Fatal(err)
			}
		})
	}
}

func TestUnsignedCandidate(t *testing.T) {
	if _, err := os.Stat("/usr/bin/dpkg-deb"); os.IsNotExist(err) {
		t.Skip("dpkg-deb unavailable")
	}
	root := t.TempDir()
	files := fixtureFiles(t)
	first, err := buildCandidate(root, files)
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildCandidate(root, files)
	if err != nil || second == first {
		t.Fatal("staging collision", err)
	}
	expected := []string{"RECOVERY.md", "SHA256SUMS", "trinity-workstation.deb", "workstation-installer"}
	entries, err := os.ReadDir(first)
	if err != nil || len(entries) != len(expected) {
		t.Fatal("unexpected candidate artifacts", err)
	}
	data := map[string][]byte{}
	for i, entry := range entries {
		name := entry.Name()
		if name != expected[i] || !entry.Type().IsRegular() {
			t.Fatal("unexpected entry", name)
		}
		a, err := os.ReadFile(filepath.Join(first, name))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(second, name))
		if err != nil || !bytes.Equal(a, b) {
			t.Fatal("candidate differs", name, err)
		}
		data[name] = a
	}
	deb := data["trinity-workstation.deb"]
	if !bytes.Equal(data["SHA256SUMS"], releaseSums(data["workstation-installer"], deb)) || !bytes.Equal(data["RECOVERY.md"], recoveryGuide) {
		t.Fatal("release contents differ")
	}
	if err := files.matchesRelease(sha256.Sum256(deb)); err != nil {
		t.Fatal(err)
	}
	if err := files.matchesRelease(sha256.Sum256([]byte("changed"))); err != errPackage {
		t.Fatal("package mismatch accepted")
	}
	if err := os.Symlink(first, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := buildCandidate(filepath.Join(root, "link"), files); err == nil {
		t.Fatal("symlink staging directory")
	}
}
