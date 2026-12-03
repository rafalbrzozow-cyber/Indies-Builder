package main

// Decryption of .mogg audio from the Rock Band 3 era (versions 11-17).
// Port of the algorithm from them3 ("themethod3") by DarkRTA, MIT licence.
//
// .mogg file format:
//
//	0        byte  version
//	4        u32   offset of the Ogg stream
//	16       u32   number of HMX header entries
//	20+8*n         nonce (16 bytes)
//
// Version 10 is plain. Versions 11-17 have the Ogg stream encrypted with
// AES-128 in counter mode (the key is derived from the key tables and the header).

import (
	"crypto/aes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

// rbmoggDecrypt decrypts the raw .mogg bytes and returns a file in the same
// layout (header + offset table + Ogg stream kept in place).
func rbmoggDecrypt(data []byte) ([]byte, error) {
	if len(data) < 1 {
		return nil, errors.New("the .mogg file is empty")
	}
	version := int(data[0])
	if version == 10 {
		out := make([]byte, len(data))
		copy(out, data)
		return out, nil
	}
	if len(data) < 20 {
		return nil, errors.New("the .mogg file is too short")
	}
	if version < 11 || version > 17 {
		return nil, fmt.Errorf("unsupported .mogg version (%d)", version)
	}

	oggOffset := int(binary.LittleEndian.Uint32(data[4:8]))
	if oggOffset < 0 || oggOffset+4 > len(data) {
		return nil, errors.New("bad .mogg header (audio offset)")
	}
	hmxSize := int(binary.LittleEndian.Uint32(data[16:20]))
	if hmxSize < 0 || hmxSize > (len(data)-20)/8 {
		return nil, errors.New("bad .mogg header (header size)")
	}
	nonceOff := 20 + hmxSize*8
	if nonceOff+16 > oggOffset || nonceOff+16 > len(data) {
		return nil, errors.New("bad .mogg header (missing nonce)")
	}
	nonce := data[nonceOff : nonceOff+16]

	var key [16]byte
	switch version {
	case 11:
		key = moggCTRKey0B
	case 12, 13:
		k, err := moggGenKey(moggHVKey0C[:], data, hmxSize, 12)
		if err != nil {
			return nil, err
		}
		key = k
	case 14:
		k, err := moggGenKey(moggHVKey0E[:], data, hmxSize, 14)
		if err != nil {
			return nil, err
		}
		key = k
	case 15:
		k, err := moggGenKey(moggHVKey0F[:], data, hmxSize, 15)
		if err != nil {
			return nil, err
		}
		key = k
	case 16:
		k, err := moggGenKey(moggHVKey10[:], data, hmxSize, 16)
		if err != nil {
			return nil, err
		}
		key = k
	case 17:
		k, err := moggGenKey(moggHVKey11[:], data, hmxSize, 17)
		if err != nil {
			return nil, err
		}
		key = k
	}

	out := make([]byte, len(data))
	copy(out, data)
	if err := moggDecryptRange(key[:], nonce, out, oggOffset); err != nil {
		return nil, err
	}

	// Some packs carry an HMXA stream where the Ogg should be; it has to be rebuilt.
	if string(out[oggOffset:oggOffset+4]) == "HMXA" {
		if err := moggHMXAToOgg(out, oggOffset, hmxSize); err != nil {
			return nil, err
		}
	}
	out[0] = 10
	if string(out[oggOffset:oggOffset+4]) != "OggS" {
		return nil, errors.New("could not decrypt the .mogg audio")
	}
	return out, nil
}

// moggGenKey derives the AES key from the file header. .con packs come from
// the Xbox 360; the PS3 variant differs only in that the key mask is stored
// in plain form, so we do not compute it.
func moggGenKey(hvKey []byte, data []byte, hmxSize, version int) ([16]byte, error) {
	var zero [16]byte
	masher := moggMasher()
	base := 20 + hmxSize*8 + 16
	maskOff := base + 32
	if maskOff+16 > len(data) || base+12 > len(data) {
		return zero, errors.New("bad .mogg header (key)")
	}

	var keyMask [16]byte
	block, err := aes.NewCipher(hvKey)
	if err != nil {
		return zero, err
	}
	block.Decrypt(keyMask[:], data[maskOff:maskOff+16])

	magicA := binary.LittleEndian.Uint32(data[base : base+4])
	magicB := binary.LittleEndian.Uint32(data[base+8 : base+12])

	var newHidden, keyIndexRead uint64
	if version == 17 {
		if base+64 > len(data) {
			return zero, errors.New("bad .mogg header (key in version 17)")
		}
		newHidden = binary.LittleEndian.Uint64(data[base+48 : base+56])
		keyIndexRead = binary.LittleEndian.Uint64(data[base+56 : base+64])
	} else {
		if base+56 > len(data) {
			return zero, errors.New("bad .mogg header (key index)")
		}
		keyIndexRead = binary.LittleEndian.Uint64(data[base+48 : base+56])
	}

	keyIndex := int(keyIndexRead%6) + 6 // +6: the second half of the table is for Xbox 360

	var hidden [32]byte
	switch version {
	case 12, 13, 14, 15, 16:
		hidden = moggHiddenKeys[keyIndex]
	case 17:
		switch newHidden {
		case 1:
			hidden = moggHiddenKeys171[keyIndex]
		case 4:
			hidden = moggHiddenKeys174[keyIndex]
		case 6:
			hidden = moggHiddenKeys176[keyIndex]
		case 8:
			hidden = moggHiddenKeys178[keyIndex]
		case 10:
			hidden = moggHiddenKeys1710[keyIndex]
		default:
			return zero, fmt.Errorf("unsupported .mogg key variant in version 17 (%d)", newHidden)
		}
	default:
		return zero, errors.New("unsupported .mogg version (key)")
	}

	revealed := moggRevealKey(hidden, masher)
	hexKey := moggHexStringToBytes(revealed)
	ground := moggGrindArray(magicA, magicB, hexKey, version)

	var key [16]byte
	for i := 0; i < 16; i++ {
		key[i] = ground[i] ^ keyMask[i]
	}
	return key, nil
}

func moggDecryptRange(key, nonce, out []byte, start int) error {
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	lo := binary.LittleEndian.Uint64(nonce[0:8])
	hi := binary.LittleEndian.Uint64(nonce[8:16])
	var ctr, mask [16]byte
	var n uint64
	for off := start; off < len(out); off += 16 {
		l := lo + n
		h := hi
		if l < lo {
			h++
		}
		binary.LittleEndian.PutUint64(ctr[0:8], l)
		binary.LittleEndian.PutUint64(ctr[8:16], h)
		block.Encrypt(mask[:], ctr[:])
		end := off + 16
		if end > len(out) {
			end = len(out)
		}
		for i := off; i < end; i++ {
			out[i] ^= mask[i-off]
		}
		n++
	}
	return nil
}

func moggLCG(x uint32) uint32 {
	return x*0x19660d + 0x3c6ef35f
}

func moggMasher() [32]byte {
	var masher [8]int32
	word := int32(0xeb)
	for i := range masher {
		m := int32(0)
		if i == 0 {
			m = 0xeb
		}
		if m != 0 {
			word = m
		}
		word = word*0x19660e + 0x3c6ef35f
		masher[i] = word
	}
	var out [32]byte
	for i, v := range masher {
		binary.LittleEndian.PutUint32(out[i*4:], uint32(v))
	}
	return out
}

func moggRevealKey(key, masher [32]byte) [32]byte {
	for i := 0; i < 14; i++ {
		moggSupershuffle(&key)
	}
	for i := 0; i < 32; i++ {
		key[i] ^= masher[i]
	}
	return key
}

func moggSupershuffle(key *[32]byte) {
	moggShuffle1(key)
	moggShuffle2(key)
	moggShuffle3(key)
	moggShuffle4(key)
	moggShuffle5(key)
	moggShuffle6(key)
}

func moggRoll(x int) int { return (x + 0x13) % 0x20 }

func moggShuffle1(key *[32]byte) {
	for i := 0; i < 8; i++ {
		off := moggRoll(i << 2)
		key[off], key[i*4+2] = key[i*4+2], key[off]
		off = moggRoll(i*4 + 3)
		key[off], key[i*4+1] = key[i*4+1], key[off]
	}
}

func moggShuffle2(key *[32]byte) {
	for i := 0; i < 8; i++ {
		key[(7-i)*4+1], key[i*4+2] = key[i*4+2], key[(7-i)*4+1]
		key[(7-i)*4], key[i*4+3] = key[i*4+3], key[(7-i)*4]
	}
}

func moggShuffle3(key *[32]byte) {
	for i := 0; i < 8; i++ {
		off := moggRoll((7-i)*4 + 1)
		key[off], key[i*4+2] = key[i*4+2], key[off]
		key[(7-i)*4], key[i*4+3] = key[i*4+3], key[(7-i)*4]
	}
}

func moggShuffle4(key *[32]byte) {
	for i := 0; i < 8; i++ {
		key[(7-i)*4+1], key[i*4+2] = key[i*4+2], key[(7-i)*4+1]
		off := moggRoll((7 - i) * 4)
		key[off], key[i*4+3] = key[i*4+3], key[off]
	}
}

func moggShuffle5(key *[32]byte) {
	for i := 0; i < 8; i++ {
		off := moggRoll(i*4 + 2)
		key[(7-i)*4+1], key[off] = key[off], key[(7-i)*4+1]
		key[(7-i)*4], key[i*4+3] = key[i*4+3], key[(7-i)*4]
	}
}

func moggShuffle6(key *[32]byte) {
	for i := 0; i < 8; i++ {
		key[(7-i)*4+1], key[i*4+2] = key[i*4+2], key[(7-i)*4+1]
		off := moggRoll(i*4 + 3)
		key[(7-i)*4], key[off] = key[off], key[(7-i)*4]
	}
}

func moggAsciiHex(h byte) byte {
	switch {
	case h >= 0x61 && h <= 0x66:
		return h - 87
	case h >= 0x41 && h <= 0x46:
		return h - 0x37
	default:
		return h - 0x30
	}
}

func moggHexStringToBytes(s [32]byte) [16]byte {
	var arr [16]byte
	for i := 0; i < 16; i++ {
		lo := int32(moggAsciiHex(s[i*2+1]))
		hi := int32(moggAsciiHex(s[i*2]))
		arr[i] = byte(lo + hi*16)
	}
	return arr
}

func moggGrindArray(magicA, magicB uint32, key [16]byte, version int) [16]byte {
	var array, array1 [64]byte
	num1 := magicA
	num2 := magicB
	var array2, array4 [256]byte

	for i := range array2 {
		array2[i] = byte(magicA) >> 3
		magicA = moggLCG(magicA)
	}

	if magicB == 0 {
		magicB = 0x303f
	}
	for i := 0; i < 0x20; i++ {
		var num uint32
		for {
			magicB = moggLCG(magicB)
			num = (magicB >> 2) & 0x1f
			if array[num] == 0 {
				break
			}
		}
		array1[i] = byte(num)
		array[num] = 1
	}

	array3 := array2
	magicA = num2
	for i := range array4 {
		array4[i] = (byte(magicA) >> 2) & 0x3f
		magicA = moggLCG(magicA)
	}

	if version > 13 {
		for i := 32; i < 64; i++ {
			var num uint32
			for {
				num1 = moggLCG(num1)
				num = (num1>>2)&0x1f + 0x20
				if array[num] == 0 {
					break
				}
			}
			array1[i] = byte(num)
			array[num] = 1
		}
		array3 = array4
	}

	for j := 0; j < 16; j++ {
		num3 := key[j]
		for k := 0; k < 16; k += 2 {
			num3 = moggOFunc(num3, key[k+1], array1[array3[key[k]]])
		}
		key[j] = num3
	}
	return key
}

func moggNot(x int32) int32 {
	if x == 0 {
		return 1
	}
	return 0
}

func moggRotr(x int32, n uint32) int32 {
	return int32(bits.RotateLeft8(byte(x), -int(n)))
}

func moggRotl(x int32, n uint32) int32 {
	return int32(bits.RotateLeft8(byte(x), int(n)))
}

func moggOFunc(a1, a2 byte, op byte) byte {
	x := int32(a1)
	y := int32(a2)
	var ret int32
	switch op {
	case 0:
		ret = y + moggRotr(x, uint32(moggNot(y)))
	case 1:
		ret = y + moggRotr(x, 3)
	case 2:
		ret = y + moggRotl(x, 1)
	case 3:
		ret = y ^ (x>>uint(y&7) | x<<uint((-y)&7))
	case 4:
		ret = y ^ moggRotl(x, 4)
	case 5:
		ret = y + (y ^ moggRotr(x, 3))
	case 6:
		ret = y + moggRotl(x, 2)
	case 7:
		ret = y + moggNot(x)
	case 8:
		ret = y ^ moggRotr(x, uint32(moggNot(y)))
	case 9:
		ret = y ^ (y + moggRotl(x, 3))
	case 10:
		ret = y + moggRotl(x, 3)
	case 11:
		ret = y + moggRotl(x, 4)
	case 12:
		ret = x ^ y
	case 13:
		ret = y ^ moggNot(x)
	case 14:
		ret = y ^ (y + moggRotr(x, 3))
	case 15:
		ret = y ^ moggRotl(x, 3)
	case 16:
		ret = y ^ moggRotl(x, 2)
	case 17:
		ret = y + (y ^ moggRotl(x, 3))
	case 18:
		ret = y + (x ^ y)
	case 19:
		ret = x + y
	case 20:
		ret = y ^ moggRotr(x, 3)
	case 21:
		ret = y ^ (x + y)
	case 22:
		ret = moggRotr(x, uint32(moggNot(y)))
	case 23:
		ret = y + moggRotr(x, 1)
	case 24:
		ret = x>>uint(y&7) | x<<uint((-y)&7)
	case 25:
		if x == 0 {
			if y == 0 {
				ret = 128
			} else {
				ret = 1
			}
		} else {
			ret = 0
		}
	case 26:
		ret = y + moggRotr(x, 2)
	case 27:
		ret = y ^ moggRotr(x, 1)
	case 28:
		ret = int32(moggOFunc(byte(^x), byte(y), 24))
	case 29:
		ret = y ^ moggRotr(x, 2)
	case 30:
		ret = y + (x>>uint(y&7) | x<<uint((-y)&7))
	case 31:
		ret = y ^ moggRotl(x, 1)
	case 32:
		ret = (((x << 8) | 170 | (x ^ 255)) >> 4) ^ y
	case 33:
		ret = (((x ^ 255) | (x << 8)) >> 3) ^ y
	case 34:
		ret = ((((x << 8) ^ 65280) | x) >> 2) ^ y
	case 35:
		ret = (((x ^ 92) | (x << 8)) >> 5) ^ y
	case 36:
		ret = (((x << 8) | 101 | (x ^ 60)) >> 2) ^ y
	case 37:
		ret = (((x ^ 54) | (x << 8)) >> 2) ^ y
	case 38:
		ret = (((x ^ 54) | (x << 8)) >> 4) ^ y
	case 39:
		ret = (((x ^ 92) | (x << 8) | 54) >> 1) ^ y
	case 40:
		ret = (((x ^ 255) | (x << 8)) >> 5) ^ y
	case 41:
		ret = (((^x << 8) | x) >> 6) ^ y
	case 42:
		ret = (((x ^ 92) | (x << 8)) >> 3) ^ y
	case 43:
		ret = (((x ^ 60) | 101 | (x << 8)) >> 5) ^ y
	case 44:
		ret = (((x ^ 54) | (x << 8)) >> 1) ^ y
	case 45:
		ret = (((x ^ 101) | (x << 8) | 60) >> 6) ^ y
	case 46:
		ret = (((x ^ 92) | (x << 8)) >> 2) ^ y
	case 47:
		ret = (((y ^ 170) | (y << 8) | 255) >> 3) ^ x
	case 48:
		ret = (((x ^ 99) | (x << 8) | 92) >> 6) ^ y
	case 49:
		ret = (((x ^ 92) | (x << 8) | 54) >> 7) ^ y
	case 50:
		ret = (((x ^ 92) | (x << 8)) >> 6) ^ y
	case 51:
		ret = ((((x << 8) ^ 65280) | x) >> 3) ^ y
	case 52:
		ret = (((x ^ 255) | (x << 8)) >> 6) ^ y
	case 53:
		ret = ((((x << 8) ^ 65280) | x) >> 5) ^ y
	case 54:
		ret = (((x ^ 60) | 101 | (x << 8)) >> 4) ^ y
	case 55:
		ret = (((x ^ 99) | (x << 8) | 92) >> 3) ^ y
	case 56:
		ret = (((x ^ 99) | (x << 8) | 92) >> 5) ^ y
	case 57:
		ret = (((x ^ 175) | (x << 8) | 250) >> 5) ^ y
	case 58:
		ret = (((x ^ 92) | (x << 8) | 54) >> 5) ^ y
	case 59:
		ret = (((x ^ 92) | (x << 8) | 54) >> 3) ^ y
	case 60:
		ret = (((x ^ 54) | (x << 8)) >> 3) ^ y
	case 61:
		ret = (((x ^ 99) | (x << 8) | 92) >> 4) ^ y
	case 62:
		ret = (((x ^ 255) | (x << 8) | 175) >> 6) ^ y
	case 63:
		ret = (((x ^ 255) | (x << 8)) >> 2) ^ y
	default:
		return 0
	}
	return byte(ret)
}

func moggHMXAToOgg(data []byte, start, entries int) error {
	base := 20 + entries*8 + 16
	if base+12 > len(data) || start+24 > len(data) {
		return errors.New("bad HMXA header")
	}
	magicA := binary.LittleEndian.Uint32(data[base : base+4])
	magicB := binary.LittleEndian.Uint32(data[base+8 : base+12])
	hashA := moggLCG(moggLCG(magicA ^ 0x5c5c5c5c))
	hashB := moggLCG(magicB ^ 0x36363636)

	copy(data[start:start+4], "OggS")
	va := binary.BigEndian.Uint32(data[start+12 : start+16])
	binary.BigEndian.PutUint32(data[start+12:start+16], va^hashA)
	vb := binary.BigEndian.Uint32(data[start+20 : start+24])
	binary.BigEndian.PutUint32(data[start+20:start+24], vb^hashB)
	return nil
}
