#!/usr/bin/env python3
"""Uji migrasi di database lama buatan arvemart-nextjs.

Membuat tabel persis seperti lib/schema.ts (MySQL/MariaDB) atau
lib/schema-pg.ts (PostgreSQL) di database KOSONG, menghapus beberapa kolom
yang baru ditambah lib/migrate.ts (seperti database Next versi lama), mengisi
data contoh, lalu menjalankan `go run . migrate` dua kali dan memeriksa:
kolom yang hilang ditambah, tabel baru dibuat, index baru ada, dan data lama
tetap utuh.

Pemakaian (dari akar repo, database harus kosong):
  python3 scripts/uji-skema-lama.py <repo-next> mysql \
      "root:pass@tcp(127.0.0.1:3306)/uji?parseTime=true" \
      "mysql -h127.0.0.1 -uroot -ppass uji -N -B -e"
  python3 scripts/uji-skema-lama.py <repo-next> postgres \
      "postgres://postgres@127.0.0.1:5432/uji?sslmode=disable" \
      "psql -h 127.0.0.1 -U postgres -d uji -tA -v ON_ERROR_STOP=1 -c"
"""
import os
import re
import shlex
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Kolom yang ditambah lib/migrate.ts (tidak ada di database Next lama).
DROPPED = [
    ("products", "min_quantity"), ("products", "max_quantity"), ("products", "multi"),
    ("products", "description"), ("transactions", "quantity"), ("transactions", "partial_count"),
    ("transactions", "partial_remain"), ("transactions", "partial_notified_at"),
    ("providers", "display_name"),
]
# bcryptjs (Next) menghasilkan $2a$/$2b$; ini hash "rahasia123".
HASH = "$2a$12$gwCWr9sbfC87zOHXepRhyeg80DKakZa4gVOgbcgVXoSU6BSQ6Kt2m"


def sql(cli, stmt):
    out = subprocess.run(shlex.split(cli) + [stmt], capture_output=True, text=True)
    if out.returncode != 0:
        raise SystemExit(f"SQL gagal: {stmt[:120]}\n{out.stderr}")
    return out.stdout.strip()


def statements(nx, kind):
    src = open(os.path.join(nx, "lib", "schema.ts" if kind == "mysql" else "schema-pg.ts"), encoding="utf-8").read()
    out = []
    # template literal TypeScript; \` di dalamnya adalah backtick SQL
    for m in re.finditer(r"`((?:CREATE (?:TABLE|INDEX|UNIQUE INDEX|OR REPLACE FUNCTION))(?:\\.|[^`\\])*)`", src):
        out.append(m.group(1).replace("\\`", "`"))
    return out


