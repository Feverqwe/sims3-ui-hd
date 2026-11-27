package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func alignPE(value, alignment int) int {
	return (value + alignment - 1) &^ (alignment - 1)
}

func appendPESection(image, data []byte, name string, flags uint32) ([]byte, uint32, int, error) {
	order := binary.LittleEndian
	pe := int(order.Uint32(image[0x3c:]))
	count := int(order.Uint16(image[pe+6:]))
	optional := pe + 24
	sections := optional + int(order.Uint16(image[pe+20:]))
	header := sections + 40*count
	headersSize := int(order.Uint32(image[optional+60:]))
	if header+40 > headersSize || header+40 > len(image) || !bytes.Equal(image[header:header+40], make([]byte, 40)) {
		return nil, 0, 0, fmt.Errorf("no room for the %s section header", name)
	}
	sectionAlignment := int(order.Uint32(image[optional+32:]))
	fileAlignment := int(order.Uint32(image[optional+36:]))
	rva := int(order.Uint32(image[optional+56:]))
	if sectionAlignment == 0 || fileAlignment == 0 || rva%sectionAlignment != 0 {
		return nil, 0, 0, fmt.Errorf("invalid Steam PE section alignment")
	}
	offset := alignPE(len(image), fileAlignment)
	fileSize := alignPE(len(data), fileAlignment)
	image = append(image, make([]byte, offset+fileSize-len(image))...)
	copy(image[offset:], data)
	copy(image[header:], name)
	for i, field := range []int{len(data), rva, fileSize, offset} {
		order.PutUint32(image[header+8+i*4:], uint32(field))
	}
	order.PutUint32(image[header+36:], flags)
	order.PutUint16(image[pe+6:], uint16(count+1))
	sizeField := optional + 8
	if flags&0x20 != 0 {
		sizeField = optional + 4
	}
	order.PutUint32(image[sizeField:], order.Uint32(image[sizeField:])+uint32(fileSize))
	order.PutUint32(image[optional+56:], uint32(alignPE(rva+len(data), sectionAlignment)))
	return image, uint32(imageBase + rva), offset, nil
}
