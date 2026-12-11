package main

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// plistStrings returns the strings of the array under key in the top
// dictionary of a binary property list (bplist00, what CFPreferences
// writes); ok is false for anything else, malformed or missing.
func plistStrings(b []byte, key string) (strs []string, ok bool) {
	const trailerSize = 32
	if len(b) < len("bplist00")+trailerSize || !bytes.HasPrefix(b, []byte("bplist00")) {
		return nil, false
	}
	t := b[len(b)-trailerSize:]
	offSize, refSize := uint64(t[6]), uint64(t[7])
	n, top, table := binary.BigEndian.Uint64(t[8:]), binary.BigEndian.Uint64(t[16:]), binary.BigEndian.Uint64(t[24:])
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 ||
		n > uint64(len(b)) || top >= n || table > uint64(len(b)) || n*offSize > uint64(len(b))-table {
		return nil, false
	}
	p := plist{b: b, offsets: b[table : table+n*offSize], offSize: offSize, refSize: refSize}
	keys, values, ok := p.container(top, 0xD)
	if !ok {
		return nil, false
	}
	for i := range uint64(len(keys)) / refSize {
		if k, isStr := p.str(p.ref(keys, i)); !isStr || k != key {
			continue
		}
		items, _, ok := p.container(p.ref(values, i), 0xA)
		if !ok {
			return nil, false
		}
		strs = make([]string, 0, uint64(len(items))/refSize)
		for j := range uint64(len(items)) / refSize {
			s, isStr := p.str(p.ref(items, j))
			if !isStr {
				return nil, false
			}
			strs = append(strs, s)
		}
		return strs, true
	}
	return nil, false
}

// plist is a binary property list's bytes and the sizes its trailer
// gives.
type plist struct {
	b, offsets       []byte
	offSize, refSize uint64
}

// ref returns the i-th object reference in refs.
func (p *plist) ref(refs []byte, i uint64) uint64 {
	return uintN(refs[i*p.refSize : (i+1)*p.refSize])
}

// object returns object i's marker byte, its count and what follows them.
func (p *plist) object(i uint64) (marker byte, count uint64, rest []byte, ok bool) {
	if i >= uint64(len(p.offsets))/p.offSize {
		return 0, 0, nil, false
	}
	at := i * p.offSize
	off := uintN(p.offsets[at : at+p.offSize])
	if off >= uint64(len(p.b)) {
		return 0, 0, nil, false
	}
	marker, rest = p.b[off], p.b[off+1:]
	count = uint64(marker & 0xF)
	if count == 0xF {
		// The count is an integer object of 2^k bytes.
		if len(rest) == 0 || rest[0]>>4 != 0x1 || rest[0]&0xF > 3 {
			return 0, 0, nil, false
		}
		size := 1 << (rest[0] & 0xF)
		if len(rest) < 1+size {
			return 0, 0, nil, false
		}
		count, rest = uintN(rest[1:1+size]), rest[1+size:]
	}
	if count > uint64(len(p.b)) {
		return 0, 0, nil, false
	}
	return marker >> 4, count, rest, true
}

// container returns the references of object i, a dictionary's keys and
// values or an array's items, when its type is kind.
func (p *plist) container(i uint64, kind byte) (first, second []byte, ok bool) {
	marker, count, rest, ok := p.object(i)
	if !ok || marker != kind {
		return nil, nil, false
	}
	size := count * p.refSize
	if kind == 0xD {
		if size > uint64(len(rest))/2 {
			return nil, nil, false
		}
		return rest[:size], rest[size : 2*size], true
	}
	if size > uint64(len(rest)) {
		return nil, nil, false
	}
	return rest[:size], nil, true
}

// str returns object i when it is a string, ASCII or UTF-16.
func (p *plist) str(i uint64) (string, bool) {
	marker, count, rest, ok := p.object(i)
	switch {
	case !ok:
		return "", false
	case marker == 0x5 && count <= uint64(len(rest)):
		return string(rest[:count]), true
	case marker == 0x6 && count <= uint64(len(rest))/2:
		units := make([]uint16, count)
		for j := range units {
			units[j] = binary.BigEndian.Uint16(rest[2*j:])
		}
		return string(utf16.Decode(units)), true
	}
	return "", false
}

// uintN reads a big-endian unsigned integer of up to 8 bytes.
func uintN(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}
