"""Builds payload/video_subs.json: for each video with embedded (USM @SBT) English
subtitles, the official Ukrainian line for every subtitle start time.
Sources: remaster *_ua.subs (same timings) or remaster ua.w3strings via the English line.

usage: python video_table.py <out video_subs.tsv> <dir with remaster ua.w3strings + en.w3strings> [subs dir]
The subs dir (default tools/subs_ua) holds movies/.../subs/*_ua.subs as extracted by cmd/extract."""
import os, re, glob, struct, difflib, sys
from w3strings import load_v164

HERE = os.path.dirname(os.path.abspath(__file__))


# startup video: the remaster's Ukrainian logo replaces the old games' bumpers video
BUMPERS = ["movies\\cutscenes\\gamestart\\bumpers\\bumpers.usm",
           "movies\\cutscenes\\gamestart\\bumpers\\pc digital gog\\bumpers.usm",
           "movies\\cutscenes\\gamestart\\bumpers\\pc digital steam origin\\bumpers.usm"]


def sbt_lines(path, lang=0):
    d = open(path, "rb").read(); p = 0; out = []
    while p + 8 <= len(d):
        sz = struct.unpack(">I", d[p + 4:p + 8])[0]
        if d[p:p + 4] == b"@SBT" and d[p + 15] == 0:
            lg, _, ft, dur, ln = struct.unpack_from("<IIIII", d, p + 32)
            if lg == lang:
                out.append((ft, dur, d[p + 52:p + 52 + ln].rstrip(b"\0").decode("utf-8", "replace")))
        p += 8 + sz
    return out


def read_subs(path):
    d = open(path, "rb").read()
    out = {}
    for l in d.decode("utf-16").splitlines()[1:]:
        m = re.match(r"\s*(\d+)\s*,\s*(\d+)\s*,\s*(.*)$", l)
        if m: out[int(m[1])] = m[3]
    return out


def norm(t):
    t = t.replace("–", "-").replace("…", "...").replace("’", "'").replace("‘", "'").replace(" ", " ")
    return re.sub(r"\s+", " ", t).strip().lower()


def main():
    rem = sys.argv[2]
    subs_dir = sys.argv[3] if len(sys.argv) > 3 else os.path.join(HERE, "subs_ua")
    en, _ = load_v164(os.path.join(rem, "en.w3strings")); ua, _ = load_v164(os.path.join(rem, "ua.w3strings"))
    exact = {}
    for k, v in en.items(): exact.setdefault(norm(v), k)
    words = lambda t: set(re.findall(r"[a-z']{4,}", t.lower()))
    widx = {}
    for k, v in en.items():
        for w in words(v): widx.setdefault(w, set()).add(k)

    def from_strings(t):
        br = re.fullmatch(r"\[(.*)\]", t.strip())
        if br:                                     # Elder Speech line shown as "[translation]"
            inner = br[1]
            for k, v in en.items():
                m = re.search(r"\[([^\]]*)\]", v)
                if m and norm(m[1]) == norm(inner):
                    um = re.search(r"\[([^\]]*)\]", ua.get(k, ""))
                    if um: return "[" + um[1] + "]"
            k = exact.get(norm(inner))
            return "[" + ua[k] + "]" if k in ua else None
        k = exact.get(norm(t))
        if k in ua: return ua[k]
        cand = {}
        for w in words(t):
            for k in widx.get(w, ()): cand[k] = 1
        best, br_ = None, 0
        for k in cand:
            r = difflib.SequenceMatcher(None, norm(t), norm(en[k])).ratio()
            if r > br_: best, br_ = k, r
        return ua.get(best) if best is not None and br_ >= 0.84 else None

    subs = {}
    subs["cs704_sister_lives_teleport"] = read_subs(os.path.join(HERE, "cs704_sister_lives_teleport_ua.subs"))
    for f in glob.glob(os.path.join(subs_dir, "**/*_ua.subs"), recursive=True):
        subs[os.path.basename(f)[:-8]] = read_subs(f)

    table, missing = {}, []
    for f in sorted(glob.glob(os.path.join(HERE, "usm_sbt/*/*.usm.bin"))):
        path = os.path.basename(f)[:-4].replace("__", "\\")
        vname = path.split("\\")[-1][:-4]
        S = subs.get(vname, {})
        lines = table.setdefault(path.lower(), {})
        for ft, dur, t in sbt_lines(f):
            u = S.get(ft) or from_strings(t)
            if u: lines[str(ft)] = u
            else: missing.append((path, ft, t))
    with open(sys.argv[1], "w", encoding="utf-8", newline="\n") as out:
        for path in sorted(table):
            for ft in sorted(table[path], key=int):
                out.write("SUB\t%s\t%s\t%s\n" % (path, ft, table[path][ft].replace("\t", " ").replace("\n", " ")))
        for target in BUMPERS:
            out.write("COPY\t%s\tlogo_ua.usm\n" % target)
    print(len(table), "videos,", sum(len(v) for v in table.values()), "lines; missing:", missing)


if __name__ == "__main__":
    main()
