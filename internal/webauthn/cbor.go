package webauthn

import (
	"encoding/binary"
	"errors"
)

var errCBOR = errors.New("invalid CBOR")

// decodeCBOR reads one value of the CBOR subset authenticators use (CTAP2 canonical form: no
// indefinite lengths) and returns the rest. Integers become int64, maps map[any]any; only
// integers and text are allowed as map keys.
func decodeCBOR(b []byte) (any, []byte, error) { return cborValue(b, 0) }

func cborValue(b []byte, depth int) (any, []byte, error) {
	if len(b) == 0 || depth > 8 {
		return nil, nil, errCBOR
	}
	major, info := b[0]>>5, b[0]&0x1f
	b = b[1:]
	if major == 7 { // false, true, null, undefined; floats are only skipped
		skip := map[byte]int{20: 0, 21: 0, 22: 0, 23: 0, 25: 2, 26: 4, 27: 8}
		n, ok := skip[info]
		if !ok || len(b) < n {
			return nil, nil, errCBOR
		}
		if info == 20 || info == 21 {
			return info == 21, b, nil
		}
		return nil, b[n:], nil
	}
	var n uint64
	switch {
	case info < 24:
		n = uint64(info)
	case info <= 27:
		size := 1 << (info - 24)
		if len(b) < size {
			return nil, nil, errCBOR
		}
		var buf [8]byte
		copy(buf[8-size:], b[:size])
		n, b = binary.BigEndian.Uint64(buf[:]), b[size:]
	default:
		return nil, nil, errCBOR
	}
	if n > 1<<62 {
		return nil, nil, errCBOR
	}
	switch major {
	case 0:
		return int64(n), b, nil
	case 1:
		return -1 - int64(n), b, nil
	case 2, 3:
		if n > uint64(len(b)) {
			return nil, nil, errCBOR
		}
		if major == 3 {
			return string(b[:n]), b[n:], nil
		}
		return b[:n], b[n:], nil
	case 4:
		if n > uint64(len(b)) { // every element takes at least one byte
			return nil, nil, errCBOR
		}
		list := []any{}
		for range n {
			v, rest, err := cborValue(b, depth+1)
			if err != nil {
				return nil, nil, err
			}
			list, b = append(list, v), rest
		}
		return list, b, nil
	case 5:
		if n > uint64(len(b)) {
			return nil, nil, errCBOR
		}
		m := map[any]any{}
		for range n {
			k, rest, err := cborValue(b, depth+1)
			if err != nil {
				return nil, nil, err
			}
			switch k.(type) {
			case int64, string:
			default:
				return nil, nil, errCBOR
			}
			if _, dup := m[k]; dup {
				return nil, nil, errCBOR
			}
			v, rest, err := cborValue(rest, depth+1)
			if err != nil {
				return nil, nil, err
			}
			m[k], b = v, rest
		}
		return m, b, nil
	}
	return nil, nil, errCBOR // tags
}
