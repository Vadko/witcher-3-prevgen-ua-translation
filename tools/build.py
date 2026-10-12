"""Build the Ukrainian payload for Witcher 3 prev-gen / next-gen from the
remaster's official ua.w3strings. Ukrainian replaces the English text slot:
  * every en.w3strings is rebuilt with the official Ukrainian text (same IDs,
    same English key), English kept only where the remaster has no string;
  * a small font mod (mods/mod0000_UkrFont) overrides the Latin-only fonts_en
    with the game's own Cyrillic fonts_ru (has і ї є ґ), see fontmod.py.

usage: python build.py <remaster_dir> <prevgen_dir> <nextgen_dir> <out_dir>
"""
import sys, os, glob, re, collections, csv, zlib, struct, hashlib, itertools, json
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from w3strings import W3Strings, load_v164
import bundle, fontmod

REM, PREV, NEXT, OUT = sys.argv[1:5]
ua, _ = load_v164(os.path.join(REM, "content/content0/ua.w3strings"))

INPUT_TAG = re.compile(r"<<[^>]*>>")
# "English"/"ENGLISH" in the language menu -> show the slot as Ukrainian
LABELS = {1084957: "Українська", 1090659: "УКРАЇНСЬКА"}
FONT_OLD = 'fontlib="gameplay/gui_new/swf/witcher3/fonts_en.redswf"'
FONT_NEW = 'fontlib="gameplay/gui_new/swf/witcher3/fonts_ru.redswf"'


def pick(sid, en_text):
    if sid in LABELS:
        return LABELS[sid], "label"
    if sid not in ua:
        return en_text, "missing_in_ua"
    # an input binding the old engine doesn't know would show up as raw text
    if set(INPUT_TAG.findall(ua[sid])) - set(INPUT_TAG.findall(en_text)):
        return en_text, "unknown_input_tag"
    return ua[sid], "ua"


def patch_fonts_xml(game, outroot):
    p = os.path.join(game, "content/content0/bundles/xml.bundle")
    raw = bytearray(open(p, "rb").read())
    orig_md5 = hashlib.md5(raw).hexdigest()
    e = [x for x in bundle.toc(p) if x[0] == "gameplay\\gui_new\\fonts.xml"][0]
    name, size, zsize, off, comp = e
    d = bundle.extract(p, e)
    s = d.decode("utf-16")
    assert s.count(FONT_OLD) == 1, "EN fontlib entry not found"
    nd = s.replace(FONT_OLD, FONT_NEW).encode("utf-16")
    assert len(nd) == len(d)
    best = None
    for wb, lvl, mem, strat in itertools.product([15, 14, 13, 12, 11, 10, 9], range(1, 10), range(1, 10), [0, 1, 2, 3, 4]):
        c = zlib.compressobj(lvl, zlib.DEFLATED, wb, mem, strat)
        o = c.compress(nd) + c.flush()
        if len(o) == zsize and zlib.decompress(o) == nd:
            best = o
            break
    assert best, "could not recompress fonts.xml to the original size"
    raw[off:off + zsize] = best
    i = raw.find(b"gameplay\\gui_new\\fonts.xml\0")
    struct.pack_into("<I", raw, i + 312, zlib.crc32(nd))
    dst = os.path.join(outroot, "content/content0/bundles/xml.bundle")
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    open(dst, "wb").write(raw)
    e2 = [x for x in bundle.toc(dst) if x[0] == name][0]
    assert bundle.extract(dst, e2) == nd
    return {"path": "content/content0/bundles/xml.bundle", "orig_md5": orig_md5,
            "new_md5": hashlib.md5(raw).hexdigest(), "size": len(raw)}


report, manifest = [], {}
for tag, game in (("prevgen", PREV), ("nextgen", NEXT)):
    outroot = os.path.join(OUT, "payload", tag)
    files, stats = [], collections.Counter()
    for enp in sorted(glob.glob(os.path.join(game, "**/en.w3strings"), recursive=True)):
        rel = os.path.relpath(enp, game).replace("\\", "/")
        en = W3Strings.load(enp)
        out = W3Strings()
        out.version, out.key, out.keys = en.version, en.key, list(en.keys)
        for sid, t in en.strings.items():
            txt, why = pick(sid, t)
            out.strings[sid] = txt
            stats[why] += 1
            if why in ("missing_in_ua", "unknown_input_tag"):
                report.append((tag, rel, sid, why, t, ua.get(sid, "")))
        dst = os.path.join(outroot, rel)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        out.save(dst)
        assert W3Strings.load(dst).strings == out.strings, dst
        files.append({"path": rel, "orig_md5": hashlib.md5(open(enp, "rb").read()).hexdigest(),
                      "new_md5": hashlib.md5(open(dst, "rb").read()).hexdigest()})
    fontmod.build(os.path.join(game, "content/content0/bundles/r4gui.bundle"),
                  os.path.join(outroot, "mods/mod0000_UkrFont/content"))
    fontmod.build_subs(os.path.join(os.path.dirname(os.path.abspath(__file__)), "subs_ua"),
                       os.path.join(outroot, "mods/mod0000_UkrSubs/content"))
    manifest[tag] = {"files": files, "stats": dict(stats)}
    print(tag, dict(stats), "files", len(files))

with open(os.path.join(OUT, "payload", "manifest.json"), "w", encoding="utf-8") as f:
    json.dump(manifest, f, indent=1, ensure_ascii=False)
with open(os.path.join(OUT, "english_fallback_strings.csv"), "w", newline="", encoding="utf-8-sig") as f:
    w = csv.writer(f)
    w.writerow(["version", "file", "string_id", "reason", "english_used", "official_ua"])
    w.writerows(report)
