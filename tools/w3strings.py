"""Minimal .w3strings codec (format per WolvenKit-7 W3StringFile.cs)."""
import struct

# language key (header key1<<16|trailer key2) -> magic
LANGS = {
    "pl": (0x83496237, 0x73946816), "en": (0x43975139, 0x79321793),
    "de": (0x75886138, 0x42791159), "it": (0x45931894, 0x12375973),
    "fr": (0x23863176, 0x75921975), "cz": (0x24987354, 0x21793217),
    "es": (0x18796651, 0x42387566), "zh": (0x18632176, 0x16875467),
    "ru": (0x63481486, 0x42386347), "hu": (0x42378932, 0x67823218),
    "jp": (0x54834893, 0x59825646), "cleartext": (0, 0),
}
KEY2MAGIC = {k: m for k, m in LANGS.values()}


def read_bit6(b, p):
    v = b[p]; p += 1
    val = v & 0x3F
    if v & 0x40:
        shift = 6
        while True:
            n = b[p]; p += 1
            val |= (n & 0x7F) << shift
            shift += 7
            if not (n & 0x80) or shift >= 27:
                break
    return val, p


def write_bit6(n):
    if n == 0:
        return b"\x00"
    out = [n & 0x3F]
    n >>= 6
    while n:
        out.append(n & 0x7F)
        n >>= 7
    if len(out) > 1:
        out[0] |= 0x40
        for i in range(1, len(out) - 1):
            out[i] |= 0x80
    return bytes(out)


def crypt(raw_or_text, strlen, magic, decode):
    sk = (magic >> 8) & 0xFFFF
    res = bytearray()
    for i in range(strlen):
        ck = ((strlen + 1) * sk) & 0xFFFF
        if decode:
            b1, b2 = raw_or_text[2 * i], raw_or_text[2 * i + 1]
        else:
            c = raw_or_text[i]
            b1, b2 = c & 0xFF, c >> 8
        res += bytes((b1 ^ (ck & 0xFF), b2 ^ (ck >> 8)))
        sk = ((sk << 1) | (sk >> 15)) & 0xFFFF
    return bytes(res)


class W3Strings:
    def __init__(self):
        self.version = 162
        self.key = 0
        self.strings = {}   # id -> text
        self.keys = []      # [(keyhash, id)]

    @property
    def magic(self):
        return KEY2MAGIC[self.key]

    @classmethod
    def load(cls, path):
        b = open(path, "rb").read()
        assert b[:4] == b"RTSW", path
        f = cls()
        f.version = struct.unpack_from("<I", b, 4)[0]
        k1 = struct.unpack_from("<H", b, 8)[0]
        k2 = struct.unpack_from("<H", b, len(b) - 2)[0]
        f.key = (k1 << 16) | k2
        magic = f.magic
        p = 10
        n1, p = read_bit6(b, p)
        b1 = []
        for _ in range(n1):
            hid, off, ln = struct.unpack_from("<III", b, p); p += 12
            b1.append((hid ^ magic, off, ln))
        n2, p = read_bit6(b, p)
        for _ in range(n2):
            kh, hid = struct.unpack_from("<II", b, p); p += 8
            f.keys.append((kh, hid ^ magic))
        n3, p = read_bit6(b, p)
        start = p
        for sid, off, ln in b1:
            o = start + off * 2
            f.strings[sid] = crypt(b[o:o + 2 * ln], ln, magic, True).decode("utf-16-le", "surrogatepass")
        return f

    def save(self, path):
        magic = self.magic
        buf = bytearray(); b1 = []
        for sid in sorted(self.strings, key=lambda s: s ^ magic):
            t = self.strings[sid]
            units = list(struct.unpack("<%dH" % (len(t.encode("utf-16-le", "surrogatepass")) // 2),
                                       t.encode("utf-16-le", "surrogatepass")))
            b1.append((sid ^ magic, len(buf) // 2, len(units)))
            buf += crypt(units, len(units), magic, False) + b"\x00\x00"
        out = bytearray(b"RTSW") + struct.pack("<IH", self.version, self.key >> 16)
        out += write_bit6(len(b1))
        for e in b1:
            out += struct.pack("<III", *e)
        ks = sorted(self.keys)
        out += write_bit6(len(ks))
        for kh, sid in ks:
            out += struct.pack("<II", kh, sid ^ magic)
        out += write_bit6(len(buf) // 2) + buf + struct.pack("<H", self.key & 0xFFFF)
        open(path, "wb").write(out)


def load_v164_cleartext(path):
    """v164 (remaster): UTF-8, byte offsets/lengths. Only key 0 supported here."""
    b = open(path, "rb").read()
    k1 = struct.unpack_from("<H", b, 8)[0]; k2 = struct.unpack_from("<H", b, len(b) - 2)[0]
    key = (k1 << 16) | k2
    p = 10
    n1, p = read_bit6(b, p)
    e = [struct.unpack_from("<III", b, p + 12 * i) for i in range(n1)]; p += 12 * n1
    n2, p = read_bit6(b, p)
    keys = [struct.unpack_from("<II", b, p + 8 * i) for i in range(n2)]; p += 8 * n2
    n3, p = read_bit6(b, p)
    raw = {sid: b[p + off:p + off + ln] for sid, off, ln in e}
    return key, raw, keys


def load_v164(path):
    """v164 (remaster): UTF-8, byte offsets/lengths, per-byte XOR (low byte of key)."""
    b = open(path, "rb").read()
    k1 = struct.unpack_from("<H", b, 8)[0]; k2 = struct.unpack_from("<H", b, len(b) - 2)[0]
    magic = KEY2MAGIC[(k1 << 16) | k2]
    p = 10
    n1, p = read_bit6(b, p)
    e = [struct.unpack_from("<III", b, p + 12 * i) for i in range(n1)]; p += 12 * n1
    n2, p = read_bit6(b, p)
    keys = [(kh, hid ^ magic) for kh, hid in (struct.unpack_from("<II", b, p + 8 * i) for i in range(n2))]; p += 8 * n2
    n3, p = read_bit6(b, p)
    out = {}
    for hid, off, ln in e:
        raw = b[p + off:p + off + ln]
        sk = (magic >> 8) & 0xFFFF; dec = bytearray()
        for c in raw:
            dec.append(c ^ (((ln + 1) * sk) & 0xFF))
            sk = ((sk << 1) | (sk >> 15)) & 0xFFFF
        out[hid ^ magic] = dec.decode("utf-8")
    return out, keys
