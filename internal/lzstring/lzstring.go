package lzstring

import (
	"errors"
	"unicode/utf16"
)

const keyStrBase64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/="

var base64Reverse = func() map[byte]int {
	m := make(map[byte]int, len(keyStrBase64))
	for i := 0; i < len(keyStrBase64); i++ {
		m[keyStrBase64[i]] = i
	}
	return m
}()

type bitReader struct {
	data     string
	val      int
	position int
	index    int
}

func (r *bitReader) next() int {
	v := 0
	if r.index < len(r.data) {
		v = base64Reverse[r.data[r.index]]
	}
	r.index++
	return v
}

func (r *bitReader) readBits(n int) int {
	bits := 0
	power := 1
	maxpower := 1 << n
	for power != maxpower {
		resb := r.val & r.position
		r.position >>= 1
		if r.position == 0 {
			r.position = 32
			r.val = r.next()
		}
		if resb > 0 {
			bits |= power
		}
		power <<= 1
	}
	return bits
}

// DecompressFromBase64 ports lz-string 1.5.0 decompressFromBase64.
func DecompressFromBase64(input string) (string, error) {
	if input == "" {
		return "", errors.New("empty input")
	}
	r := &bitReader{data: input, position: 32}
	r.val = r.next()
	length := len(input)

	dictionary := make([][]uint16, 0, 1024)
	for i := 0; i < 3; i++ {
		dictionary = append(dictionary, []uint16{uint16(i)})
	}

	next := r.readBits(2)
	var c []uint16
	switch next {
	case 0:
		c = []uint16{uint16(r.readBits(8))}
	case 1:
		c = []uint16{uint16(r.readBits(16))}
	case 2:
		return "", nil
	default:
		return "", errors.New("invalid stream")
	}
	dictionary = append(dictionary, c)
	w := c
	result := [][]uint16{c}

	enlargeIn := 4
	dictSize := 4
	numBits := 3

	for {
		if r.index > length {
			return "", errors.New("truncated stream")
		}
		code := r.readBits(numBits)
		switch code {
		case 0:
			dictionary = append(dictionary, []uint16{uint16(r.readBits(8))})
			code = dictSize
			dictSize++
			enlargeIn--
		case 1:
			dictionary = append(dictionary, []uint16{uint16(r.readBits(16))})
			code = dictSize
			dictSize++
			enlargeIn--
		case 2:
			return decodeUTF16(result), nil
		}

		if enlargeIn == 0 {
			enlargeIn = 1 << numBits
			numBits++
		}

		var entry []uint16
		if code < dictSize && code < len(dictionary) {
			entry = dictionary[code]
		} else if code == dictSize {
			entry = append(append([]uint16{}, w...), w[0])
		} else {
			return "", errors.New("invalid dictionary reference")
		}
		result = append(result, entry)

		newEntry := append(append([]uint16{}, w...), entry[0])
		dictionary = append(dictionary, newEntry)
		dictSize++
		enlargeIn--
		w = entry

		if enlargeIn == 0 {
			enlargeIn = 1 << numBits
			numBits++
		}
	}
}

func decodeUTF16(parts [][]uint16) string {
	var all []uint16
	for _, p := range parts {
		all = append(all, p...)
	}
	return string(utf16.Decode(all))
}
