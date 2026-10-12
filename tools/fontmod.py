"""Builds a small mods/<name>/content mod (blob0.bundle + metadata.store) that
  * overrides gameplay\\gui_new\\swf\\witcher3\\fonts_en.redswf with the game's own
    Cyrillic fonts_ru.redswf (PF Din Text Cond Pro with і ї є ґ);
  * optionally overrides video subtitles <video>_en.subs with the remaster's
    official <video>_ua.subs (same UTF-16 "start, end, text" format and timings)."""
import struct, zlib, os
import lz4.block
import bundle

FONT_PATH = "gameplay\\gui_new\\swf\\witcher3\\fonts_en.redswf"
BUNDLE_HDR = bytes.fromhex("504f5441544f3730003002000000000040010000030001000013131313131313")  # POTATO70, size patched below


def _cr2w_fix_crc(b):
    """Recompute export, export-table and header CRC32 of a 1-export CR2W."""
    b = bytearray(b)
    exp_tab = struct.unpack_from("<I", b, 40 + 4 * 12)[0]
    dsz, doff = struct.unpack_from("<II", b, exp_tab + 8)
    struct.pack_into("<I", b, exp_tab + 20, zlib.crc32(b[doff:doff + dsz]))
    struct.pack_into("<I", b, 40 + 4 * 12 + 8, zlib.crc32(b[exp_tab:exp_tab + 24]))
    h = bytearray(b[:160]); struct.pack_into("<I", h, 32, 0xDEADBEEF)
    struct.pack_into("<I", b, 32, zlib.crc32(bytes(h)))
    return bytes(b)


def _vlq(n):
    out = [n & 63]; n >>= 6
    if n: out[0] |= 64
    while n:
        c = n & 127; n >>= 7
        out.append(c | (128 if n else 0))
    return bytes(out)


def _fnv1a64(b):
    h = 0xcbf29ce484222325
    for c in b:
        h = ((h ^ c) * 0x100000001b3) & 0xFFFFFFFFFFFFFFFF
    return h


