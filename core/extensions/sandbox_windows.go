//go:build windows

// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package extensions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	procThreadAttributeSecurityCapabilities = 0x00020009
	seGroupEnabled                          = 0x00000004
	createNoWindow                          = 0x08000000
)

func restrictThenExec(extDir string, argv []string) error {
	if len(argv) == 0 || argv[0] == "" {
		return fmt.Errorf("extension binary required")
	}
	sid, err := appContainerSID(extDir)
	if err != nil {
		return err
	}
	defer windows.FreeSid(sid)
	// The only folder the container may read or write is the extension folder.
	// No parent directory, drive root, or profile folder is touched.
	if err := grantAppContainer(extDir, sid, windows.GENERIC_ALL, windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT); err != nil {
		return err
	}
	if contained(extDir, argv[0]) != nil {
		// Standalone: the program file sits beside the data folder. It gets
		// read and execute on that one file, nothing else.
		// A program under Program Files already allows app containers and
		// cannot be re-stamped by a normal user, so a failure here is left
		// for CreateProcess to report.
		_ = grantAppContainer(argv[0], sid, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_EXECUTE, windows.NO_INHERITANCE)
	}
	return createAppContainerProcess(sid, extDir, argv)
}

func appContainerName(extDir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(extDir))))
	return "dogego.ext." + hex.EncodeToString(sum[:8])
}

// SandboxProfileName is the Windows AppContainer name used for extDir.
func SandboxProfileName(extDir string) string {
	return appContainerName(extDir)
}

// RemoveSandboxProfile deletes the Windows AppContainer profile of extDir.
// Call it when the extension folder is removed.
func RemoveSandboxProfile(extDir string) error {
	name, err := windows.UTF16PtrFromString(appContainerName(extDir))
	if err != nil {
		return err
	}
	del := windows.NewLazySystemDLL("userenv.dll").NewProc("DeleteAppContainerProfile")
	hr, _, _ := del.Call(uintptr(unsafe.Pointer(name)))
	if int32(hr) < 0 {
		return fmt.Errorf("DeleteAppContainerProfile 0x%x", uint32(hr))
	}
	return nil
}

// containerEnv is the environment of the contained process. Windows refuses
// to start an AppContainer process when LOCALAPPDATA is absent, and then
// rewrites LOCALAPPDATA, TEMP and TMP to <LOCALAPPDATA>\Packages\<name>\AC.
// Pointing LOCALAPPDATA at the extension's own data\tmp keeps those folders
// inside the fence and keeps the host profile path out of the child.
func containerEnv(extDir string) ([]string, error) {
	dataDir := filepath.Clean(os.Getenv("DOGEGO_EXT_DATA_DIR"))
	if os.Getenv("DOGEGO_EXT_DATA_DIR") == "" || contained(extDir, dataDir) != nil {
		dataDir = filepath.Join(extDir, "data")
		if cwd, err := os.Getwd(); err == nil && contained(extDir, cwd) == nil {
			dataDir = cwd
		}
	}
	local := filepath.Join(dataDir, "tmp")
	if err := os.MkdirAll(filepath.Join(local, "Packages", appContainerName(extDir), "AC", "Temp"), 0o755); err != nil {
		return nil, err
	}
	var env []string
	for _, kv := range os.Environ() {
		key := kv
		if i := strings.IndexByte(kv, '='); i > 0 {
			key = kv[:i]
		}
		switch strings.ToUpper(key) {
		case "LOCALAPPDATA", "APPDATA", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "HOME":
			continue
		}
		env = append(env, kv)
	}
	return append(env, "LOCALAPPDATA="+local), nil
}

func appContainerSID(extDir string) (*windows.SID, error) {
	userenv := windows.NewLazySystemDLL("userenv.dll")
	create := userenv.NewProc("CreateAppContainerProfile")
	derive := userenv.NewProc("DeriveAppContainerSidFromAppContainerName")
	name, err := windows.UTF16PtrFromString(appContainerName(extDir))
	if err != nil {
		return nil, err
	}
	display, _ := windows.UTF16PtrFromString("DogeGo extension")
	desc, _ := windows.UTF16PtrFromString("DogeGo extension directory fence")
	var sid *windows.SID
	hr, _, _ := create.Call(
		uintptr(unsafe.Pointer(name)),
		uintptr(unsafe.Pointer(display)),
		uintptr(unsafe.Pointer(desc)),
		0, 0,
		uintptr(unsafe.Pointer(&sid)),
	)
	if int32(hr) < 0 {
		// 0x800700B7: profile already exists.
		if uint32(hr) != 0x800700B7 {
			return nil, fmt.Errorf("CreateAppContainerProfile 0x%x", uint32(hr))
		}
		hr, _, _ = derive.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&sid)))
		if int32(hr) < 0 || sid == nil {
			return nil, fmt.Errorf("DeriveAppContainerSid 0x%x", uint32(hr))
		}
	}
	if sid == nil {
		return nil, fmt.Errorf("app container sid missing")
	}
	return sid, nil
}

type sidAndAttributes struct {
	sid        *windows.SID
	attributes uint32
	_          uint32
}

type securityCapabilities struct {
	appContainerSid *windows.SID
	capabilities    *sidAndAttributes
	capabilityCount uint32
	reserved        uint32
}

