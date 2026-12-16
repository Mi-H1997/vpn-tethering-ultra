set -e
cd "$1"; P=$PWD/sysroot; mkdir -p $P
export PKG_CONFIG_PATH=$P/lib/pkgconfig CFLAGS="-O2 -std=gnu17 -Wno-error -I$P/include" LDFLAGS="-L$P/lib"
for t in libmnl-1.0.5 libnfnetlink-1.0.2 libnetfilter_conntrack-1.0.9 libnetfilter_cthelper-1.0.1 libnetfilter_cttimeout-1.0.1 libnetfilter_queue-1.0.5 libtirpc-1.3.4; do
  [ -d $t ] || tar xf $t.tar.*
  (cd $t; ./configure --prefix=$P --enable-static --disable-shared $( [ $t = libtirpc-1.3.4 ] && echo --disable-gssapi ) >/dev/null; make -j8 >/dev/null; make install >/dev/null)
  echo built $t
done
tar xf conntrack-tools-1.4.8.tar.xz
cd conntrack-tools-1.4.8
./configure --prefix=$P --disable-cthelper --disable-cttimeout --disable-systemd LIBTIRPC_CFLAGS="-I$P/include/tirpc" LIBTIRPC_LIBS="-L$P/lib -ltirpc" >/dev/null
make -C src conntrack LDFLAGS="-L$P/lib -all-static" >/dev/null
file src/conntrack
