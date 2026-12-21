#!/usr/bin/env python3
"""Membuat docs/PARITAS.md: peta halaman, rute API dan fitur arvemart-nextjs
ke arvemart-go.

Pemakaian (dari akar repo):
    python3 scripts/paritas.py /jalan/ke/arvemart-nextjs

Daftar Next dibaca langsung dari kode (app/**/page.*, app/api/**/route.ts
per method yang diekspor, lib/*.ts, storage/app/wa-engine). Daftar rute Go
dibaca dari `go run . route:list`. Status dan catatan yang ditulis tangan
ada di scripts/paritas-catatan.tsv (kolom: kunci, status, go, catatan);
kunci yang tidak punya catatan diberi status otomatis: "sama" bila rute
dengan method dan path yang sama ada di Go, selain itu "belum".
"""
import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def next_url(rel):
    """app/(user)/history/[orderid]/page.jsx -> /history/{orderid}"""
    parts = []
    for p in rel.split("/")[1:-1]:
        if p.startswith("(") and p.endswith(")"):
            continue
        m = re.fullmatch(r"\[\[?\.\.\.(\w+)\]?\]", p)
        if m:
            parts.append("{" + m.group(1) + "...}")
            continue
        m = re.fullmatch(r"\[(\w+)\]", p)
        parts.append("{" + m.group(1) + "}" if m else p)
    return "/" + "/".join(parts)


def norm(path):
    """Samakan nama parameter: /a/{slug}/b -> /a/{}/b"""
    return re.sub(r"\{[^}]+\}", "{}", path.rstrip("/") or "/")


def scan_next(nx):
    pages, apis, libs = [], [], []
    for d, _, files in os.walk(os.path.join(nx, "app")):
        for f in files:
            rel = os.path.relpath(os.path.join(d, f), nx)
            if re.fullmatch(r"page\.(jsx|tsx|js|ts)", f):
                pages.append((next_url(rel), rel))
            elif re.fullmatch(r"route\.(ts|js)", f):
                src = open(os.path.join(d, f), encoding="utf-8").read()
                methods = re.findall(r"export\s+(?:async\s+)?function\s+(GET|POST|PUT|PATCH|DELETE)\b", src)
                methods += re.findall(r"export\s+const\s+(GET|POST|PUT|PATCH|DELETE)\b", src)
                for m in sorted(set(methods)):
                    apis.append((m, next_url(rel), rel))
    for f in sorted(os.listdir(os.path.join(nx, "lib"))):
        if f.endswith((".ts", ".tsx", ".jsx", ".js")):
            libs.append("lib/" + f)
    for extra in ["instrumentation.ts", "middleware.ts"]:
        if os.path.exists(os.path.join(nx, extra)):
            libs.append(extra)
    wa = os.path.join(nx, "storage", "app", "wa-engine")
    if os.path.isdir(wa):
        for d, _, files in os.walk(wa):
            if "node_modules" in d:
                continue
            for f in files:
                if f.endswith((".js", ".ts", ".mjs", ".cjs")):
                    libs.append(os.path.relpath(os.path.join(d, f), nx))
    return sorted(pages), sorted(apis, key=lambda x: (x[1], x[0])), libs


def go_routes():
    env = dict(os.environ, DB_CONNECTION="", LOG_LEVEL="error",
               APP_KEY="base64:" + "A" * 43 + "=")
    out = subprocess.run(["go", "run", ".", "route:list"], cwd=ROOT, env=env,
                         capture_output=True, text=True, check=True).stdout
    routes = {}
    for line in out.splitlines()[1:]:
        f = line.split()
        if len(f) >= 2:
            routes.setdefault((f[0], norm(f[1])), f[1])
    return routes


def notes():
    out = {}
    path = os.path.join(ROOT, "scripts", "paritas-catatan.tsv")
    for line in open(path, encoding="utf-8"):
        line = line.rstrip("\n")
        if not line or line.startswith("#"):
            continue
        cols = (line.split("\t") + ["", "", "", ""])[:4]
        out[cols[0]] = cols[1:]
    return out


