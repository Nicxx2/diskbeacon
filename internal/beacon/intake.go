package beacon

import (
	"crypto/sha1" // BitTorrent v1 info identifier, never used for authentication.
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func digest(v ...any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

var badDescriptor = errors.New("Use a trusted v1 .torrent or uncompressed .nzb with valid names and sizes, up to 1 MiB.")

type submission struct {
	Kind, Name, Hash, Token, Client string
	Bytes                           uint64
	Body                            []byte
}

func safeName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 240 && utf8.ValidString(name) && !strings.ContainsAny(name, "/\\\x00\r\n\"") && strings.TrimSpace(name) == name
}
func parseSubmission(kind, name string, b []byte) (*submission, error) {
	if len(b) == 0 || len(b) > 1<<20 {
		return nil, badDescriptor
	}
	f := &submission{Kind: kind, Body: b, Token: digest(kind, b)}
	var e error
	switch kind {
	case "qb":
		if !strings.HasSuffix(name, ".torrent") {
			return nil, badDescriptor
		}
		f.Name, f.Hash, f.Bytes, e = torrentMeta(b)
	case "sab":
		if !strings.HasSuffix(name, ".nzb") {
			return nil, badDescriptor
		}
		f.Name = strings.TrimSuffix(name, ".nzb")
		f.Bytes, e = nzbMeta(b)
	default:
		return nil, badDescriptor
	}
	if e != nil || !safeName(f.Name) || f.Bytes == 0 {
		return nil, badDescriptor
	}
	return f, nil
}

// Parse only canonical bencode, preserving the original byte offsets for
// the info hash. Bound nesting and allocations independently of input size.
type bdecoder struct {
	raw    string
	off, n int
	info   string
}

func (b *bdecoder) number(end byte) (int64, bool) {
	start := b.off
	for b.off < len(b.raw) && b.raw[b.off] != end {
		b.off++
	}
	if b.off == len(b.raw) || b.off == start || b.off-start > 20 {
		return 0, false
	}
	s := b.raw[start:b.off]
	b.off++
	val, e := strconv.ParseInt(s, 10, 64)
	return val, e == nil && strconv.FormatInt(val, 10) == s
}
func (b *bdecoder) read(depth int) (any, bool) {
	b.n++
	if depth > 20 || b.n > 50000 || b.off >= len(b.raw) {
		return nil, false
	}
	typ := b.raw[b.off]
	b.off++
	switch typ {
	case 'i':
		return b.number('e')
	case 'd', 'l':
		var list []any
		d := map[string]any{}
		last := ""
		for b.off < len(b.raw) && b.raw[b.off] != 'e' {
			x, ok := b.read(depth + 1)
			if !ok {
				return nil, false
			}
			if typ == 'l' {
				list = append(list, x)
				continue
			}
			key, ok := x.(string)
			if !ok || key <= last {
				return nil, false
			}
			last = key
			pos := b.off
			val, ok := b.read(depth + 1)
			if !ok {
				return nil, false
			}
			if depth == 0 && key == "info" {
				b.info = b.raw[pos:b.off]
			}
			d[key] = val
		}
		if b.off >= len(b.raw) {
			return nil, false
		}
		b.off++
		if typ == 'l' {
			return list, true
		}
		return d, true
	default:
		b.off--
		n, ok := b.number(':')
		if !ok || n < 0 || n > int64(len(b.raw)-b.off) {
			return nil, false
		}
		b.off += int(n)
		return b.raw[b.off-int(n) : b.off], true
	}
}

func torrentMeta(raw []byte) (string, string, uint64, error) {
	fail := func() (string, string, uint64, error) { return "", "", 0, badDescriptor }
	b := bdecoder{raw: string(raw)}
	top, ok := b.read(0)
	if !ok || b.off != len(raw) {
		return fail()
	}
	d, _ := top.(map[string]any)
	info, _ := d["info"].(map[string]any)
	name, _ := info["name"].(string)
	pieces, _ := info["pieces"].(string)
	piece, _ := info["piece length"].(int64)
	if info["meta version"] != nil || info["file tree"] != nil || info["name.utf-8"] != nil || info["attr"] != nil || info["symlink path"] != nil || piece <= 0 || len(pieces) == 0 || len(pieces)%20 != 0 {
		return fail()
	}
	var total uint64
	if files, exists := info["files"]; exists {
		list, _ := files.([]any)
		if len(list) == 0 || info["length"] != nil {
			return fail()
		}
		for _, v := range list {
			file, _ := v.(map[string]any)
			path, _ := file["path"].([]any)
			size, ok := file["length"].(int64)
			if !ok || size < 0 || len(path) == 0 || file["attr"] != nil || file["path.utf-8"] != nil || file["symlink path"] != nil || math.MaxUint64-total < uint64(size) {
				return fail()
			}
			for _, part := range path {
				value, _ := part.(string)
				if !safeName(value) {
					return fail()
				}
			}
			total += uint64(size)
		}
	} else {
		size, _ := info["length"].(int64)
		if size <= 0 {
			return fail()
		}
		total = uint64(size)
	}
	if total == 0 || 1+(total-1)/uint64(piece) != uint64(len(pieces)/20) {
		return fail()
	}
	return name, fmt.Sprintf("%x", sha1.Sum([]byte(b.info))), total, nil
}

func nzbMeta(raw []byte) (uint64, error) {
	d := xml.NewDecoder(strings.NewReader(string(raw)))
	var sum uint64
	var stack []string
	root := false
	for {
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, badDescriptor
		}
		switch x := t.(type) {
		case xml.StartElement:
			if len(stack) > 12 || len(stack) == 0 && (root || x.Name.Local != "nzb") {
				return 0, badDescriptor
			}
			root = true
			stack = append(stack, x.Name.Local)
			if x.Name.Local == "segment" {
				if strings.Join(stack, "/") != "nzb/file/segments/segment" {
					return 0, badDescriptor
				}
				var n uint64
				for _, a := range x.Attr {
					if a.Name.Local == "bytes" {
						if n != 0 {
							return 0, badDescriptor
						}
						n, e = strconv.ParseUint(a.Value, 10, 64)
						if e != nil || n == 0 {
							return 0, badDescriptor
						}
					}
				}
				if n == 0 || n > math.MaxUint64/2-sum {
					return 0, badDescriptor
				}
				sum += n
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	// No repair or extraction on controlled intake. Reserve a second full
	// copy for the transition to the completion directory.
	return sum * 2, nil
}
