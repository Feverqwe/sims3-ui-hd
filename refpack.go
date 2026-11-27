package main

import "fmt"

func unpackUIResource(data []byte, size int) ([]byte, error) {
	if len(data) < 5 || data[0]&0x3e != 0x10 || data[1] != 0xfb {
		return nil, fmt.Errorf("invalid RefPack header")
	}
	width := 3
	if data[0]&0x80 != 0 {
		width = 4
	}
	cursor := 2 + width
	if data[0]&1 != 0 {
		cursor += width
	}
	if len(data) < cursor {
		return nil, fmt.Errorf("truncated RefPack header")
	}
	var declared int
	for _, digit := range data[2 : 2+width] {
		declared = declared<<8 | int(digit)
	}
	if declared != size {
		return nil, fmt.Errorf("RefPack size mismatch")
	}
	result := make([]byte, 0, size)
	for cursor < len(data) {
		code := int(data[cursor])
		cursor++
		var literal, length, distance int
		switch {
		case code < 0x80 && len(data)-cursor >= 1:
			literal = code & 3
			length = ((code & 28) >> 2) + 3
			distance = ((code & 96) << 3) + int(data[cursor]) + 1
			cursor++
		case code >= 0x80 && code < 0xc0 && len(data)-cursor >= 2:
			literal = int(data[cursor]) >> 6
			length = (code & 63) + 4
			distance = (int(data[cursor]&63) << 8) + int(data[cursor+1]) + 1
			cursor += 2
		case code >= 0xc0 && code < 0xe0 && len(data)-cursor >= 3:
			literal = code & 3
			length = ((code & 12) << 6) + int(data[cursor+2]) + 5
			distance = ((code & 16) << 12) + (int(data[cursor]) << 8) + int(data[cursor+1]) + 1
			cursor += 3
		case code >= 0xfc:
			literal = code & 3
		case code >= 0xe0:
			literal = (code&31)*4 + 4
		default:
			return nil, fmt.Errorf("truncated RefPack command")
		}
		if len(data)-cursor < literal || size-len(result) < literal+length || distance > len(result)+literal {
			return nil, fmt.Errorf("invalid RefPack command")
		}
		result = append(result, data[cursor:cursor+literal]...)
		cursor += literal
		for range length {
			result = append(result, result[len(result)-distance])
		}
		if code >= 0xfc && len(result) == size {
			return result, nil
		}
		if code >= 0xfc {
			break
		}
	}
	return nil, fmt.Errorf("incomplete RefPack stream")
}
