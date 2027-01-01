# методы моста зовёт страница по имени
-keepclassmembers class io.fennec.nativevpn.KsuBridge {
    @android.webkit.JavascriptInterface <methods>;
}
-keepclassmembers class io.fennec.nativevpn.LoginActivity$Channel {
    @android.webkit.JavascriptInterface <methods>;
}
