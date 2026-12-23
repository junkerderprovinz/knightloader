package backup

import "strings"

// bech32 is data in BIP 173 Bech32 under hrp, in upper case as age writes
// secret keys, and without the length limit, since age keys exceed it. age
// keeps its own encoder internal and has no way to make a key from a seed.
func bech32(hrp string, data []byte) string {
	const charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	hrp = strings.ToLower(hrp)

	var values []byte
	acc, bits := uint32(0), 0
	for _, b := range data {
		acc, bits = acc<<8|uint32(b), bits+8
		for ; bits >= 5; bits -= 5 {
			values = append(values, byte(acc>>(bits-5))&31)
		}
	}
	if bits > 0 {
		values = append(values, byte(acc<<(5-bits))&31)
	}

	check := make([]byte, 0, 2*len(hrp)+1+len(values)+6)
	for i := range len(hrp) {
		check = append(check, hrp[i]>>5)
	}
	check = append(check, 0)
	for i := range len(hrp) {
		check = append(check, hrp[i]&31)
	}
	check = append(append(check, values...), 0, 0, 0, 0, 0, 0)
	mod := bech32Polymod(check) ^ 1
	for i := range 6 {
		values = append(values, byte(mod>>(5*(5-i)))&31)
	}

	var b strings.Builder
	b.WriteString(hrp)
	b.WriteByte('1')
	for _, v := range values {
		b.WriteByte(charset[v])
	}
	return strings.ToUpper(b.String())
}

func bech32Polymod(values []byte) uint32 {
	generator := [5]uint32{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := uint32(1)
	for _, v := range values {
		top := chk >> 25
		chk = (chk&0x1ffffff)<<5 ^ uint32(v)
		for i, g := range generator {
			if top>>i&1 == 1 {
				chk ^= g
			}
		}
	}
	return chk
}
