//go:build windows

package engine

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

func coreWindowsRoot() string {
	root, err := windows.GetSystemWindowsDirectory()
	if err != nil || root == "" {
		return `C:\Windows`
	}
	return root
}

func windowsDefaultRoutes() []windowsRoute {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_UNSPEC, &table) != nil {
		return nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var routes []windowsRoute
	for _, row := range table.Rows() {
		if row.DestinationPrefix.PrefixLength != 0 || row.Loopback != 0 || row.ValidLifetime == 0 {
			continue
		}
		iface := windows.MibIpInterfaceRow{Family: row.DestinationPrefix.Prefix.Family, InterfaceLuid: row.InterfaceLuid}
		if windows.GetIpInterfaceEntry(&iface) != nil || iface.Connected == 0 || iface.DisableDefaultRoutes != 0 {
			continue
		}
		adapter, err := net.InterfaceByIndex(int(row.InterfaceIndex))
		if err != nil {
			continue
		}
		routes = append(routes, windowsRoute{name: adapter.Name, ipv6: iface.Family == windows.AF_INET6, routeMetric: row.Metric, interfaceMetric: iface.Metric})
	}
	return routes
}

func (osHost) windowsAdministrator() *bool {
	sid, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil
	}
	// A null token checks enabled membership on the effective token, excluding deny-only groups.
	member, err := windows.Token(0).IsMember(sid)
	if err != nil {
		return nil
	}
	return &member
}
