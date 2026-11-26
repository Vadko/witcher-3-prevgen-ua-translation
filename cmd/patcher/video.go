package main

// Builds mods/mod0000_UkrVideoN from the game's own .usm videos: English subtitles embedded
// in the video (CRI USM @SBT chunks) are replaced by the official Ukrainian lines, and the
// startup logo video by the Ukrainian one. Chunk sizes never change, so seek tables stay valid.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const maxModSize = 1900 << 20

var bundleHdr = []byte{0x50, 0x4f, 0x54, 0x41, 0x54, 0x4f, 0x37, 0x30, 0x00, 0x30, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x40, 0x01, 0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x00, 0x13, 0x13, 0x13, 0x13, 0x13, 0x13, 0x13}

var le = binary.LittleEndian
var be = binary.BigEndian

type usmEntry struct {
	name, bundle           string
	size, zsize, off, comp uint32
}

type videoItem struct {
	path     string
	size     int64
	src      *usmEntry
	lines    map[uint32]string
	copyFrom string
}

func latin1(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return b
}

func scanBundles(game string) map[string]*usmEntry {
	found := map[string]*usmEntry{}
	var roots []string
	ents, _ := os.ReadDir(game)
	for _, e := range ents {
		if n := strings.ToLower(e.Name()); e.IsDir() && (n == "content" || n == "dlc") {
			roots = append(roots, e.Name())
		}
	}
	sort.Strings(roots)
	for _, sub := range roots {
		var files []string
		filepath.WalkDir(filepath.Join(game, sub), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".bundle") {
				files = append(files, p)
			}
			return nil
		})
		sort.Strings(files)
		for _, bp := range files {
			f, err := os.Open(bp)
			if err != nil {
				continue
			}
			h := make([]byte, 32)
			if _, err := io.ReadFull(f, h); err != nil || string(h[:8]) != "POTATO70" {
				f.Close()
				continue
			}
			ts := le.Uint32(h[16:])
			if ts == 0 || ts > 64<<20 {
				f.Close()
				continue
			}
			toc := make([]byte, ts)
			_, err = io.ReadFull(f, toc)
			f.Close()
			if err != nil {
				continue
			}
			for i := 0; i+320 <= len(toc); i += 320 {
				n := bytes.IndexByte(toc[i:i+256], 0)
				if n < 0 {
					n = 256
				}
				raw := toc[i : i+n]
				rs := make([]rune, len(raw))
				for j, c := range raw {
					rs[j] = rune(c)
				}
				name := string(rs)
				if !strings.HasSuffix(strings.ToLower(name), ".usm") {
					continue
				}
				key := strings.ToLower(name)
				if _, ok := found[key]; ok {
					continue
				}
				found[key] = &usmEntry{name, bp, le.Uint32(toc[i+276:]), le.Uint32(toc[i+280:]), le.Uint32(toc[i+284:]), le.Uint32(toc[i+316:])}
			}
		}
	}
	return found
}

// readUsm reads a stored video; bundles over 4 GB keep only the low 32 bits of the offset.
func readUsm(e *usmEntry) ([]byte, error) {
	f, err := os.Open(e.bundle)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, _ := f.Stat()
	sig := make([]byte, 4)
	for k := int64(0); k < 4; k++ {
		pos := int64(e.off) + k<<32
		if pos+int64(e.size) > st.Size() {
			break
		}
		if _, err := f.ReadAt(sig, pos); err != nil || string(sig) != "CRID" {
			continue
		}
		d := make([]byte, e.size)
		if _, err := f.ReadAt(d, pos); err != nil {
			return nil, err
		}
		return d, nil
	}
	return nil, fmt.Errorf("не знайдено відео %s", e.name)
}

type sbtChunk struct {
	pos, size int
	lang      uint32
}

