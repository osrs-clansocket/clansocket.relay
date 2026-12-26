package rules

import (
	"net/netip"

	"relay/core/constants"
)

func Network(address string) string {
	return networkOf(address, constants.AddressBits, constants.NetworkBits)
}

func WideNetwork(address string) string {
	return networkOf(address, constants.WideAddressBits, constants.WideNetworkBits)
}

func networkOf(address string, bits, bitsOfSix int) string {
	parsed, err := addressOf(address)
	if err != nil {
		return address
	}
	parsed = parsed.Unmap().WithZone("")
	if parsed.Is6() {
		bits = bitsOfSix
	}
	if bits == parsed.BitLen() {
		return parsed.String()
	}
	prefix, err := parsed.Prefix(bits)
	if err != nil {
		return address
	}
	return prefix.String()
}

func addressOf(text string) (netip.Addr, error) {
	if prefix, err := netip.ParsePrefix(text); err == nil {
		return prefix.Addr(), nil
	}
	return netip.ParseAddr(text)
}
