package handlers

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"net/http"
	"strings"
)

// Only used for the fixed public pages in publicBrowse. Compress each public
// fragment once per cache entry. No visitor data enters the compression
// dictionary. The token is always written literally, with a fixed wire length.
type browseMarkup struct {
	parts      [][]byte
	compressed [][]byte
	size       int
}

func acceptsBrowseGzip(r *http.Request) bool {
	for _, value := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		if strings.EqualFold(strings.TrimSpace(value), "gzip") {
			return true
		}
	}
	return false
}

func newBrowseMarkup(parts [][]byte) *browseMarkup {
	m := &browseMarkup{parts: parts, size: fragmentSize(parts)}
	if len(parts) < 2 || m.size > 1<<20 || len(parts) > 512 {
		return m
	}
	// A single gzip member works with browsers that only decode one member.
	// RFC 1952 header, DEFLATE, no optional fields or timestamp.
	var compressor *flate.Writer
	for i, part := range parts {
		var b bytes.Buffer
		if i == 0 {
			b.Write([]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 255})
			compressor, _ = flate.NewWriter(&b, flate.BestSpeed)
		} else {
			compressor.Reset(&b)
		}
		_, _ = compressor.Write(part)
		if i == len(parts)-1 {
			_ = compressor.Close()
		} else {
			// Flush ends at a byte boundary. Reset the dictionary before the
			// next fragment so no distance can reference an inserted token.
			_ = compressor.Flush()
		}
		m.compressed = append(m.compressed, b.Bytes())
	}
	return m
}

func (m *browseMarkup) write(w http.ResponseWriter, r *http.Request, token []byte) {
	w.Header().Add("Vary", "Accept-Encoding")
	if len(m.compressed) == 0 || !acceptsBrowseGzip(r) || len(token) != 43 {
		_, _ = w.Write(bytes.Join(m.parts, token))
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	size := m.size + (len(m.parts)-1)*len(token)
	out := make([]byte, 0, fragmentSize(m.compressed)+(len(m.parts)-1)*(5+len(token))+8)
	var checksum uint32
	for i, part := range m.parts {
		if i > 0 {
			// RFC 1951 section 3.2.4, non-final stored block with LEN and NLEN.
			out = append(out, 0)
			out = binary.LittleEndian.AppendUint16(out, uint16(len(token)))
			out = binary.LittleEndian.AppendUint16(out, ^uint16(len(token)))
			out = append(out, token...)
			checksum = crc32.Update(checksum, crc32.IEEETable, token)
		}
		out = append(out, m.compressed[i]...)
		checksum = crc32.Update(checksum, crc32.IEEETable, part)
	}
	out = binary.LittleEndian.AppendUint32(out, checksum)
	out = binary.LittleEndian.AppendUint32(out, uint32(size))
	_, _ = w.Write(out)
}