def main():
    nx, kind, dsn, cli = sys.argv[1:5]
    q = (lambda c: f"`{c}`") if kind == "mysql" else (lambda c: f'"{c}"')
    stmts = statements(nx, kind)
    print(f"{len(stmts)} perintah dari skema Next")
    for st in stmts:
        sql(cli, st)
    for table, col in DROPPED:
        try:
            sql(cli, f"ALTER TABLE {table} DROP COLUMN {q(col)}")
        except SystemExit:
            pass  # tabel belum ada di skema lama (dibuat migrate.ts)
    # Data lama (waktu WIB seperti Next di MySQL).
    sql(cli, f"INSERT INTO users (name, email, no_hp, password, role, is_active, email_verified, created_at, updated_at) VALUES ('Budi Lama', 'lama@contoh.id', '0812', '{HASH}', 'user', TRUE, TRUE, '2026-01-02 10:00:00', '2026-01-02 10:00:00')")
    sql(cli, "INSERT INTO categories (name, is_active) VALUES ('Games', TRUE)")
    cat = sql(cli, "SELECT id FROM categories WHERE name = 'Games'")
    sql(cli, f"INSERT INTO services (name, slug, category_id, customer_no_format, field1_label, field1_placeholder, is_active) VALUES ('Mobile Legends', 'mobile-legends', {cat}, 'satu_input', 'User ID', 'ID', TRUE)")
    sql(cli, "INSERT INTO products (product_name, product_type, category, brand, type, seller_name, price, selling_price, admin, commission, buyer_sku_code, buyer_product_status, seller_product_status, unlimited_stock, stock, start_cut_off, end_cut_off, slug) VALUES ('86 Diamonds', 'prepaid', 'Diamond', 'MOBILE LEGENDS', 'Umum', 'VIPayment', 19000, 20000, 0, 0, 'ML86', TRUE, TRUE, TRUE, '0', '00:00', '00:00', 'mobile-legends')")
    sql(cli, "INSERT INTO transactions (customer_no, buyer_sku_code, order_id, gross_amount, selling_price, purchase_price, payment_status, digiflazz_status, wa_pembeli, created_at, updated_at) VALUES ('123456', 'ML86', 'ORD-LAMA-1', 21140, 20000, 19000, 'settlement', 'success', '0812', '2026-01-02 10:05:00', '2026-01-02 10:06:00')")
    before = {t: sql(cli, f"SELECT COUNT(*) FROM {t}") for t in ["users", "categories", "services", "products", "transactions"]}

    env = dict(os.environ, DB_CONNECTION=kind, DB_DSN=dsn, APP_KEY="base64:q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=", APP_DEBUG="false", LOG_LEVEL="error", APP_ENV="production")
    for i in range(2):  # kedua kali: tidak ada yang berubah, tidak galat
        r = subprocess.run(["go", "run", ".", "migrate"], cwd=ROOT, env=env, capture_output=True, text=True)
        if r.returncode != 0:
            raise SystemExit(f"migrate ke-{i+1} gagal:\n{r.stdout}\n{r.stderr}")

    col_q = ("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = '{t}' AND column_name = '{c}'"
             if kind == "mysql" else
             "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = '{t}' AND column_name = '{c}'")
    fail = []
    for table, col in DROPPED:
        if sql(cli, col_q.format(t=table, c=col)) != "1":
            fail.append(f"kolom {table}.{col} tidak ditambah")
    for t in ["product_margins", "provider_categories", "providers", "schedule_locks"]:
        try:
            sql(cli, f"SELECT COUNT(*) FROM {t}")
        except SystemExit:
            fail.append(f"tabel {t} tidak dibuat")
    idx_q = ("SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema = DATABASE() AND index_name = '{i}'"
             if kind == "mysql" else "SELECT COUNT(*) FROM pg_indexes WHERE indexname = '{i}'")
    for ix in ["idx_products_slug", "idx_transactions_provider_trx_id", "idx_transactions_next_retry_at", "idx_transactions_created_at"]:
        if sql(cli, idx_q.format(i=ix)) == "0":
            fail.append(f"index {ix} tidak dibuat")
    after = {t: sql(cli, f"SELECT COUNT(*) FROM {t}") for t in before}
    if after != before:
        fail.append(f"jumlah baris berubah: {before} -> {after}")
    checks = {
        "SELECT password FROM users WHERE email = 'lama@contoh.id'": HASH,
        "SELECT gross_amount FROM transactions WHERE order_id = 'ORD-LAMA-1'": None,
        "SELECT quantity FROM transactions WHERE order_id = 'ORD-LAMA-1'": "1",
        "SELECT min_quantity FROM products WHERE buyer_sku_code = 'ML86'": "1",
        "SELECT slug FROM products WHERE buyer_sku_code = 'ML86'": "mobile-legends",
        "SELECT COUNT(*) FROM profil_aplikasis": "1",
        "SELECT COUNT(*) FROM providers": "1",
    }
    for stmt, want in checks.items():
        got = sql(cli, stmt)
        if want is not None and got != want:
            fail.append(f"{stmt} = {got!r}, ingin {want!r}")
        if want is None and not got.startswith("21140"):
            fail.append(f"{stmt} = {got!r}")
    # Waktu lama WIB dipindah ke UTC sekali (docs/RILIS.md).
    r = subprocess.run(["go", "run", ".", "time:utc", "--from=+07:00", "--yes"], cwd=ROOT, env=env, capture_output=True, text=True)
    if r.returncode != 0:
        fail.append(f"time:utc gagal: {r.stdout} {r.stderr}")
    else:
        for col, want in [("created_at", "2026-01-02 03:05:00"), ("updated_at", "2026-01-02 03:06:00")]:
            got = sql(cli, f"SELECT {col} FROM transactions WHERE order_id = 'ORD-LAMA-1'")
            if not got.startswith(want):
                fail.append(f"time:utc: transactions.{col} = {got!r}, ingin {want}")
    if fail:
        print("GAGAL:")
        for f in fail:
            print(" -", f)
        sys.exit(1)
    print("OK: kolom lama ditambah, tabel dan index baru dibuat, data tetap utuh, migrasi bisa diulang, time:utc memindah WIB ke UTC")


if __name__ == "__main__":
    main()
