//go:build !windows

package engine

func coreWindowsRoot() string {
	return `C:\Windows`
}

func windowsDefaultRoutes() []windowsRoute { return nil }

func (osHost) windowsAdministrator() *bool { return nil }