def main():
    nx = sys.argv[1]
    pages, apis, libs = scan_next(nx)
    routes = go_routes()
    cat = notes()
    used = set()
    count = {"sama": 0, "sengaja berbeda": 0, "belum": 0}
    rows = {"halaman": [], "api": [], "fitur": []}

    def status(key, auto_go):
        used.add(key)
        if key in cat:
            st, go, note = cat[key]
            return st, go or auto_go or "-", note
        if auto_go:
            return "sama", auto_go, ""
        return "belum", "-", ""

    for url, rel in pages:
        g = routes.get(("GET", norm(url)))
        st, go, note = status("PAGE " + url, ("GET " + g) if g else "")
        count[st] += 1
        rows["halaman"].append((url, rel, st, go, note))
    for m, url, rel in apis:
        g = routes.get((m, norm(url)))
        st, go, note = status(m + " " + url, (m + " " + g) if g else "")
        count[st] += 1
        rows["api"].append((m + " " + url, rel, st, go, note))
    for rel in libs:
        st, go, note = status("LIB " + rel, "")
        count[st] += 1
        rows["fitur"].append((rel, rel, st, go, note))
    unknown = sorted(k for k in cat if k not in used)

    w = []
    w.append("# Paritas arvemart-nextjs dan arvemart-go\n")
    w.append("Dibuat oleh `python3 scripts/paritas.py <repo-next>` dari kode kedua repo; catatan tangan di `scripts/paritas-catatan.tsv`. Jangan ubah file ini langsung.\n")
    w.append("""Arti status: **sama** = halaman/rute dengan method dan path yang sama ada di arvemart-go dan perilakunya disamakan (bentuk JSON, pesan, validasi); **sengaja berbeda** = ada padanannya tetapi berbeda demi keamanan atau karena teknologinya diganti (alasan di kolom catatan); **belum** = belum ada padanannya.

Perilaku yang dibandingkan dan diuji (selain keberadaan rute):

- Bentuk JSON (kunci dan tipe: angka DECIMAL sebagai angka, boolean, kolom JSON sebagai objek) untuk API katalog, transaksi, riwayat dan admin: `TestCatalogAPIShapes`, `TestCreateTransactionAPI`, `TestHistoryOnlyOwnAndPublicCheckHidesPrivateData`, tes admin `admin_*_test.go`, `konten_test.go`.
- Pesan galat yang dilihat pengguna (voucher, checkout, retry nomor, kedaluwarsa, validasi admin): `TestVoucherValidateAndUse`, `TestRetryWithNumberAndExpire`, `TestAdminCategoriesFaqVouchersCRUD`, `TestAdminProvidersAndPaymentMethods`.
- Rumus harga, biaya metode (flat/percentage/mixed), biaya aplikasi, margin dan voucher: `TestMarginRulesAndRecalc`, `TestVoucherValidateAndUse`, `TestBuyFromServicePage`.
- Status bawaan transaksi baru (`pending`/`pending`), aturan cut off, retry dan backoff: `TestCutoffRules`, `TestWebhookVIPErrorRetriesThenRefunds`.
- Isi pesan WA (pending, sukses, sebagian, gagal ke admin) dan Telegram: `app/services/wa/wa_test.go`, `TestWebhookIpaymuToVIP`.
- Isi email verifikasi dan reset, hash bcrypt lama: `TestRegisterVerifyLogin`, `TestResetPassword`, `TestLegacyBcryptHash`, `TestOldBcryptHashesCanLogin`.
""")
    w.append("| Status | Jumlah |\n|---|---|")
    for k in ["sama", "sengaja berbeda", "belum"]:
        w.append(f"| {k} | {count[k]} |")
    w.append(f"| **total** | {sum(count.values())} |\n")
    titles = {"halaman": "Halaman (`app/**/page.*`)", "api": "Rute API (`app/api/**/route.ts`, per method)",
              "fitur": "Fitur (`lib/*`, job, websocket, middleware, WA engine)"}
    for key in ["halaman", "api", "fitur"]:
        w.append(f"## {titles[key]}\n")
        w.append("| Next | File Next | Status | Go | Catatan |\n|---|---|---|---|---|")
        for a, rel, st, go, note in rows[key]:
            w.append(f"| `{a}` | {rel} | {st} | {go} | {note} |")
        w.append("")
    if unknown:
        w.append("## Catatan tanpa pasangan di Next\n")
        for k in unknown:
            w.append(f"- `{k}`")
    open(os.path.join(ROOT, "docs", "PARITAS.md"), "w", encoding="utf-8").write("\n".join(w) + "\n")
    print(count)
    for key in ["halaman", "api", "fitur"]:
        for a, rel, st, go, note in rows[key]:
            if st == "belum":
                print("BELUM", a)


if __name__ == "__main__":
    main()
