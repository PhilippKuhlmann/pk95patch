//go:build windows

package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Every user may create directories in C:\ProgramData. Whoever created PK95Patch there before the
// agent would stay its owner and could change the job scripts, which run as SYSTEM.

// dataDirSDDL: owner Administrators; only SYSTEM and Administrators have access, nothing inherited.
const dataDirSDDL = "O:BAG:BAD:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"

// trustedOwners: SYSTEM, Administrators, TrustedInstaller.
var trustedOwners = []string{"S-1-5-18", "S-1-5-32-544", "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"}

// EnsureDataDir creates the data directory for SYSTEM and administrators only. An existing
// directory (or link) of someone else is moved aside; only the configuration moves along. It
// returns where the old directory went ("" = not moved).
func EnsureDataDir() (moved string, err error) {
	sd, err := windows.SecurityDescriptorFromString(dataDirSDDL)
	if err != nil {
		return "", err
	}
	switch err := createDir(DataDir, sd); {
	case err == nil:
		return "", nil
	case !errors.Is(err, windows.ERROR_ALREADY_EXISTS):
		return "", fmt.Errorf("%s anlegen: %w", DataDir, err)
	}
	// the entries count too: a job script or agent.json created by a user earlier (or a link
	// placed there) would stay theirs under the new rights – then the whole directory moves aside
	if ownedByAdmins(DataDir) && entriesOwnedByAdmins(DataDir) {
		// replaces all entries, also explicit ones of other users
		dacl, _, err := sd.DACL()
		if err != nil {
			return "", err
		}
		if err := windows.SetNamedSecurityInfo(DataDir, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
			return "", fmt.Errorf("Rechte von %s setzen: %w", DataDir, err)
		}
		return "", nil
	}
	cfg, cfgErr := Load(ConfigPath)
	if cfgErr == nil && !ownedByTrusted(ConfigPath) { // written by someone else: not taken along
		cfgErr = errors.New("Konfiguration gehört keinem Administrator")
	}
	moved = fmt.Sprintf("%s.alt-%d", DataDir, time.Now().Unix())
	if err := os.Rename(DataDir, moved); err != nil {
		return "", fmt.Errorf("%s gehört keinem Administrator und lässt sich nicht verschieben: %w", DataDir, err)
	}
	if err := createDir(DataDir, sd); err != nil { // must be new: nobody may have been faster
		return moved, fmt.Errorf("%s anlegen: %w", DataDir, err)
	}
	if cfgErr == nil {
		return moved, Save(ConfigPath, cfg)
	}
	return moved, nil
}

func createDir(path string, sd *windows.SECURITY_DESCRIPTOR) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return windows.CreateDirectory(p, sa)
}

// entriesOwnedByAdmins: every file and directory below dir is a real one (no link, junction or
// other reparse point) owned by SYSTEM, the administrators or TrustedInstaller.
func entriesOwnedByAdmins(dir string) bool {
	ok := true
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			ok = false
			return filepath.SkipAll
		}
		if path == dir {
			return nil
		}
		if !ownedByTrusted(path) {
			ok = false
			return filepath.SkipAll
		}
		return nil
	})
	return ok
}

// ownedByTrusted: no reparse point, owner SYSTEM, the administrators or TrustedInstaller.
func ownedByTrusted(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attr, err := windows.GetFileAttributes(p)
	if err != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && slices.Contains(trustedOwners, owner.String())
}

// ownedByAdmins: a real directory (no link) whose owner is SYSTEM or the administrators.
func ownedByAdmins(path string) bool {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attr, err := windows.GetFileAttributes(p)
	if err != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || attr&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return false
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && slices.Contains(trustedOwners, owner.String())
}
