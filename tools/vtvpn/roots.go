package main

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"

	"golang.org/x/crypto/x509roots/fallback/bundle"
)

// roots — корни Android и список Mozilla в бинарнике: на Android 8 нет части нынешних корней
func roots() *x509.CertPool {
	p := x509.NewCertPool()
	for _, d := range []string{"/apex/com.android.conscrypt/cacerts", "/system/etc/security/cacerts"} {
		l, _ := filepath.Glob(d + "/*.0")
		for _, f := range l {
			if b, err := os.ReadFile(f); err == nil {
				p.AppendCertsFromPEM(b)
			}
		}
	}
	for r := range bundle.Roots() {
		if c, err := x509.ParseCertificate(r.Certificate); err == nil && r.Constraint == nil {
			p.AddCert(c)
		}
	}
	return p
}

// caFile — те же корни Mozilla файлом для ядра; пишется один раз на версию
func caFile() string {
	p := filepath.Join(dataDir, "ca-"+version+".pem")
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		return p
	}
	old, _ := filepath.Glob(filepath.Join(dataDir, "ca-*.pem"))
	for _, f := range old {
		os.Remove(f)
	}
	var b bytes.Buffer
	for r := range bundle.Roots() {
		if r.Constraint == nil {
			pem.Encode(&b, &pem.Block{Type: "CERTIFICATE", Bytes: r.Certificate})
		}
	}
	os.MkdirAll(dataDir, 0o700)
	writeFile(p, b.Bytes())
	return p
}
