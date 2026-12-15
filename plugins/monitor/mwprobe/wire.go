package mwprobe

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

const maxFrameSize = 4 << 20

func readWireFrame(r io.Reader) ([]byte, error) {
	var size [4]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n == 0 || n > maxFrameSize {
		return nil, fmt.Errorf("协议帧长度超出范围")
	}
	data := make([]byte, n)
	_, err := io.ReadFull(r, data)
	return data, err
}

func writeWireFrame(w io.Writer, payload []byte) error {
	if len(payload) > maxFrameSize {
		return fmt.Errorf("协议帧过大")
	}
	frame := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	_, err := io.Copy(w, bytes.NewReader(append(frame, payload...)))
	return err
}
