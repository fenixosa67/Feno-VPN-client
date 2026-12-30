// FenOsa · 2026-12-30 · GPL-3.0

// Package keepport lets direct UDP leave with the port that the program itself uses.
//
// Everything on the computer enters Tun, and what the rules send past the VPN leaves again through a socket of the core.
// With a port of its own that socket breaks direct connections between two computers: calls, games, Tailscale and torrents
// tell the other side their port, and it has to stay the one that they see. So the core takes the same port on the address of the
// real network interface. The program has it on all addresses, or on that of Tun, and the systems allow both side by side.
//
// Linux and Android do not allow it, so there everything stays as sing-box does it.
package keepport

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"syscall"

	"github.com/sagernet/sing-box/adapter"
	sbOutbound "github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/iponly"
	"github.com/sagernet/sing-box/common/listener"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// Register puts the outbound in the place of sing-box's own "direct".
func Register(registry *sbOutbound.Registry) *sbOutbound.Registry {
	if isPossible {
		sbOutbound.Register[option.DirectOutboundOptions](registry, C.TypeDirect, newOutbound)
	}
	return registry
}

type outbound struct {
	*direct.Outbound
	logger      log.ContextLogger
	network     adapter.NetworkManager
	connections adapter.ConnectionManager
}

func newOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.DirectOutboundOptions) (adapter.Outbound, error) {
	made, err := direct.NewOutbound(ctx, router, logger, tag, options)
	if err != nil {
		return nil, err
	}
	inner := made.(*direct.Outbound)
	network := service.FromContext[adapter.NetworkManager](ctx)
	connections := service.FromContext[adapter.ConnectionManager](ctx)
	// Whoever has given it an interface, an address or a port of its own means that one.
	if network == nil || connections == nil || !inner.IsEmpty() || !network.AutoDetectInterface() {
		return inner, nil
	}
	return &outbound{Outbound: inner, logger: logger, network: network, connections: connections}, nil
}

func (o *outbound) ListenSerialNetworkPacket(ctx context.Context, destination M.Socksaddr, addresses []netip.Addr, strategy *C.NetworkStrategy) (net.PacketConn, netip.Addr, error) {
	to := destination.Addr
	if len(addresses) > 0 {
		to = addresses[0]
	}
	if conn := o.listen(ctx, to.Unmap()); conn != nil {
		return iponly.NewPacketConn(o.logger, conn), to, nil
	}
	return o.Outbound.ListenSerialNetworkPacket(ctx, destination, addresses, strategy)
}

// listen returns nothing where the usual way has to do: the port may belong to somebody else on that address.
func (o *outbound) listen(ctx context.Context, to netip.Addr) net.PacketConn {
	from := adapter.ContextFrom(ctx)
	if from == nil || from.InboundType != C.TypeTun || from.Source.Port == 0 || !to.IsGlobalUnicast() {
		return nil
	}
	monitor := o.network.InterfaceMonitor()
	if monitor == nil {
		return nil
	}
	finder := o.network.InterfaceFinder()
	mine := monitor.MyInterfaces()
	if !isOfThisComputer(finder, mine, from.Source.Addr.Unmap(), to) {
		return nil
	}
	way, err := finder.ByAddr(to)
	if err != nil || slices.Contains(mine, way.Name) {
		way = monitor.DefaultInterface()
	}
	if way == nil {
		return nil
	}
	network := N.NetworkUDP + "4"
	if to.Is6() {
		network = N.NetworkUDP + "6"
	}
	throughWay := control.Append(control.UDPSocketBuffer(listener.UDPSocketBufferSize()), func(network, address string, conn syscall.RawConn) error {
		return control.BindToInterface0(finder, conn, network, address, way.Name, way.Index, false)
	})
	local, err := addressFor(ctx, network, to, throughWay)
	if err != nil || slices.Contains(mine, nameOf(finder, local)) {
		return nil
	}
	settings := net.ListenConfig{Control: control.Append(control.Append(throughWay, besideOthers()), control.EnableUDPFragment())}
	conn, err := settings.ListenPacket(ctx, network, netip.AddrPortFrom(local, from.Source.Port).String())
	if err != nil {
		o.logger.DebugContext(ctx, "the port ", from.Source.Port, " is taken, so another one is used: ", err)
		return nil
	}
	o.logger.InfoContext(ctx, "outbound packet connection with the port of the program, ", from.Source.Port)
	tracked := o.connections.TrackPacketConn(conn)
	kept.add(tracked, from.Source.Port)
	return tracked
}

// addressFor asks the system which address it would use: an interface may have many of them, above all with IPv6. Nothing is sent.
func addressFor(ctx context.Context, network string, to netip.Addr, control control.Func) (netip.Addr, error) {
	dialer := net.Dialer{Control: control}
	conn, err := dialer.DialContext(ctx, network, netip.AddrPortFrom(to, 9).String())
	if err != nil {
		return netip.Addr{}, err
	}
	defer conn.Close()
	return M.AddrFromNet(conn.LocalAddr()).Unmap().WithZone(""), nil
}

func nameOf(finder control.InterfaceFinder, address netip.Addr) string {
	if found, err := finder.ByAddr(address); err == nil {
		return found.Name
	}
	return ""
}

// isOfThisComputer: a phone behind a shared connection has ports of its own, which mean nothing here. What goes to Tun itself is no traffic for outside.
func isOfThisComputer(finder control.InterfaceFinder, mine []string, source, to netip.Addr) bool {
	found := false
	for _, name := range mine {
		tun, err := finder.ByName(name)
		if err != nil {
			continue
		}
		for _, prefix := range tun.Addresses {
			if prefix.Contains(to) {
				return false
			}
			found = found || prefix.Addr() == source
		}
	}
	return found
}
