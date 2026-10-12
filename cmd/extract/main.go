// Extracts the official Ukrainian files from The Witcher 3 remaster (4.1x+):
// ua.w3strings / en.w3strings and every *_ua.* file stored in the game bundles
// (video subtitles .subs, startup logo .usm). Reads the game, never writes to it.
//
//	extract                          game = current dir or the default Steam folder
//	extract "D:\game" [out dir]      out dir defaults to witcher3_ua_extract next to the program
package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/golang/snappy"
	"github.com/pierrec/lz4/v4"
)

type entry struct {
	name             string
	off              uint64
	size, zsize, typ uint32
}

// readTOC parses a remaster bundle: 0x20 header (u32 toc size at 0x10), then 0x130-byte
// entries: name[256], hash[16], u64 offset, u32 size, u32 zsize, u32 crc, u32 compression.
func readTOC(path string) ([]entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := make([]byte, 0x20)
	if _, err := io.ReadFull(f, h); err != nil {
		return nil, err
	}
	if string(h[:8]) != "POTATO70" {
		return nil, fmt.Errorf("%s: not a bundle", path)
	}
	toc := make([]byte, binary.LittleEndian.Uint32(h[16:]))
	if _, err := io.ReadFull(f, toc); err != nil {
		return nil, err
	}
	var out []entry
	for i := 0; i+0x130 <= len(toc); i += 0x130 {
		e := toc[i : i+0x130]
		name := string(bytes.SplitN(e[:256], []byte{0}, 2)[0])
		if name == "" {
			continue
		}
		out = append(out, entry{name, binary.LittleEndian.Uint64(e[272:]), binary.LittleEndian.Uint32(e[280:]),
			binary.LittleEndian.Uint32(e[284:]), binary.LittleEndian.Uint32(e[292:])})
	}
	return out, nil
}

func readEntry(path string, e entry) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	d := make([]byte, e.zsize)
	if _, err := f.ReadAt(d, int64(e.off)); err != nil {
		return nil, err
	}
	switch e.typ {
	case 0:
		return d, nil
	case 1:
		r, err := zlib.NewReader(bytes.NewReader(d))
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	case 2:
		return snappy.Decode(nil, d)
	case 4, 5:
		out := make([]byte, e.size)
		n, err := lz4.UncompressBlock(d, out)
		return out[:n], err
	}
	return nil, fmt.Errorf("unsupported compression %d", e.typ)
}

func isUA(name string) bool {
	b := strings.ToLower(name[strings.LastIndexAny(name, `\/`)+1:])
	return strings.Contains(b, "_ua.") || strings.HasPrefix(b, "ua.")
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isRemaster(d string) bool {
	return exists(filepath.Join(d, "content", "content0", "ua.w3strings"))
}

func main() {
	code := run()
	if len(os.Args) < 2 {
		fmt.Print("\nPress Enter to close...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func run() int {
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	game := ""
	out := filepath.Join(exeDir, "witcher3_ua_extract")
	if len(os.Args) > 1 {
		game = os.Args[1]
	}
	if len(os.Args) > 2 {
		out = os.Args[2]
	}
	if game == "" {
		wd, _ := os.Getwd()
		for _, c := range []string{wd, exeDir, `C:\Program Files (x86)\Steam\steamapps\common\The Witcher 3`,
			filepath.Join(os.Getenv("HOME"), ".local/share/Steam/steamapps/common/The Witcher 3")} {
			if isRemaster(c) {
				game = c
				break
			}
		}
	}
	if !isRemaster(game) {
		fmt.Fprintln(os.Stderr, "Remaster not found (no content/content0/ua.w3strings). Pass the game folder as the first argument.")
		return 1
	}
	fmt.Println("Game:", game)
	fmt.Println("Output:", out)
	var list []string
	seen := map[string]bool{}
	save := func(rel string, data []byte) error {
		if seen[rel] { // the same file can sit in several bundles
			return nil
		}
		seen[rel] = true
		dst := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		sum := md5.Sum(data)
		list = append(list, fmt.Sprintf("%s %d %s", hex.EncodeToString(sum[:]), len(data), rel))
		fmt.Println("  ", rel)
		return os.WriteFile(dst, data, 0o644)
	}
	for _, n := range []string{"ua.w3strings", "en.w3strings"} {
		b, err := os.ReadFile(filepath.Join(game, "content", "content0", n))
		if err == nil {
			err = save("strings/"+n, b)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	bundles, _ := filepath.Glob(filepath.Join(game, "content", "content0", "bundles", "*.bundle"))
	for _, bp := range bundles {
		toc, err := readTOC(bp)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		for _, e := range toc {
			if !isUA(e.name) {
				continue
			}
			d, err := readEntry(bp, e)
			if err == nil {
				err = save("bundles/"+strings.ReplaceAll(e.name, `\`, "/"), d)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: %s: %v\n", filepath.Base(bp), e.name, err)
				return 1
			}
		}
	}
	sort.Strings(list)
	os.WriteFile(filepath.Join(out, "files.txt"), []byte(strings.Join(list, "\n")+"\n"), 0o644)
	fmt.Printf("Done: %d files.\n", len(list))
	return 0
}
