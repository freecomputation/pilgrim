// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The administrator provisions these separately. A kit cannot introduce
// a key, approve itself, or attest that this machine can be recovered.
const (
	kitDir         = "/opt/trinity/x200"
	kitProgram     = kitDir + "/workstation-installer"
	kitDeb         = kitDir + "/trinity-workstation.deb"
	kitSums        = kitDir + "/SHA256SUMS"
	kitSignature   = kitSums + ".sig"
	kitRecovery    = kitDir + "/RECOVERY.md"
	publicKeys     = "/etc/trinity/workstation-installer-release.gpg"
	approvalFile   = "/etc/trinity/x200.approved"
	maxReleaseFile = 32 << 20
)

//go:embed RECOVERY.md
var recoveryGuide []byte

var (
	errKit       = errors.New("approved X200 release files missing, unsafe or changed")
	errApproval  = errors.New("missing or invalid local release and recovery approval for this X200")
	errSignature = errors.New("cannot authenticate the X200 release with the approved signing key")
	errPackage   = errors.New("the signed package does not match this workstation-installer build")
)

func releaseSums(binary, deb []byte) []byte {
	return []byte(fmt.Sprintf("%x  workstation-installer\n%x  trinity-workstation.deb\n%x  RECOVERY.md\n",
		sha256.Sum256(binary), sha256.Sum256(deb), sha256.Sum256(recoveryGuide)))
}

// Build an unsigned candidate as a regular user. The local staging tree
// never supplies dpkg's input on hardware. Only the fixed approved kit can.
func buildCandidate(parent string, files payload) (string, error) {
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || len(files) == 0 || files[0].name != program {
		return "", errors.New("use an existing build directory and a complete workstation-installer build")
	}
	out, err := os.MkdirTemp(parent, "x200-")
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(out)
		}
	}()
	stage := filepath.Join(out, "work")
	if err := os.Mkdir(stage, 0700); err != nil {
		return "", err
	}
	path, err := files.build(stage)
	if err != nil {
		return "", err
	}
	deb, err := os.ReadFile(path)
	if err != nil || len(deb) == 0 || len(deb) > maxReleaseFile {
		return "", errPackage
	}
	if err := os.RemoveAll(stage); err != nil {
		return "", err
	}
	for _, f := range []installedFile{
		{"workstation-installer", 0755, files[0].data},
		{"trinity-workstation.deb", 0644, deb},
		{"RECOVERY.md", 0644, recoveryGuide},
		{"SHA256SUMS", 0644, releaseSums(files[0].data, deb)},
	} {
		name := filepath.Join(out, f.name)
		if err := os.WriteFile(name, f.data, f.mode); err != nil {
			return "", err
		}
		if err := os.Chmod(name, f.mode); err != nil {
			return "", err
		}
	}
	ok = true
	return out, nil
}

