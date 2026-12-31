package main

import (
	"fmt"
	"os"
	"os/exec"
)

const registerTaskScript = `$ErrorActionPreference='Stop'
$identity=[System.Security.Principal.WindowsIdentity]::GetCurrent()
$user=$identity.Name
$name='SwipeBoot-'+$identity.User.Value
$action=New-ScheduledTaskAction -Execute $env:SWIPE_BOOT_EXE -Argument 'restore'
$trigger=New-ScheduledTaskTrigger -AtLogOn -User $user
$principal=New-ScheduledTaskPrincipal -UserId $user -LogonType Interactive -RunLevel Limited
$settings=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable
Register-ScheduledTask -TaskName $name -Action $action -Trigger $trigger -Principal $principal -Settings $settings -Description 'Restore saved Swipe file servers at login' -Force | Out-Null
`
const unregisterTaskScript = `$ErrorActionPreference='Stop'
$name='SwipeBoot-'+[System.Security.Principal.WindowsIdentity]::GetCurrent().User.Value
if (Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue) {
 Unregister-ScheduledTask -TaskName $name -Confirm:$false
}
`

func runPowerShell(script, exe string) error {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "SWIPE_BOOT_EXE="+exe)
	if b, e := cmd.CombinedOutput(); e != nil {
		return fmt.Errorf("%v: %s", e, b)
	}
	return nil
}
func installBootHook(exe string) error { return runPowerShell(registerTaskScript, exe) }
func removeBootHook() error            { return runPowerShell(unregisterTaskScript, "") }
