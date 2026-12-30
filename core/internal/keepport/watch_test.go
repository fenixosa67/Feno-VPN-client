// FenOsa · 2026-12-30 · GPL-3.0

package keepport

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

const helperPort = "KEEPPORT_TEST_PORT"

// TestMain lets the program of the tests be another program, too: one that has a port until its input ends.
func TestMain(m *testing.M) {
	if text := os.Getenv(helperPort); text != "" {
		port, _ := strconv.Atoi(text)
		conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
		fmt.Println(err)
		_, _ = io.Copy(io.Discard, os.Stdin)
		if err == nil {
			_ = conn.Close()
		}
		fmt.Println("closed")
		time.Sleep(time.Minute) // the program itself may stay
		return
	}
	os.Exit(m.Run())
}

func listen(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

type fakeConn struct{ closed bool }

func (c *fakeConn) Close() error { c.closed = true; return nil }

func TestPortsOfClosedProgramsAreGivenBack(t *testing.T) {
	stays, goes, over := new(fakeConn), new(fakeConn), new(fakeConn)
	others, own, problem := map[uint16]bool{1: true, 3: true}, map[uint16]bool{1: true, 2: true}, error(nil)
	w := &watch{
		ports: func() (map[uint16]bool, map[uint16]bool, error) { return others, own, problem },
		conns: map[io.Closer]uint16{stays: 1, goes: 2, over: 3},
	}
	if !w.check() || !goes.closed || stays.closed || over.closed || len(w.conns) != 1 {
		t.Fatal("the port of a program that is gone was not given back, or another one was")
	}
	others = nil
	if w.check() || !stays.closed {
		t.Fatal("with nothing left the watch has to end")
	}
	left := new(fakeConn)
	w.conns[left], problem = 1, errors.New("nobody knows")
	if w.check() || left.closed {
		t.Fatal("without the list of the system nothing may be closed, nor kept for ever")
	}
}

func TestSystemNamesPortsOfOthers(t *testing.T) {
	if !isPossible {
		t.Skip("not on this system")
	}
	own := listen(t).LocalAddr().(*net.UDPAddr).Port
	others, mine, err := udpPorts()
	if err != nil {
		t.Fatal(err)
	}
	if others[uint16(own)] || !mine[uint16(own)] || len(others) == 0 {
		t.Fatalf("%d ports of others, the own one among them: %v, among the own ones: %v", len(others), others[uint16(own)], mine[uint16(own)])
	}
}

// The other program opens the port first, the core takes the same one beside it, and the program closes it again.
func TestPortOfAnotherProgramIsSeenUntilItIsClosed(t *testing.T) {
	if !isPossible {
		t.Skip("not on this system")
	}
	free := listen(t)
	port := free.LocalAddr().(*net.UDPAddr).Port
	_ = free.Close()

	other := exec.Command(os.Args[0])
	other.Env = append(os.Environ(), helperPort+"="+strconv.Itoa(port))
	in, _ := other.StdinPipe()
	out, _ := other.StdoutPipe()
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Process.Kill(); _ = other.Wait() }()
	answer := make([]byte, 200)
	if n, _ := out.Read(answer); string(answer[:n]) != "<nil>\n" {
		t.Fatalf("the other program did not get the port: %s", answer[:n])
	}

	settings := net.ListenConfig{Control: besideOthers()}
	beside, err := settings.ListenPacket(t.Context(), "udp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	defer beside.Close()
	if others, own, err := udpPorts(); err != nil || !others[uint16(port)] || !own[uint16(port)] {
		t.Fatalf("the port is not seen with both programs: %v", err)
	}
	_ = in.Close()
	_, _ = out.Read(answer)
	others, own, err := udpPorts()
	if err != nil || others[uint16(port)] || !own[uint16(port)] {
		t.Fatalf("the port still counts as taken: %v\n%s", err, describe(uint16(port)))
	}
}