// Only regular files below system-owned, non-writable directories are
// eligible. Reject links and special files before opening anything.
func releaseRead(root, name string, owner uint32, limit int64) ([]byte, error) {
	if !filepath.IsAbs(name) || filepath.Clean(name) != name {
		return nil, errKit
	}
	for dir := filepath.Dir(name); dir != "/"; dir = filepath.Dir(dir) {
		st, err := os.Lstat(filepath.Join(root, dir))
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 || st.Sys().(*syscall.Stat_t).Uid != owner {
			return nil, errKit
		}
	}
	path := filepath.Join(root, name)
	st, err := os.Lstat(path)
	if err != nil || st.Size() < 1 || st.Size() > limit {
		return nil, errKit
	}
	perm := os.FileMode(0444)
	if name == kitProgram {
		perm = 0555
	}
	if st.Mode() != perm && st.Mode() != (perm|0200) {
		return nil, errKit
	}
	meta := st.Sys().(*syscall.Stat_t)
	if meta.Uid != owner || (owner == 0 && meta.Gid != 0) || meta.Nlink != 1 {
		return nil, errKit
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errKit
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(st, opened) || opened.Mode() != st.Mode() || opened.Size() != st.Size() {
		return nil, errKit
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != st.Size() {
		return nil, errKit
	}
	return data, nil
}

func validFingerprint(s string) bool {
	if (len(s) != 40 && len(s) != 64) || strings.ToUpper(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// One local authorization is bound to one exact release, including its
// recovery guide. workstation-installer only reads this record. It never creates it.
func approvedSigner(record, sums []byte) (string, error) {
	signer, _, ok := strings.Cut(string(record), "\n")
	if !ok || !validFingerprint(signer) || string(record) != fmt.Sprintf("%s\n%x\nX200 recovery tested\n", signer, sha256.Sum256(sums)) {
		return "", errApproval
	}
	return signer, nil
}

// Check the machine-readable status, not human diagnostics. Require one
// valid binary-document signature by the explicitly approved signing key.
func validReleaseStatus(status, signer string, now int64) bool {
	good, valid := 0, 0
	if !validFingerprint(signer) {
		return false
	}
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "[GNUPG:]" {
			return false
		}
		switch fields[1] {
		case "GOODSIG":
			good++
		case "VALIDSIG":
			if len(fields) < 11 || fields[2] != signer || fields[10] != "00" ||
				(fields[9] != "8" && fields[9] != "9" && fields[9] != "10") {
				return false
			}
			created, e := strconv.ParseInt(fields[4], 10, 64)
			expires, f := strconv.ParseInt(fields[5], 10, 64)
			if e != nil || f != nil || created <= 0 || created > now || (expires != 0 && expires <= now) {
				return false
			}
			valid++
		case "NEWSIG", "KEY_CONSIDERED", "SIG_ID", "SIGINFO", "POLICY_URL", "NOTATION_NAME", "NOTATION_DATA", "NOTATION_FLAGS":
		default:
			return false
		}
	}
	return good == 1 && valid == 1
}

func verifyReleaseSignature(signer string) bool {
	status, ok := query("/usr/bin/gpgv", "--homedir", "/etc/trinity", "--keyring", publicKeys,
		"--status-fd", "1", "--", kitSignature, kitSums)
	return ok && validReleaseStatus(status, signer, time.Now().Unix())
}

func checkRelease(binary []byte, read func(string, int64) ([]byte, error), verify func(string) bool) ([32]byte, error) {
	var empty [32]byte
	record, err := read(approvalFile, 256)
	if err != nil {
		return empty, errApproval
	}
	sums, err := read(kitSums, 1024)
	if err != nil {
		return empty, errKit
	}
	signer, err := approvedSigner(record, sums)
	if err != nil {
		return empty, err
	}
	if _, err := read(publicKeys, 1<<20); err != nil {
		return empty, errSignature
	}
	if _, err := read(kitSignature, 64<<10); err != nil || !verify(signer) {
		return empty, errSignature
	}
	exe, err := read(kitProgram, maxReleaseFile)
	if err != nil || !bytes.Equal(exe, binary) {
		return empty, errKit
	}
	guide, err := read(kitRecovery, 128<<10)
	if err != nil || !bytes.Equal(guide, recoveryGuide) {
		return empty, errKit
	}
	deb, err := read(kitDeb, maxReleaseFile)
	if err != nil || !bytes.Equal(sums, releaseSums(binary, deb)) {
		return empty, errKit
	}
	return sha256.Sum256(deb), nil
}

func x200Release(files payload) ([32]byte, error) {
	if len(files) == 0 || files[0].name != program {
		return [32]byte{}, errKit
	}
	return checkRelease(files[0].data, func(name string, limit int64) ([]byte, error) {
		return releaseRead("/", name, 0, limit)
	}, verifyReleaseSignature)
}

// Rebuild unprivileged before consent. Even a signed package must contain
// exactly the expected payload and no extra maintainer scripts.
func (files payload) matchesRelease(want [32]byte) error {
	dir, err := os.MkdirTemp("/tmp", "workstation-installer-")
	if err != nil {
		return errPackage
	}
	defer os.RemoveAll(dir)
	path, err := files.build(dir)
	if err != nil {
		return errPackage
	}
	data, err := os.ReadFile(path)
	if err != nil || sha256.Sum256(data) != want {
		return errPackage
	}
	return nil
}
