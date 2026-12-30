// FenOsa · 2026-12-30 · GPL-3.0

//go:build !darwin && !windows

package keepport

import (
	"errors"

	"github.com/sagernet/sing/common/control"
)

const isPossible = false

func besideOthers() control.Func { return nil }

func udpPorts() (others, own map[uint16]bool, err error) { return nil, nil, errors.ErrUnsupported }
