"""Updates the en.w3strings payload in place from a newer remaster ua.w3strings,
without the original prev-gen / next-gen files (their IDs and English key are kept):
  * a string that already came from the remaster gets the new Ukrainian text;
  * a string that stayed English (english_fallback_strings.csv) is translated if the
    remaster now has it;
  * the language-menu labels and manual fixes from strings_build.py stay as they are.
Rewrites files.txt, manifest.json (new_md5) and english_fallback_strings.csv.

usage: python update_strings.py <new ua.w3strings> <_witcher3_ua dir>"""
import sys, os, csv, json, hashlib
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from w3strings import W3Strings, load_v164

UA, OUT = sys.argv[1:3]
ua, _ = load_v164(UA)
KEEP = {1084957, 1090659, 1024144, 1086753, 577446}  # labels + manual (see strings_build.py)
csv_path = os.path.join(OUT, "english_fallback_strings.csv")
rows = list(csv.reader(open(csv_path, encoding="utf-8-sig")))
head, rows = rows[0], rows[1:]
fallback = {(r[0], r[1], int(r[2])) for r in rows}
md5 = lambda p: hashlib.md5(open(p, "rb").read()).hexdigest()
man_path = os.path.join(OUT, "payload", "manifest.json")
manifest = json.load(open(man_path, encoding="utf-8"))
changed = []
for tag in ("prevgen", "nextgen"):
    base = os.path.join(OUT, "payload", tag)
    recs = [l.split(" ", 2) for l in open(os.path.join(base, "files.txt")).read().splitlines() if l.strip()]
    newmd5, lines = {}, []
    for orig, _, rel in recs:
        p = os.path.join(base, rel)
        s = W3Strings.load(p)
        n = 0
        for sid, t in s.strings.items():
            if sid in KEEP or sid not in ua or ua[sid] == t:
                continue
            fb = (tag, rel, sid) in fallback
            s.strings[sid] = ua[sid]
            fallback.discard((tag, rel, sid))
            changed.append((tag, rel, sid, "translated" if fb else "updated", t, ua[sid]))
            n += 1
        if n:
            s.save(p)
            assert W3Strings.load(p).strings == s.strings
        newmd5[rel] = md5(p)
        lines.append("%s %s %s" % (orig, newmd5[rel], rel))
    open(os.path.join(base, "files.txt"), "w", newline="\r\n").write("\n".join(lines) + "\n")
    for f in manifest[tag]["files"]:
        f["new_md5"] = newmd5.get(f["path"], f["new_md5"])
json.dump(manifest, open(man_path, "w", encoding="utf-8"), indent=1, ensure_ascii=False)
with open(csv_path, "w", newline="", encoding="utf-8-sig") as f:
    w = csv.writer(f); w.writerow(head)
    w.writerows(r for r in rows if (r[0], r[1], int(r[2])) in fallback)
for c in changed:
    print("%s %s %d %s\n  - %s\n  + %s" % (c[0], c[1], c[2], c[3], c[4][:150], c[5][:150]))
print(len(changed), "strings changed")
