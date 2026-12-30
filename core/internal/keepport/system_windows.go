// FenOsa · 2026-12-30 · GPL-3.0

package keepport

import (
	"math/bits"
	"os"

	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/winiphlpapi"
)

const isPossible = true

// besideOthers: Windows lets one program have a port on all addresses and another one on a single address, without any option.
func besideOthers() control.Func { return nil }

// udpPorts are the ones that other programs have, and the ones that the core has itself.
func udpPorts() (others, own map[uint16]bool, err error) {
	if err = winiphlpapi.LoadExtendedTable(); err != nil {
		return nil, nil, err
	}
	v4, err := winiphlpapi.GetExtendedUdpTable()
	if err != nil {
		return nil, nil, err
	}
	v6, err := winiphlpapi.GetExtendedUdp6Table()
	if err != nil {
		return nil, nil, err
	}
	others, own = make(map[uint16]bool), make(map[uint16]bool)
	self := uint32(os.Getpid())
	add := func(port, pid uint32) {
		ports := others
		if pid == self {
			ports = own
		}
		ports[bits.ReverseBytes16(uint16(port))] = true // in the order of the network
	}
	for _, row := range v4 {
		add(row.DwLocalPort, row.DwOwningPid)
	}
	for _, row := range v6 {
		add(row.DwLocalPort, row.DwOwningPid)
	}
	return others, own, nil
}