// patchUsm puts lines[start ms] into the English (language 0) subtitle chunks; returns how many.
func patchUsm(d []byte, lines map[uint32]string) int {
	groups := map[uint32][]*sbtChunk{}
	var order []uint32
	for p := 0; p+8 <= len(d); {
		sz := int(be.Uint32(d[p+4:]))
		if string(d[p:p+4]) == "@SBT" && p+16 <= len(d) && d[p+15] == 0 && sz >= 0x18+20 && p+8+sz <= len(d) {
			ft := le.Uint32(d[p+40:])
			if _, ok := groups[ft]; !ok {
				order = append(order, ft)
			}
			groups[ft] = append(groups[ft], &sbtChunk{p, sz, le.Uint32(d[p+32:])})
		}
		if sz == 0 {
			break
		}
		p += 8 + sz
	}
	done := 0
	for _, ft := range order {
		text, ok := lines[ft]
		if !ok {
			continue
		}
		ch := groups[ft]
		var en *sbtChunk
		big := ch[0]
		for _, c := range ch {
			if c.lang == 0 && en == nil {
				en = c
			}
			if c.size > big.size {
				big = c
			}
		}
		if en == nil {
			continue
		}
		timing := append([]byte(nil), d[en.pos+36:en.pos+48]...)
		tb := []byte(text)
		need := 20 + len(tb) + 2
		var tgt *sbtChunk
		switch {
		case en.size-0x18 >= need:
			tgt = en
		case big.size-0x18 >= need:
			tgt = big
			le.PutUint32(d[en.pos+32:], big.lang) // the displaced language takes the old English chunk
		default:
			s := append([]*sbtChunk(nil), ch...)
			sort.Slice(s, func(i, j int) bool { return s[i].pos < s[j].pos })
			contiguous := true
			for i := 1; i < len(s); i++ {
				if s[i].pos != s[i-1].pos+8+s[i-1].size {
					contiguous = false
				}
			}
			first := s[0].pos
			span := s[len(s)-1].pos + 8 + s[len(s)-1].size - first
			if contiguous && span-8-0x18 >= need && span-8-0x18-need < 65536 {
				// the whole group of same-time subtitle chunks becomes one Ukrainian chunk
				hdr := append([]byte(nil), d[en.pos+8:en.pos+32]...)
				meta := append([]byte(nil), d[en.pos+32:en.pos+52]...)
				for i := first; i < first+span; i++ {
					d[i] = 0
				}
				copy(d[first:], "@SBT")
				be.PutUint32(d[first+4:], uint32(span-8))
				copy(d[first+8:], hdr)
				copy(d[first+32:], meta)
				tgt = &sbtChunk{first, span - 8, 0}
			} else {
				ell := []byte("…")
				keep := big.size - 0x18 - 20 - 2 - len(ell)
				if keep < 0 {
					keep = 0
				}
				if keep < len(tb) {
					for keep > 0 && tb[keep]&0xC0 == 0x80 {
						keep--
					}
					tb = append(append([]byte(nil), tb[:keep]...), ell...)
				}
				need = 20 + len(tb) + 2
				tgt = big
				if tgt != en {
					le.PutUint32(d[en.pos+32:], big.lang)
				}
			}
		}
		q, cap_ := tgt.pos, tgt.size-0x18
		copy(d[q+36:], timing)
		be.PutUint16(d[q+10:], uint16(cap_-need))
		le.PutUint32(d[q+32:], 0)
		le.PutUint32(d[q+48:], uint32(len(tb)+2))
		copy(d[q+52:], tb)
		for i := q + 52 + len(tb); i < q+8+tgt.size; i++ {
			d[i] = 0
		}
		done++
	}
	return done
}

func vlq(v int) []byte {
	out := []byte{byte(v & 63)}
	v >>= 6
	if v != 0 {
		out[0] |= 64
	}
	for v != 0 {
		c := byte(v & 127)
		v >>= 7
		if v != 0 {
			c |= 128
		}
		out = append(out, c)
	}
	return out
}

func fnv1a64(s string) uint64 {
	h := fnv.New64a()
	h.Write(latin1(strings.ToLower(s)))
	return h.Sum64()
}

var videoTotal, videoCount int

// videoStep: one more video written; the videos take 35..99% of the install.
func videoStep() {
	videoCount++
	if videoTotal > 0 {
		progress(35+64*videoCount/videoTotal, "Готую відео з українськими субтитрами: %d/%d", videoCount, videoTotal)
	}
}

