// Installer of the official Ukrainian localization (taken from the remaster) for
// The Witcher 3 prev-gen (1.32) and next-gen (4.0x). Detects the version itself.
//
//	patcher                      install (lbk-launcher runs it from the game root)
//	patcher /uninstall           uninstall (lbk-launcher passes /uninstall /SILENT /silent)
//	install.bat / install.sh     wrappers for lbk-launcher: run the patcher with /silent and
//	                             pass its "[ NN%] ..." progress lines on to the launcher
//	patcher "D:\game" --force
//
// Data lives next to it in _witcher3_ua/payload.
package main

import (
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const backupName = "_ukr_backup"
const dataDir = "_witcher3_ua"

var modNames = []string{"mod0000_UkrFont", "mod0000_UkrSubs"}

type fileRec struct{ orig, new, rel string }

// silent (/SILENT from lbk-launcher): no "press Enter" prompt.
// wrapped (/wrapped from install.bat / install.sh): errors go to stderr only, no dialog,
// because the launcher reads the wrapper's output and shows it itself.
var silent, wrapped bool

func say(format string, a ...any) { fmt.Printf(format+"\n", a...) }

// progress prints a line that lbk-launcher shows as the install progress: "[ 42%] text".
func progress(pct int, format string, a ...any) {
	fmt.Printf("[%3d%%] %s\n", pct, fmt.Sprintf(format, a...))
}

// fail: message to stderr (and a dialog on Windows when started by the launcher), exit code 1.
func fail(format string, a ...any) {
	m := fmt.Sprintf(format, a...)
	fmt.Fprintln(os.Stderr, m)
	if !wrapped {
		showError(m)
	}
	finish(1)
}

func finish(code int) {
	if interactive() && !silent {
		fmt.Print("\nНатисни Enter, щоб закрити...")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(code)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func md5File(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".ukrtmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func readLines(p string) []string {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

func isGameDir(d string) bool {
	return d != "" && exists(filepath.Join(d, "content", "content0")) && exists(filepath.Join(d, "bin"))
}

func main() {
	setupConsole()
	uninstall, force := false, false
	gameDir := ""
	for _, a := range os.Args[1:] {
		switch strings.ToLower(a) {
		case "/uninstall", "-uninstall", "--uninstall":
			uninstall = true
		case "--force", "-force", "/force":
			force = true
		case "/silent", "-silent", "--silent", "/verysilent":
			silent = true
		case "/wrapped", "--wrapped":
			wrapped = true
		default:
			gameDir = a
		}
	}
	exe, _ := os.Executable()
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	exeDir := filepath.Dir(exe)

	if gameDir == "" {
		cwd, _ := os.Getwd()
		for _, c := range []string{cwd, exeDir, filepath.Dir(exeDir)} {
			if isGameDir(c) {
				gameDir = c
				break
			}
		}
	}
	if gameDir == "" {
		if !interactive() {
			fail("Не знайшов папку Witcher 3. Поклади файли перекладу в корінь гри (поруч із bin і content).")
		}
		fmt.Print("Вкажи шлях до папки гри (там, де лежать bin і content): ")
		l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		gameDir = l
	}
	gameDir = strings.TrimRight(strings.Trim(strings.TrimSpace(gameDir), `"`), `\/`)
	if !isGameDir(gameDir) {
		fail("Це не папка Witcher 3: %s", gameDir)
	}

	here := filepath.Join(exeDir, dataDir)
	if !exists(here) {
		here = filepath.Join(gameDir, dataDir)
	}

	// --- version ---
	c0 := filepath.Join(gameDir, "content", "content0")
	if exists(filepath.Join(c0, "ua.w3strings")) || exists(filepath.Join(gameDir, "dlc-tombstones")) {
		if uninstall {
			finish(0)
		}
		fail("Це ремастер: українська там уже є офіційно, в налаштуваннях гри. Цей переклад потрібен лише для прев-ген (1.32) і некст-ген (4.0x).")
	}
	var ver, verName string
	switch {
	case exists(filepath.Join(gameDir, "bin", "x64_dx12", "witcher3.exe")):
		ver, verName = "nextgen", "некст-ген (4.0x)"
	case exists(filepath.Join(gameDir, "bin", "x64", "witcher3.exe")):
		ver, verName = "prevgen", "прев-ген (1.32)"
	default:
		fail(`Не знайшов bin\x64\witcher3.exe чи bin\x64_dx12\witcher3.exe`)
	}
	say("Гра: %s", gameDir)
	say("Версія: %s", verName)

	payloadRoot := filepath.Join(here, "payload")
	payload := filepath.Join(payloadRoot, ver)
	if !exists(filepath.Join(payload, "files.txt")) {
		fail("Немає даних перекладу (%s). Розпакуй архів повністю в корінь гри.", payload)
	}
	var list []fileRec
	for _, l := range readLines(filepath.Join(payload, "files.txt")) {
		p := strings.SplitN(l, " ", 3)
		if len(p) == 3 {
			list = append(list, fileRec{p[0], p[1], strings.TrimSpace(p[2])})
		}
	}
	backup := filepath.Join(gameDir, backupName)
	gp := func(rel string) string { return filepath.Join(gameDir, filepath.FromSlash(rel)) }
	bp := func(rel string) string { return filepath.Join(backup, filepath.FromSlash(rel)) }

	mods := filepath.Join(gameDir, "mods")
	removeVideoMods := func() {
		ents, _ := os.ReadDir(mods)
		for _, e := range ents {
			if e.IsDir() && strings.HasPrefix(e.Name(), "mod0000_UkrVideo") {
				os.RemoveAll(filepath.Join(mods, e.Name()))
				say("Видалено mods/%s", e.Name())
			}
		}
	}

	if uninstall {
		n := 0
		for i, f := range list {
			progress(90*(i+1)/len(list), "Відновлюю оригінальні файли: %d/%d", i+1, len(list))
			if md5File(gp(f.rel)) == f.orig {
				continue
			}
			if !exists(bp(f.rel)) {
				say("Немає бекапу для %s, пропускаю", f.rel)
				continue
			}
			if err := copyFile(bp(f.rel), gp(f.rel)); err != nil {
				say("Не вдалося відновити %s: %v", f.rel, err)
				continue
			}
			n++
		}
		for _, m := range modNames {
			if d := filepath.Join(mods, m); exists(d) {
				os.RemoveAll(d)
				say("Видалено mods/%s", m)
			}
		}
		removeVideoMods()
		progress(100, "Англійська повернута")
		say("Відновлено файлів: %d. Англійська повернута.", n)
		left := 0
		for _, f := range list {
			if md5File(gp(f.rel)) != f.orig {
				left++
			}
		}
		if left == 0 {
			os.RemoveAll(backup)
		}
		if ents, err := os.ReadDir(mods); err == nil && len(ents) == 0 {
			os.Remove(mods)
		}
		// Files of the translation itself; the launcher deletes the installer that is running.
		if filepath.Base(here) == dataDir && filepath.Dir(here) == gameDir {
			self := filepath.Base(exe)
			files := []string{"patcher.exe", "patcher"}
			if !wrapped { // a running wrapper is removed by itself / the launcher
				files = append(files, "install.bat", "install.sh")
			}
			for _, x := range files {
				if x != self {
					os.Remove(filepath.Join(gameDir, x))
				}
			}
			os.RemoveAll(here)
		}
		finish(0)
	}

	// --- the files must be exactly the build the translation was made for ---
	progress(0, "Перевіряю файли гри (%s)", verName)
	var todo, bad []fileRec
	for _, f := range list {
		switch md5File(gp(f.rel)) {
		case f.new:
		case f.orig:
			todo = append(todo, f)
		default:
			// already patched by another version of this translation: the original is safe in the backup
			if md5File(bp(f.rel)) == f.orig {
				todo = append(todo, f)
				continue
			}
			bad = append(bad, f)
		}
	}
	if len(bad) > 0 {
		if !force {
			var names []string
			for _, f := range bad {
				names = append(names, f.rel)
			}
			fail("Файли гри не збігаються зі збіркою, під яку зроблено переклад (%s), нічого не змінено:\n  %s\nПеревір цілісність файлів у Steam/GOG і встанови ще раз.", verName, strings.Join(names, "\n  "))
		}
		todo = append(todo, bad...)
	}
	if len(todo) == 0 {
		say("Текстові файли вже встановлені.")
	}
	for i, f := range todo {
		progress(5+25*(i+1)/len(todo), "Встановлюю текст: %d/%d", i+1, len(todo))
		if exists(gp(f.rel)) && !exists(bp(f.rel)) {
			if err := copyFile(gp(f.rel), bp(f.rel)); err != nil {
				fail("Не вдалося зробити бекап %s: %v", f.rel, err)
			}
		}
		if err := copyFile(filepath.Join(payload, filepath.FromSlash(f.rel)), gp(f.rel)); err != nil {
			fail("Не вдалося записати %s: %v", f.rel, err)
		}
		say("  %s", f.rel)
	}
	progress(32, "Встановлюю шрифт і субтитри")
	// Font (game's own Cyrillic fonts_ru in place of fonts_en) and .subs subtitles: small mods.
	for _, m := range modNames {
		for _, n := range []string{"blob0.bundle", "metadata.store"} {
			if err := copyFile(filepath.Join(payload, "mods", m, "content", n), filepath.Join(mods, m, "content", n)); err != nil {
				fail("Не вдалося записати mods/%s: %v", m, err)
			}
		}
		say("  mods/%s", m)
	}
	// Videos: English subtitles embedded in the videos become Ukrainian, the startup logo too.
	removeVideoMods()
	say("Готую відео з українськими субтитрами, це може тривати кілька хвилин...")
	if _, err := buildVideoMods(gameDir, payloadRoot, mods); err != nil {
		removeVideoMods()
		say("Не вдалося підготувати відео (%v). Текст і шрифт встановлені, у відео лишаться англійські субтитри.", err)
	}
	progress(100, "Готово")
	say("")
	say("Готово. Встановлено файлів: %d. Бекап оригіналів: %s", len(todo), backup)
	say("У грі: Налаштування > Мова > Мова тексту = English (у меню вона вже називається «Українська»).")
	say("Після оновлення гри або перевірки файлів у Steam/GOG просто запусти встановлення ще раз.")
	finish(0)
}
