package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// ======================================================================================
// IDE DISCOVERY & LAUNCH
// ======================================================================================

var (
	ideInstallDirRe = regexp.MustCompile(`PLCnext Engineer (\d+(\.\d+)+)`)
	versionNumRe    = regexp.MustCompile(`(\d+(\.\d+)+)`)
)

// launchSteps are reported one by one (via the notify callback) while the
// launch is in progress, so the UI can render a step checklist.
var launchSteps = []string{
	"Resolving IDE version",
	"Checking running instances",
	"Starting PLCnext Engineer",
}

func FindInstalledIDEs() map[string]string {
	versions := make(map[string]string)
	entries, err := os.ReadDir(IDEBasePath)
	if err != nil {
		return versions
	}
	exeNames := []string{"PLCNENG64.exe", "PLCnextEngineer.exe"}
	for _, e := range entries {
		if e.IsDir() && ideInstallDirRe.MatchString(e.Name()) {
			matches := ideInstallDirRe.FindStringSubmatch(e.Name())
			ver := matches[1]
			for _, exe := range exeNames {
				fullExe := filepath.Join(IDEBasePath, e.Name(), exe)
				if _, err := os.Stat(fullExe); err == nil {
					versions[ver] = fullExe
					break
				}
			}
		}
	}
	return versions
}

func GetRunningIDE(targetVer string) (string, int32, bool) {
	procs, _ := process.Processes()
	for _, p := range procs {
		name, _ := p.Name()
		if strings.Contains(name, "PLCNENG64") || strings.Contains(name, "PLCnextEngineer") {
			exePath, _ := p.Exe()
			dir := filepath.Base(filepath.Dir(exePath))
			match := versionNumRe.FindString(dir)
			if match == targetVer {
				return exePath, p.Pid, true
			}
		}
	}
	return "", 0, false
}

type launchResultMsg struct {
	message   string
	err       error
	cancelled bool
}

// launchProject runs the whole launch sequence synchronously and reports each
// completed phase through notify (index into launchSteps) as it starts. When a
// conflicting IDE version is already running, ask decides whether to close it;
// returning false cancels the launch without killing anything.
func launchProject(proj ProjectInfo, notify func(step int), ask func(versions []string) bool) launchResultMsg {
	WriteLog("---------------------------------------------------------------")
	WriteLog("Starting launch sequence for: " + proj.Name)

	launchPath := proj.Path
	targetVer := proj.Version
	WriteLog("Project version detected: " + targetVer)

	absPath, err := filepath.Abs(launchPath)
	if err == nil {
		launchPath = absPath
	}

	notify(0)

	installed := FindInstalledIDEs()
	idePath, ok := installed[targetVer]

	if !ok {
		var keys []string
		for k := range installed {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if len(keys) > 0 {
			idePath = installed[keys[len(keys)-1]]
			WriteLog(fmt.Sprintf("Exact version %s not found. Using latest available: %s", targetVer, idePath))
		} else {
			return launchResultMsg{err: fmt.Errorf("no PLCnext Engineer installation found")}
		}
	} else {
		WriteLog(fmt.Sprintf("Found exact IDE match: %s", idePath))
	}

	// Calculate the intended version from the determined IDE path.
	// This handles cases where we fallback to a different version or proj.Version was "Unknown"
	targetDir := filepath.Base(filepath.Dir(idePath))
	intendedVersion := versionNumRe.FindString(targetDir)
	WriteLog("Intended IDE version to run: " + intendedVersion)

	notify(1)

	// Check ALL running processes to find conflicts
	var conflicts []*process.Process
	var conflictVersions []string
	procs, _ := process.Processes()
	for _, p := range procs {
		name, err := p.Name()
		if err != nil {
			continue
		}

		// If we find a running PLCnext Engineer process
		if strings.Contains(name, "PLCNENG64") || strings.Contains(name, "PLCnextEngineer") {
			exePath, err := p.Exe()
			if err != nil {
				continue
			}

			// Extract version of the running process
			runningDir := filepath.Base(filepath.Dir(exePath))
			runningVer := versionNumRe.FindString(runningDir)

			if runningVer != "" && runningVer != intendedVersion {
				conflicts = append(conflicts, p)
				if !slices.Contains(conflictVersions, runningVer) {
					conflictVersions = append(conflictVersions, runningVer)
				}
			} else if runningVer == intendedVersion {
				WriteLog(fmt.Sprintf("Same version v%s is already running. Proceeding to attach/open.", runningVer))
			}
		}
	}

	if len(conflicts) > 0 {
		slices.Sort(conflictVersions)
		WriteLog(fmt.Sprintf("CONFLICT: Found running IDE versions %v. Intended is v%s. Asking for confirmation...", conflictVersions, intendedVersion))
		if !ask(conflictVersions) {
			WriteLog("Launch cancelled by user.")
			return launchResultMsg{
				cancelled: true,
				message:   fmt.Sprintf("Launch cancelled: PLCnext Engineer %s is still running", strings.Join(conflictVersions, ", ")),
			}
		}

		for _, p := range conflicts {
			WriteLog(fmt.Sprintf("CONFLICT: Closing running IDE (PID: %d)...", p.Pid))
			if err := p.Kill(); err != nil {
				WriteLog(fmt.Sprintf("Warning: Failed to kill process %d: %v", p.Pid, err))
			}
		}
		// Wait briefly for the processes to actually exit to avoid file lock issues
		time.Sleep(2 * time.Second)
		WriteLog("Old processes closed.")
	}

	notify(2)

	WriteLog(fmt.Sprintf("Executing: %s \"%s\"", idePath, launchPath))
	cmd := exec.Command(idePath, launchPath)
	cmd.Dir = filepath.Dir(idePath)
	if err := cmd.Start(); err != nil {
		WriteLog(fmt.Sprintf("Launch error: %v", err))
		return launchResultMsg{err: err}
	}

	return launchResultMsg{message: fmt.Sprintf("IDE started: %s", filepath.Base(idePath))}
}
