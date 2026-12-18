// 开发机生成差分，内网只执行还原。补丁只含偏移、长度和字节差。
package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "用法: delta make|apply 旧文件 新文件或补丁 输出文件")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(mode, base, input, output string) error {
	old, err := os.ReadFile(base)
	if err != nil {
		return err
	}
	src, err := os.Open(input)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(dst, 256<<10)
	switch mode {
	case "make":
		var next []byte
		next, err = io.ReadAll(src)
		if err == nil {
			err = encode(old, next, w)
		}
	case "apply":
		err = decode(old, bufio.NewReaderSize(src, 256<<10), w)
	default:
		err = errors.New("无效的操作")
	}
	if err == nil {
		err = w.Flush()
	}
	if e := dst.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(output)
	}
	return err
}

const limit = 1 << 30

func decode(old []byte, r io.Reader, w io.Writer) error {
	var head [8]byte
	buf := make([]byte, 128<<10)
	written := 0
	for {
		_, err := io.ReadFull(r, head[:])
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		start, n := int(binary.LittleEndian.Uint32(head[:4])), int(binary.LittleEndian.Uint32(head[4:]))
		if n <= 0 || n > limit-written || start > len(old) {
			return errors.New("补丁数据无效")
		}
		written += n
		for n > 0 {
			b := buf[:min(n, len(buf))]
			if _, err := io.ReadFull(r, b); err != nil {
				return err
			}
			for i := 0; i < len(b) && start+i < len(old); i++ {
				b[i] += old[start+i]
			}
			if _, err := w.Write(b); err != nil {
				return err
			}
			n -= len(b)
			start += len(b)
		}
	}
}

// Go 链接时函数和表会整体移动。用连续匹配片段重新对齐，地址变化以字节差保存，外层统一压缩。
func encode(old, next []byte, w io.Writer) error {
	if len(old) > limit || len(next) > limit {
		return errors.New("单文件上限为 1 GiB")
	}
	index := make([]uint32, min(1<<24, len(old)/4+1))
	hash := func(b []byte) uint64 {
		return (binary.LittleEndian.Uint64(b) * 0x9e3779b97f4a7c15 >> 32) * uint64(len(index)) >> 32
	}
	for i := 0; i+16 <= len(old); i += 8 {
		index[hash(old[i:])] = uint32(i + 1)
	}
	start, base := 0, 0
	flush := func(end int) error {
		if end == start {
			return nil
		}
		var head [8]byte
		binary.LittleEndian.PutUint32(head[:4], uint32(base))
		binary.LittleEndian.PutUint32(head[4:], uint32(end-start))
		if _, err := w.Write(head[:]); err != nil {
			return err
		}
		for i := start; i < end && base+i-start < len(old); i++ {
			next[i] -= old[base+i-start]
		}
		_, err := w.Write(next[start:end])
		return err
	}
	for i := 0; i+16 <= len(next); {
		j := base + i - start
		if j+16 <= len(old) && bytes.Equal(next[i:i+16], old[j:j+16]) {
			i += 16
			continue
		}
		k := int(index[hash(next[i:])]) - 1
		if k < 0 || k == j || !bytes.Equal(next[i:i+16], old[k:k+16]) {
			i++
			continue
		}
		// 避免短重复序列使相邻的已对齐区域反复切换。
		if j+48 <= len(old) && i+48 <= len(next) && bytes.Equal(next[i+32:i+48], old[j+32:j+48]) {
			i++
			continue
		}
		a, b := i, k
		for a > start && b > 0 && next[a-1] == old[b-1] {
			a--
			b--
		}
		if err := flush(a); err != nil {
			return err
		}
		start, base = a, b
		i += 16
	}
	return flush(len(next))
}
