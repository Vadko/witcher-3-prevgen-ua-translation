#!/bin/sh
# LBK Launcher: runs the patcher; its "[ N%] text" lines are the install progress.
# --uninstall - remove the translation.
d=$(cd "$(dirname "$0")" && pwd)
chmod +x "$d/patcher" 2>/dev/null
"$d/patcher" /wrapped "$@"
rc=$?
case " $* " in *[Uu][Nn][Ii][Nn][Ss][Tt][Aa][Ll][Ll]*) rm -f "$d/patcher" "$d/patcher.exe" "$d/install.bat" ;; esac
exit $rc
