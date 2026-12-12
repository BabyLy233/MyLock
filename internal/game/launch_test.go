package game

import (
	"os"
	"path/filepath"
	"testing"
)

// steamRoot makes a Steam installation holding the named launcher, which is
// what a launch is handed to. A root can be given both, as the branches that
// pick between them are read off one directory.
func steamRoot(t *testing.T, launchers ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range launchers {
		if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// A launch is the platform's own launcher, given the address and nothing else.
func TestLaunchCommandHandsTheAddressToThePlatformsLauncher(t *testing.T) {
	root := steamRoot(t, "steam.sh", "steam.exe")

	for _, tt := range []struct{ goos, want string }{
		{"windows", filepath.Join(root, "steam.exe")},
		{"linux", filepath.Join(root, "steam.sh")},
	} {
		program, args := launchCommand(tt.goos, root, steamRunURI)
		if program != tt.want {
			t.Errorf("on %s the launcher is %q, want %q", tt.goos, program, tt.want)
		}
		if len(args) != 1 || args[0] != steamRunURI {
			t.Errorf("on %s the launcher is given %q, want the address alone", tt.goos, args)
		}
	}
}

// A game directory picked by hand leaves no Steam installation to run, so the
// address goes to whatever the desktop registered for it.
func TestLaunchCommandWithoutASteamInstallation(t *testing.T) {
	for _, tt := range []struct{ goos, want string }{
		{"windows", "rundll32.exe"},
		{"linux", "xdg-open"},
	} {
		for _, root := range []string{"", steamRoot(t)} {
			program, args := launchCommand(tt.goos, root, steamRunURI)
			if program != tt.want {
				t.Errorf("on %s with Steam root %q the launcher is %q, want %q",
					tt.goos, root, program, tt.want)
			}
			if len(args) == 0 || args[len(args)-1] != steamRunURI {
				t.Errorf("on %s with Steam root %q the launcher is given %q, want the address",
					tt.goos, root, args)
			}
		}
	}
}

// The address is the one Steam starts Deadlock with, which is the whole of what
// the app asks for.
func TestTheAddressAsksSteamForDeadlock(t *testing.T) {
	if steamRunURI != "steam://run/"+DeadlockAppID+"//" {
		t.Errorf("the address is %q, want one naming Deadlock", steamRunURI)
	}
}
