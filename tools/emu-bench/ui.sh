# usage: ui.sh dump | ui.sh tap "Text"
export MSYS_NO_PATHCONV=1
A="/f/android-sdk/platform-tools/adb.exe -s emulator-5556"
$A shell uiautomator dump /data/local/tmp/ui.xml >/dev/null 2>&1
X=$($A shell cat /data/local/tmp/ui.xml)
if [ "$1" = dump ]; then echo "$X" | python -X utf8 -I -c "
import sys,re
for m in re.finditer(r'<node [^>]*>', sys.stdin.read()):
    n=m.group(0); t=re.search(r' text=\"([^\"]*)\"',n).group(1); d=re.search(r'content-desc=\"([^\"]*)\"',n).group(1); b=re.search(r'bounds=\"([^\"]*)\"',n).group(1); c='C' if 'clickable=\"true\"' in n else ' '
    if t or d: print(c,b,repr(t),repr(d))
"; exit; fi
xy=$(echo "$X" | python -X utf8 -I -c "
import sys,re
s=sys.argv[1]
for m in re.finditer(r'<node [^>]*>', sys.stdin.read()):
    n=m.group(0)
    if ('text=\"%s\"'%s) in n or ('content-desc=\"%s\"'%s) in n:
        a=list(map(int,re.findall(r'\d+',re.search(r'bounds=\"([^\"]*)\"',n).group(1)))); print((a[0]+a[2])//2,(a[1]+a[3])//2); break
" "$2")
[ -n "$xy" ] && { $A shell input tap $xy; echo "tapped $2 at $xy"; } || echo "not found: $2"
