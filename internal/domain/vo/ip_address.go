package vo

import (
	"errors"
	"net/netip"
	"strings"
)

var (
	ErrIPAddressInvalid = errors.New("ip address is invalid")
)

type IPAddress struct {
	value netip.Addr
}

func NewIPAddress(value string) (IPAddress, error) {
	value = strings.TrimSpace(value)

	addr, err := netip.ParseAddr(value)
	if err != nil || addr.Zone() != "" {
		return IPAddress{}, ErrIPAddressInvalid
	}

	return IPAddress{
		value: addr.Unmap(),
	}, nil
}

func (a IPAddress) String() string {
	return a.value.String()
}

func (a IPAddress) Equal(other IPAddress) bool {
	return a.value == other.value
}
