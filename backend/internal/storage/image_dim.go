package storage

import (
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"strings"
)

// ProbeImageDimensions 本地极速探测常见图片格式（PNG/JPEG/GIF/WebP）的宽高，耗时 <1ms，无需调用远程 media-worker。
func ProbeImageDimensions(absPath string) (width, height int, ok bool) {
	if strings.TrimSpace(absPath) == "" {
		return 0, 0, false
	}
	f, err := os.Open(absPath)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()

	if cfg, _, err := image.DecodeConfig(f); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}

	// 兼容 WebP（RIFF....WEBP + VP8 / VP8L / VP8X），仅读取前 32 字节即可解析宽高
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, 0, false
	}
	var hdr [32]byte
	n, err := io.ReadFull(f, hdr[:])
	if err != nil && n < 30 {
		return 0, 0, false
	}
	return parseWebPDimensions(hdr[:n])
}

func parseWebPDimensions(b []byte) (int, int, bool) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, false
	}
	chunk := string(b[12:16])
	switch chunk {
	case "VP8X":
		if len(b) < 30 {
			return 0, 0, false
		}
		w := 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
		h := 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
		return w, h, w > 0 && h > 0
	case "VP8L":
		if len(b) < 25 || b[20] != 0x2f {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w, h, w > 0 && h > 0
	case "VP8 ":
		if len(b) < 30 || b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, w > 0 && h > 0
	default:
		return 0, 0, false
	}
}
