# vpn.sh on|off — переключить sing-box через его экран
export MSYS_NO_PATHCONV=1
A="/f/android-sdk/platform-tools/adb.exe -s emulator-5556"
$A shell am start -n io.nekohasekai.sfa/.ui.MainActivity >/dev/null 2>&1 || $A shell monkey -p io.nekohasekai.sfa 1 >/dev/null 2>&1
sleep 2
if [ "$1" = off ]; then sh "$(dirname "$0")/ui.sh" tap Stop; else sh "$(dirname "$0")/ui.sh" tap Start; fi
