// FenOsa · 2026-12-30 · GPL-3.0

package keepport

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// describe shows what the system says about the sockets with this port.
func describe(port uint16) string {
	list, err := unix.SysctlRaw("net.inet.udp.pcblist_n")
	var text strings.Builder
	fmt.Fprintln(&text, "own pid", os.Getpid(), "length", len(list), err)
	is := false
	for at := int(binary.NativeEndian.Uint32(list)); at+8 <= len(list); {
		size, kind := int(binary.NativeEndian.Uint32(list[at:])), binary.NativeEndian.Uint32(list[at+4:])
		if size < 8 || at+size > len(list) {
			fmt.Fprintln(&text, "ends at", at, "size", size)
			break
		}
		if kind == kindPcb {
			is = binary.BigEndian.Uint16(list[at+portPlace:]) == port
		}
		if is {
			fmt.Fprintf(&text, "kind %#x size %d: % x\n", kind, size, list[at:at+min(size, 120)])
		}
		at += (size + 7) &^ 7
	}
	return text.String()
}
