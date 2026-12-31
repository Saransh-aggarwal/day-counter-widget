//go:build windows

package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	startupRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupValueName  = "DayCounterWidget"
)

// IsStartupEnabled reports whether the widget is registered to run on Windows sign-in.
func IsStartupEnabled() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, startupRunKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer k.Close()

	val, _, err := k.GetStringValue(startupValueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return val != "", nil
}

// SetStartupEnabled adds or removes the widget executable from HKCU\...\Run.
func SetStartupEnabled(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, startupRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	if !enabled {
		err := k.DeleteValue(startupValueName)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	quoted := `"` + exePath + `"`
	return k.SetStringValue(startupValueName, quoted)
}
