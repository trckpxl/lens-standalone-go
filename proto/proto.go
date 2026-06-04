package proto

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

type RawField struct {
	FieldNumber int
	WireType    int
	Varint      uint64
	Bytes       []byte
	Fixed32     uint32
	Fixed64     uint64
}

// Helper writer to build protobuf payload
type Buffer struct {
	buf bytes.Buffer
}

func NewBuffer() *Buffer {
	return &Buffer{}
}

func (b *Buffer) Bytes() []byte {
	return b.buf.Bytes()
}

func (b *Buffer) WriteVarint(val uint64) {
	var tmp [10]byte
	n := 0
	for val >= 0x80 {
		tmp[n] = byte(val | 0x80)
		val >>= 7
		n++
	}
	tmp[n] = byte(val)
	n++
	b.buf.Write(tmp[:n])
}

func (b *Buffer) WriteTag(fieldNum int, wireType int) {
	b.WriteVarint(uint64((fieldNum << 3) | wireType))
}

func (b *Buffer) WriteInt32Field(fieldNum int, val int32) {
	b.WriteTag(fieldNum, 0)
	b.WriteVarint(uint64(val))
}

func (b *Buffer) WriteUint64Field(fieldNum int, val uint64) {
	b.WriteTag(fieldNum, 0)
	b.WriteVarint(val)
}

func (b *Buffer) WriteBytesField(fieldNum int, data []byte) {
	b.WriteTag(fieldNum, 2)
	b.WriteVarint(uint64(len(data)))
	b.buf.Write(data)
}

func (b *Buffer) WriteStringField(fieldNum int, s string) {
	b.WriteBytesField(fieldNum, []byte(s))
}

func (b *Buffer) WriteMessageField(fieldNum int, msg *Buffer) {
	b.WriteBytesField(fieldNum, msg.Bytes())
}

// Parsing implementation
func readVarint(r *bytes.Reader) (uint64, error) {
	var val uint64
	var shift uint
	for {
		b, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		val |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			break
		}
		shift += 7
		if shift >= 64 {
			return 0, fmt.Errorf("varint overflow")
		}
	}
	return val, nil
}

func readBytes(r *bytes.Reader) ([]byte, error) {
	length, err := readVarint(r)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, length)
	n, err := r.Read(buf)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if uint64(n) < length {
		return nil, io.ErrUnexpectedEOF
	}
	return buf, nil
}

func ParseProto(data []byte) (map[int][]RawField, error) {
	fields := make(map[int][]RawField)
	r := bytes.NewReader(data)
	for r.Len() > 0 {
		tag, err := readVarint(r)
		if err != nil {
			return nil, err
		}
		fieldNum := int(tag >> 3)
		wireType := int(tag & 7)
		field := RawField{FieldNumber: fieldNum, WireType: wireType}
		switch wireType {
		case 0:
			val, err := readVarint(r)
			if err != nil {
				return nil, err
			}
			field.Varint = val
		case 1:
			var val uint64
			if err := binary.Read(r, binary.LittleEndian, &val); err != nil {
				return nil, err
			}
			field.Fixed64 = val
		case 2:
			val, err := readBytes(r)
			if err != nil {
				return nil, err
			}
			field.Bytes = val
		case 5:
			var val uint32
			if err := binary.Read(r, binary.LittleEndian, &val); err != nil {
				return nil, err
			}
			field.Fixed32 = val
		default:
			return nil, fmt.Errorf("unsupported wire type %d", wireType)
		}
		fields[fieldNum] = append(fields[fieldNum], field)
	}
	return fields, nil
}

func (f RawField) AsFloat32() float32 {
	return math.Float32frombits(f.Fixed32)
}
