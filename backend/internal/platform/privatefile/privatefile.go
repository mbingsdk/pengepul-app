// Package privatefile protects new operator credential output before any secret is written.
package privatefile

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func Create(path string) (*os.File, error) {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, errors.New("output must be a new private file")
	}
	cleanup := func() { _ = f.Close(); _ = os.Remove(path) }
	if runtime.GOOS == "windows" {
		// Pass the path through an environment variable, never interpolated shell code.
		script := `$ErrorActionPreference='Stop'; $p=$env:LAME_CREDENTIAL_FILE; $sid=[System.Security.Principal.WindowsIdentity]::GetCurrent().User; $acl=Get-Acl -LiteralPath $p; $acl.SetAccessRuleProtection($true,$false); foreach($rule in @($acl.Access)) { $acl.RemoveAccessRuleAll($rule) }; $acl.SetOwner($sid); $acl.AddAccessRule([System.Security.AccessControl.FileSystemAccessRule]::new($sid,'FullControl','Allow')); Set-Acl -LiteralPath $p -AclObject $acl; $check=Get-Acl -LiteralPath $p; if(!$check.AreAccessRulesProtected -or $check.Access.Count -ne 1 -or $check.Access[0].IdentityReference.Translate([System.Security.Principal.SecurityIdentifier]).Value -ne $sid.Value) { throw 'Private ACL verification failed' }`
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
		cmd.Env = append(os.Environ(), "LAME_CREDENTIAL_FILE="+path)
		if e = cmd.Run(); e != nil {
			cleanup()
			return nil, errors.New("could not verify owner-only Windows credential ACL")
		}
	} else {
		info, err := f.Stat()
		if err != nil || info.Mode().Perm() != 0600 {
			cleanup()
			return nil, errors.New("private credential permissions required")
		}
	}
	return f, nil
}