func writeMod(outdir string, items []*videoItem) error {
	n := len(items)
	hdrLen := int64(32 + 320*n)
	offs := make([]int64, n)
	pos := (hdrLen + 4095) / 4096 * 4096
	for i, it := range items {
		offs[i] = pos
		pos = (pos + it.size + 4095) / 4096 * 4096
	}
	total := pos
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		return err
	}
	toc := make([]byte, hdrLen)
	copy(toc, bundleHdr)
	le.PutUint32(toc[8:], uint32(total))
	le.PutUint32(toc[12:], 0)
	le.PutUint32(toc[16:], uint32(320*n))
	f, err := os.Create(filepath.Join(outdir, "blob0.bundle"))
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(toc); err != nil {
		return err
	}
	for i, it := range items {
		var data []byte
		if it.copyFrom != "" {
			data, err = os.ReadFile(it.copyFrom)
		} else {
			data, err = readUsm(it.src)
			if err == nil {
				say("  %s: %d", it.path, patchUsm(data, it.lines))
			}
		}
		if err != nil {
			return err
		}
		if int64(len(data)) != it.size {
			return fmt.Errorf("розмір змінився: %s", it.path)
		}
		if _, err := f.WriteAt(data, offs[i]); err != nil {
			return err
		}
		videoStep()
		t := 32 + 320*i
		copy(toc[t:], latin1(it.path))
		le.PutUint32(toc[t+276:], uint32(it.size))
		le.PutUint32(toc[t+280:], uint32(it.size))
		le.PutUint32(toc[t+284:], uint32(offs[i]))
		le.PutUint32(toc[t+312:], crc32.ChecksumIEEE(data))
		le.PutUint32(toc[t+316:], 0)
	}
	if _, err := f.WriteAt(toc, 0); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}

	var st bytes.Buffer
	st.WriteByte(0)
	add := func(s string) int { o := st.Len(); st.Write(latin1(s)); st.WriteByte(0); return o }
	bname := add("blob0.bundle")
	full := make([]int, n)
	for i, it := range items {
		full[i] = add(it.path)
	}
	type dirRec struct{ name, parent int32 }
	var dirs []dirRec
	dix := map[string]int{}
	var dirOf func(parts []string) int
	dirOf = func(parts []string) int {
		key := strings.Join(parts, "\\") + "|" + strconv.Itoa(len(parts))
		if i, ok := dix[key]; ok {
			return i
		}
		if len(parts) == 0 {
			dirs = append(dirs, dirRec{int32(st.Len()), 0})
			st.WriteByte(0)
		} else {
			parent := dirOf(parts[:len(parts)-1])
			dirs = append(dirs, dirRec{int32(st.Len()), int32(parent)})
			st.Write(latin1(parts[len(parts)-1]))
			st.WriteByte(0)
		}
		dix[key] = len(dirs) - 1
		return len(dirs) - 1
	}
	type finitRec struct{ id, dir, name int32 }
	var finit []finitRec
	for i, it := range items {
		parts := strings.Split(it.path, "\\")
		di := dirOf(parts[:len(parts)-1])
		finit = append(finit, finitRec{int32(i + 1), int32(di), int32(st.Len())})
		st.Write(latin1(parts[len(parts)-1]))
		st.WriteByte(0)
	}
	var mx int64
	for _, it := range items {
		if it.size > mx {
			mx = it.size
		}
	}
	var o bytes.Buffer
	w := func(v any) { binary.Write(&o, le, v) }
	o.Write([]byte{3, 'V', 'T', 'M'})
	w(uint32(6))
	w(uint32(mx))
	w(uint32(mx))
	o.Write(vlq(st.Len()))
	o.Write(st.Bytes())
	o.Write(vlq(n + 1))
	o.Write(make([]byte, 32))
	for i, it := range items {
		w([8]uint32{uint32(full[i]), 0, uint32(it.size), uint32(it.size), uint32(i + 1), 0, 0, 0})
	}
	o.Write(vlq(n + 1))
	o.Write(make([]byte, 20))
	for i, it := range items {
		w([5]uint32{uint32(i + 1), 1, uint32(offs[i]), uint32(it.size), 0})
	}
	o.WriteByte(2)
	o.Write(make([]byte, 24))
	w([6]uint32{uint32(bname), 1, uint32(n), uint32(total - hdrLen), uint32(hdrLen), 0})
	o.WriteByte(0x80)
	o.Write(vlq(len(dirs)))
	for _, x := range dirs {
		w(x)
	}
	o.Write(vlq(len(finit)))
	for _, x := range finit {
		w(x)
	}
	type hashRec struct {
		h  uint64
		id int64
	}
	hs := make([]hashRec, n)
	for i, it := range items {
		hs[i] = hashRec{fnv1a64(it.path), int64(i + 1)}
	}
	sort.Slice(hs, func(i, j int) bool { return hs[i].h < hs[j].h })
	o.Write(vlq(len(hs)))
	for _, x := range hs {
		w(x)
	}
	return os.WriteFile(filepath.Join(outdir, "metadata.store"), o.Bytes(), 0o644)
}

