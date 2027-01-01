#!/usr/bin/env bash
# Menjalankan satu bagian dari tes -race, supaya CI bisa mengerjakannya paralel.
# Pakai: bash scripts/tes-bagian.sh BAGIAN JUMLAH   (mis. 1 5)
#
# Tes paket utama dibagi bergiliran menurut daftar dari `go test -list`, jadi tes
# baru otomatis masuk ke salah satu bagian. Paket lain ikut di bagian 1.
set -euo pipefail

bagian=${1:?bagian ke berapa}
jumlah=${2:?jumlah bagian}
[ "$bagian" -ge 1 ] && [ "$bagian" -le "$jumlah" ] || { echo "bagian harus 1..$jumlah" >&2; exit 2; }

daftar=$(go test -race -list . . | grep -E '^(Test|Example|Fuzz)')
pilih=$(awk -v b="$bagian" -v n="$jumlah" '(NR-1) % n == b-1' <<<"$daftar")
echo "Bagian $bagian/$jumlah: $(grep -c . <<<"$pilih") dari $(grep -c . <<<"$daftar") tes paket utama"

# Tes dengan -race sudah mendekati batas bawaan 10 menit per paket.
go test -race -count=1 -timeout 20m -run "^($(paste -sd'|' <<<"$pilih"))\$" .

if [ "$bagian" -eq 1 ]; then
	utama=$(go list -m)
	lain=$(go list ./... | grep -vxF "$utama")
	# shellcheck disable=SC2086
	go test -race -count=1 $lain
fi
