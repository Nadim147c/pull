package aria2

import (
	"encoding/binary"
	"errors"
	"time"

	"pull/internal/unit"
)

var le = binary.LittleEndian

var errMalformed = errors.New("aria2: malformed data from wrapper")

func appendUint32Len(b []byte, n int) []byte {
	if n < 0 || int64(n) > int64(^uint32(0)) {
		panic("aria2: encoded length exceeds uint32")
	}
	return le.AppendUint32(b, uint32(n))
}

func encodeStrings(list []string) []byte {
	b := appendUint32Len(nil, len(list))
	for _, s := range list {
		b = appendUint32Len(b, len(s))
		b = append(b, s...)
	}
	return b
}

func encodeOptions(o Options) []byte {
	flat := make([]string, 0, 2*len(o))
	for _, kv := range o {
		flat = append(flat, kv[0], kv[1])
	}
	return encodeStrings(flat)
}

// decoder reads wrapper buffers. After the first short read it returns zeros
// and err() reports the failure.
type decoder struct {
	b   []byte
	bad bool
}

func (d *decoder) next(n int) []byte {
	if d.bad || n < 0 || n > len(d.b) {
		d.bad = true
		return nil
	}
	v := d.b[:n:n]
	d.b = d.b[n:]
	return v
}

func (d *decoder) u32() uint32 {
	if v := d.next(4); v != nil {
		return le.Uint32(v)
	}
	return 0
}

func (d *decoder) u64() uint64 {
	if v := d.next(8); v != nil {
		return le.Uint64(v)
	}
	return 0
}

func (d *decoder) i32() int {
	u := d.u32()
	if u <= ^uint32(0)>>1 {
		return int(u)
	}
	return -1 - int(^u)
}

func (d *decoder) i64() int64 {
	u := d.u64()
	if u <= ^uint64(0)>>1 {
		return int64(u)
	}
	return -1 - int64(^u) //nolint
}

func (d *decoder) bytes() []byte { return d.next(int(d.u32())) }
func (d *decoder) str() string   { return string(d.bytes()) }

// count reads an element count and rejects values the buffer cannot hold.
func (d *decoder) count(minSize int) int {
	n := int(d.u32())
	if n < 0 || n > len(d.b)/minSize {
		d.bad = true
		return 0
	}
	return n
}

func (d *decoder) gids() []GID {
	out := make([]GID, d.count(8))
	for i := range out {
		out[i] = GID(d.u64())
	}
	return out
}

func (d *decoder) strings() []string {
	out := make([]string, d.count(4))
	for i := range out {
		out[i] = d.str()
	}
	return out
}

func (d *decoder) options() Options {
	flat := d.strings()
	out := make(Options, len(flat)/2)
	for i := range out {
		out[i] = [2]string{flat[2*i], flat[2*i+1]}
	}
	return out
}

func (d *decoder) file() File {
	f := File{
		Index:           d.i32(),
		Path:            d.str(),
		Length:          d.i64(),
		CompletedLength: d.i64(),
		Selected:        d.i32() != 0,
		URIs:            make([]URI, d.count(8)),
	}
	for i := range f.URIs {
		f.URIs[i] = URI{URI: d.str(), Status: URIStatus(d.i32())}
	}
	return f
}

func (d *decoder) info() DownloadInfo {
	return DownloadInfo{
		Status:          Status(d.i32()),
		TotalLength:     unit.DataSize(d.i64()),
		CompletedLength: unit.DataSize(d.i64()),
		UploadLength:    unit.DataSize(d.i64()),
		Bitfield:        d.bytes(),
		DownloadSpeed:   unit.DataSpeed(d.u32()),
		UploadSpeed:     unit.DataSpeed(d.u32()),
		InfoHash:        d.bytes(),
		PieceLength:     unit.DataSize(d.i64()),
		NumPieces:       d.i32(),
		Connections:     d.i32(),
		ErrorCode:       d.i32(),
		FollowedBy:      d.gids(),
		Following:       GID(d.u64()),
		BelongsTo:       GID(d.u64()),
		Dir:             d.str(),
		NumFiles:        d.i32(),
		DisplayName:     d.str(),
		Files:           nil,
	}
}

func (d *decoder) btMetaInfo() BtMetaInfo {
	m := BtMetaInfo{
		AnnounceList: make([][]string, d.count(4)),
		Comment:      "",
		CreationDate: time.Time{},
		Mode:         BtFileMode(0),
		Name:         "",
	}
	for i := range m.AnnounceList {
		m.AnnounceList[i] = d.strings()
	}
	m.Comment = d.str()
	if t := d.i64(); t != 0 {
		m.CreationDate = time.Unix(t, 0)
	}
	m.Mode = BtFileMode(d.i32())
	m.Name = d.str()
	return m
}

func (d *decoder) err() error {
	if d.bad || len(d.b) != 0 {
		return errMalformed
	}
	return nil
}