// joinParts restores a payload file stored as <name>.part1, .part2, ... (GitHub limits
// files to 100 MB) unless the whole file is already there.
func joinParts(p string) error {
	if exists(p) || !exists(p+".part1") {
		return nil
	}
	tmp := p + ".ukrtmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	for i := 1; exists(fmt.Sprintf("%s.part%d", p, i)); i++ {
		in, err := os.Open(fmt.Sprintf("%s.part%d", p, i))
		if err == nil {
			_, err = io.Copy(out, in)
			in.Close()
		}
		if err != nil {
			out.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

// buildVideoMods reads payload/video_subs.tsv: "SUB<TAB>game path<TAB>start ms<TAB>text"
// and "COPY<TAB>game path<TAB>payload file".
func buildVideoMods(game, payload, mods string) (int, error) {
	raw, err := os.ReadFile(filepath.Join(payload, "video_subs.tsv"))
	if err != nil {
		return 0, err
	}
	subs := map[string]map[uint32]string{}
	var copies [][2]string
	for _, l := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) == 4 && f[0] == "SUB" {
			ms, err := strconv.ParseUint(f[2], 10, 32)
			if err != nil {
				continue
			}
			if subs[f[1]] == nil {
				subs[f[1]] = map[uint32]string{}
			}
			subs[f[1]][uint32(ms)] = f[3]
		} else if len(f) == 3 && f[0] == "COPY" {
			copies = append(copies, [2]string{f[1], f[2]})
		}
	}
	found := scanBundles(game)
	keys := make([]string, 0, len(subs))
	for k := range subs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var items []*videoItem
	for _, k := range keys {
		e := found[k]
		if e == nil || e.comp != 0 || e.size != e.zsize {
			continue
		}
		items = append(items, &videoItem{path: e.name, size: int64(e.size), src: e, lines: subs[k]})
	}
	for _, c := range copies {
		e := found[strings.ToLower(c[0])]
		sp := filepath.Join(payload, c[1])
		if err := joinParts(sp); err != nil {
			return 0, err
		}
		if st, err := os.Stat(sp); e != nil && err == nil {
			items = append(items, &videoItem{path: e.name, size: st.Size(), copyFrom: sp})
		}
	}
	if len(items) == 0 {
		say("Відео для заміни не знайдено.")
		return 0, nil
	}
	var groups [][]*videoItem
	var cur []*videoItem
	var size int64
	for _, it := range items {
		if len(cur) > 0 && size+it.size > maxModSize {
			groups = append(groups, cur)
			cur, size = nil, 0
		}
		cur = append(cur, it)
		size += it.size + 4096
	}
	groups = append(groups, cur)
	videoTotal, videoCount = len(items), 0
	for i, g := range groups {
		if err := writeMod(filepath.Join(mods, fmt.Sprintf("mod0000_UkrVideo%d", i+1), "content"), g); err != nil {
			return 0, err
		}
	}
	say("Відео: %d (модів: %d)", len(items), len(groups))
	return len(items), nil
}