// aclHasSID reports whether acl already carries an allow entry for sid.
func aclHasSID(acl *windows.ACL, sid *windows.SID) bool {
	if acl == nil || sid == nil {
		return false
	}
	for i := uint32(0); i < uint32(acl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if windows.GetAce(acl, i, &ace) != nil || ace == nil {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}
		if windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), sid) {
			return true
		}
	}
	return false
}

func grantAppContainer(path string, sid *windows.SID, access, inheritance uint32) error {
	var old *windows.ACL
	if sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION); err == nil && sd != nil {
		old, _, _ = sd.DACL()
	}
	// Already granted on an earlier start. Writing it again would make Windows
	// re-stamp every file under the folder, which is slow on a large index.
	if aclHasSID(old, sid) {
		return nil
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.ACCESS_MASK(access),
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       inheritance,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}, old)
	if err != nil {
		return fmt.Errorf("extension acl: %w", err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return fmt.Errorf("extension acl set: %w", err)
	}
	return nil
}

func createAppContainerProcess(container *windows.SID, extDir string, argv []string) error {
	inet, err := windows.StringToSid("S-1-15-3-1")
	if err != nil {
		return err
	}
	priv, err := windows.StringToSid("S-1-15-3-3")
	if err != nil {
		return err
	}
	caps := []sidAndAttributes{
		{sid: inet, attributes: seGroupEnabled},
		{sid: priv, attributes: seGroupEnabled},
	}
	sc := securityCapabilities{
		appContainerSid: container,
		capabilities:    &caps[0],
		capabilityCount: uint32(len(caps)),
	}
	// The contained process talks to DogeGo over the stdin/stdout pipes this
	// supervisor inherited. Only those three handles cross the fence.
	in, out, errH := inheritedStdHandles()
	attrCount := uint32(1)
	if in != 0 && out != 0 && errH != 0 {
		attrCount = 2
	}
	attr, err := windows.NewProcThreadAttributeList(attrCount)
	if err != nil {
		return err
	}
	defer attr.Delete()
	if err := attr.Update(procThreadAttributeSecurityCapabilities, unsafe.Pointer(&sc), unsafe.Sizeof(sc)); err != nil {
		return err
	}
	handles := []windows.Handle{in, out, errH}
	inherit := false
	if attrCount == 2 {
		if err := attr.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), uintptr(len(handles))*unsafe.Sizeof(handles[0])); err != nil {
			return err
		}
		inherit = true
	}

	app, err := windows.UTF16PtrFromString(argv[0])
	if err != nil {
		return err
	}
	cmd, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(argv))
	if err != nil {
		return err
	}
	cwdPath, _ := os.Getwd()
	cwd, err := windows.UTF16PtrFromString(cwdPath)
	if err != nil {
		return err
	}
	envList, err := containerEnv(extDir)
	if err != nil {
		return err
	}
	env, err := windowsEnvBlock(envList)
	if err != nil {
		return err
	}
	si := &windows.StartupInfoEx{
		StartupInfo: windows.StartupInfo{
			Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{})),
		},
		ProcThreadAttributeList: attr.List(),
	}
	if inherit {
		si.Flags = windows.STARTF_USESTDHANDLES
		si.StdInput = in
		si.StdOutput = out
		si.StdErr = errH
	}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(app, cmd, nil, nil, inherit, createNoWindow|windows.CREATE_UNICODE_ENVIRONMENT|windows.EXTENDED_STARTUPINFO_PRESENT, env, cwd, &si.StartupInfo, &pi)
	if err != nil {
		sidText := ""
		if container != nil {
			sidText = container.String()
		}
		return fmt.Errorf("CreateProcess app container: %w (sid %s)", err, sidText)
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	if job, jerr := windows.CreateJobObject(nil, nil); jerr == nil {
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		_, _ = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
		_ = windows.AssignProcessToJobObject(job, pi.Process)
		// Leave the job handle open. When this supervisor exits, the job
		// closes and Windows stops the extension process with it.
	}
	_, _ = windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	var code uint32
	_ = windows.GetExitCodeProcess(pi.Process, &code)
	os.Exit(int(code))
	return nil
}

func inheritedStdHandles() (in, out, errH windows.Handle) {
	in, _ = windows.GetStdHandle(windows.STD_INPUT_HANDLE)
	out, _ = windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	errH, _ = windows.GetStdHandle(windows.STD_ERROR_HANDLE)
	if in == 0 || out == 0 || errH == 0 || in == windows.InvalidHandle || out == windows.InvalidHandle || errH == windows.InvalidHandle {
		return 0, 0, 0
	}
	if windows.SetHandleInformation(in, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT) != nil ||
		windows.SetHandleInformation(out, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT) != nil ||
		windows.SetHandleInformation(errH, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT) != nil {
		return 0, 0, 0
	}
	return in, out, errH
}

func windowsEnvBlock(env []string) (*uint16, error) {
	var block []uint16
	for _, kv := range env {
		u, err := windows.UTF16FromString(kv)
		if err != nil {
			return nil, err
		}
		block = append(block, u...)
	}
	if len(block) == 0 {
		block = append(block, 0)
	}
	block = append(block, 0)
	return &block[0], nil
}