def write_mod(outdir, items):
    """items: [(path, data, stored_bytes, comp)] -> blob0.bundle + metadata.store."""
    n = len(items)
    hdr_len = 32 + 320 * n
    offs, pos = [], 4096 * (-(-hdr_len // 4096))
    for _, _, z, _ in items:
        offs.append(pos); pos = -(-(pos + len(z)) // 4096) * 4096
    total = pos
    hdr = bytearray(BUNDLE_HDR); struct.pack_into("<II", hdr, 8, total, 0); struct.pack_into("<I", hdr, 16, 320 * n)
    blob = bytearray(total)
    blob[:32] = hdr
    for i, ((path, d, z, comp), off) in enumerate(zip(items, offs)):
        t = 32 + 320 * i; pb = path.encode("latin1")
        blob[t:t + len(pb)] = pb
        struct.pack_into("<III", blob, t + 276, len(d), len(z), off)
        struct.pack_into("<II", blob, t + 312, zlib.crc32(d), comp)
        blob[off:off + len(z)] = z
    blob = bytes(blob[:offs[-1] + len(items[-1][2])])          # file ends right after the last data

    # string table: "" , bundle name, full paths, then the directory tree and file names
    st = bytearray(b"\0"); so = {}
    def add(s):
        so.setdefault(("s", s), len(st)); st.extend(s.encode("latin1") + b"\0"); return so[("s", s)]
    bname = add("blob0.bundle")
    full = [add(p) for p, _, _, _ in items]
    dirs, dir_ix = [], {}
    def dir_of(parts):
        key = tuple(parts)
        if key in dir_ix: return dir_ix[key]
        if not parts:
            dirs.append((len(st), 0)); st.extend(b"\0")
        else:
            parent = dir_of(parts[:-1])
            dirs.append((len(st), parent)); st.extend(parts[-1].encode("latin1") + b"\0")
        dir_ix[key] = len(dirs) - 1
        return dir_ix[key]
    finit = []
    for i, (p, _, _, _) in enumerate(items, 1):
        parts = p.split("\\"); dix = dir_of(parts[:-1])
        finit.append((i, dix, len(st))); st.extend(parts[-1].encode("latin1") + b"\0")

    def vlq(v):
        out = [v & 63]; v >>= 6
        if v: out[0] |= 64
        while v:
            c = v & 127; v >>= 7; out.append(c | (128 if v else 0))
        return bytes(out)
    o = bytearray(b"\x03VTM" + struct.pack("<III", 6, max(len(z) for _, _, z, _ in items), max(len(d) for _, d, _, _ in items)))
    o += vlq(len(st)) + st
    o += vlq(n + 1) + bytes(32) + b"".join(struct.pack("<8I", full[i], 0, len(z), len(d), i + 1, comp, 0, 0) for i, (_, d, z, comp) in enumerate(items))
    o += vlq(n + 1) + bytes(20) + b"".join(struct.pack("<5I", i + 1, 1, offs[i], len(z), 0) for i, (_, _, z, _) in enumerate(items))
    o += b"\x02" + bytes(24) + struct.pack("<6I", bname, 1, n, total - hdr_len, hdr_len, 0)
    o += b"\x80"                                                    # buffers (empty, as the game writes it)
    o += vlq(len(dirs)) + b"".join(struct.pack("<ii", *x) for x in dirs)
    o += vlq(len(finit)) + b"".join(struct.pack("<3i", *x) for x in finit)
    hs = sorted((_fnv1a64(p.lower().encode("latin1")), i + 1) for i, (p, _, _, _) in enumerate(items))
    o += vlq(len(hs)) + b"".join(struct.pack("<Qq", h, i) for h, i in hs)
    os.makedirs(outdir, exist_ok=True)
    open(os.path.join(outdir, "blob0.bundle"), "wb").write(blob)
    open(os.path.join(outdir, "metadata.store"), "wb").write(bytes(o))


def font_item(r4gui_bundle):
    e = [x for x in bundle.toc(r4gui_bundle) if x[0] == "gameplay\\gui_new\\swf\\witcher3\\fonts_ru.redswf"][0]
    d = bundle.extract(r4gui_bundle, e)
    old, new = b"fonts-ru{b7387256}.gfx", b"fonts-en{943eb6bc}.gfx"
    assert d.count(old) == 1
    d = _cr2w_fix_crc(d.replace(old, new))
    z = lz4.block.compress(d, mode="high_compression", compression=12, store_size=False)
    assert lz4.block.decompress(z, uncompressed_size=len(d)) == d
    return (FONT_PATH, d, z, 5)


def subs_items(subs_dir):
    """<subs_dir>/<path>_ua.subs -> override <path>_en.subs (stored uncompressed like the game)."""
    out = []
    for root, _, names in os.walk(subs_dir):
        for nm in sorted(names):
            if nm.endswith("_ua.subs"):
                rel = os.path.relpath(os.path.join(root, nm), subs_dir).replace("/", "\\")
                d = open(os.path.join(root, nm), "rb").read()
                out.append((rel[:-len("_ua.subs")] + "_en.subs", d, d, 0))
    return sorted(out)


def build(r4gui_bundle, outdir):
    write_mod(outdir, [font_item(r4gui_bundle)])


def build_subs(subs_dir, outdir):
    """Separate mod, so a problem with subtitles never touches the font."""
    write_mod(outdir, subs_items(subs_dir))


if __name__ == "__main__":
    # python fontmod.py subs <dir with *_ua.subs> <mods/mod0000_UkrSubs/content>
    # python fontmod.py font <old game r4gui.bundle> <mods/mod0000_UkrFont/content>
    import sys
    {"subs": build_subs, "font": build}[sys.argv[1]](sys.argv[2], sys.argv[3])
