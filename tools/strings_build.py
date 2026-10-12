"""Rebuilds payload/<ver>/**/en.w3strings (+ files.txt, english_fallback_strings.csv) from the
remaster's official ua.w3strings. Rules (same IDs, Ukrainian replaces English):
  * remaster has the ID -> Ukrainian, as long as every <<input>> tag in it is one the old game
    already uses somewhere (the remaster rewrote many tutorials with other key bindings);
  * ID missing in the remaster -> the remaster string with the same English text (>= 0.93 similar);
  * otherwise English stays (debug/placeholder lines mostly).
usage: python strings_build.py <remaster content0 dir> <prevgen originals> <nextgen originals> <_witcher3_ua dir>"""
import sys, os, glob, re, csv, hashlib, difflib
from w3strings import W3Strings, load_v164

REM, PREV, NEXT, OUT = sys.argv[1:5]
ua, _ = load_v164(os.path.join(REM, "ua.w3strings"))
ren, _ = load_v164(os.path.join(REM, "en.w3strings"))
TAG = re.compile(r"<<[^>]*>>")
LABELS = {1084957: "Українська", 1090659: "УКРАЇНСЬКА"}
MANUAL = {1024144: "Затисніть [[Focus]], щоб скористатися відьмацьким чуттям.",
          1086753: "і краще спорядження.",
          577446: "Раз, два... Три!"}


def norm(t):
    return re.sub(r"\s+", " ", t.replace("…", "...").replace("’", "'")).strip().lower()


by_text = {}
for k, v in ren.items():
    if k in ua:
        by_text.setdefault(norm(v), k)
words = lambda t: set(re.findall(r"[a-z']{4,}", t.lower()))
widx = {}
for k, v in ren.items():
    if k in ua:
        for w in words(v):
            widx.setdefault(w, set()).add(k)


def similar(t):
    k = by_text.get(norm(t))
    if k is not None:
        return k
    if t.startswith(("[DEBUG]", "[PL]")) or len(t) < 8:
        return None
    cand = {}
    for w in words(t):
        for k in widx.get(w, ()):
            cand[k] = cand.get(k, 0) + 1
    best = sorted(cand, key=lambda k: -cand[k])[:200]
    best = max(best, key=lambda k: difflib.SequenceMatcher(None, norm(t), norm(ren[k])).ratio(), default=None)
    if best is not None and difflib.SequenceMatcher(None, norm(t), norm(ren[best])).ratio() >= 0.93:
        return best
    return None


report = []
for tag, game in (("prevgen", PREV), ("nextgen", NEXT)):
    files = sorted(glob.glob(os.path.join(game, "**/en.w3strings"), recursive=True))
    known = set()
    loaded = {}
    for f in files:
        loaded[f] = W3Strings.load(f)
        for t in loaded[f].strings.values():
            known |= set(TAG.findall(t))
    lines = []
    for f in files:
        rel = os.path.relpath(f, game).replace("\\", "/")
        en = loaded[f]
        out = W3Strings(); out.version, out.key, out.keys = en.version, en.key, list(en.keys)
        for sid, t in en.strings.items():
            if sid in LABELS: u, why = LABELS[sid], "label"
            elif sid in MANUAL: u, why = MANUAL[sid], "manual"
            elif sid in ua: u, why = ua[sid], "ua"
            else:
                k = similar(t)
                u, why = (ua[k], "ua_by_text") if k is not None else (None, "missing_in_ua")
            if u is not None and set(TAG.findall(u)) - known:
                report.append((tag, rel, sid, "unknown_input_tag", t, u)); u = None
            elif u is None:
                report.append((tag, rel, sid, why, t, ""))
            out.strings[sid] = t if u is None else u
        dst = os.path.join(OUT, "payload", tag, rel)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        out.save(dst)
        assert W3Strings.load(dst).strings == out.strings
        lines.append("%s %s %s" % (hashlib.md5(open(f, "rb").read()).hexdigest(), hashlib.md5(open(dst, "rb").read()).hexdigest(), rel))
    open(os.path.join(OUT, "payload", tag, "files.txt"), "w", newline="\r\n").write("\n".join(lines) + "\n")
with open(os.path.join(OUT, "english_fallback_strings.csv"), "w", newline="", encoding="utf-8-sig") as f:
    w = csv.writer(f); w.writerow(["version", "file", "string_id", "reason", "english_used", "official_ua"]); w.writerows(report)
import collections
print(collections.Counter((r[0], r[3]) for r in report))
