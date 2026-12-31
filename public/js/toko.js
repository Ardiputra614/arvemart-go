/* ARVEMART: perilaku kecil halaman toko tanpa library. Semua halaman tetap
   jalan tanpa JavaScript; file ini menambah pencarian langsung, hitung total,
   cek voucher/PLN, carousel, status realtime (SSE) dan hitung mundur.
   Halaman berpindah tanpa muat ulang ({{arves_navigate}}), jadi setiap
   pemasangan per halaman harus lewat pasang() dan timer atau SSE-nya
   didaftarkan ke saatPergi(). */
(function () {
  "use strict";
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var csrf = function () { var m = $('meta[name="csrf-token"]'); return m ? m.content : ""; };
  var rupiah = function (n) { return "Rp " + Math.round(Number(n) || 0).toLocaleString("id-ID"); };

  var pembersih = [];
  function saatPergi(fn) { pembersih.push(fn); }

  function toast(msg, kind) {
    var box = $("#toast");
    if (!box || !msg) return;
    var el = document.createElement("div");
    el.className = "toast " + (kind === "err" ? "toast-err" : kind === "info" ? "toast-info" : "toast-ok");
    el.textContent = msg;
    box.appendChild(el);
    setTimeout(function () { el.remove(); }, 3000);
  }

  function post(url, body) {
    return fetch(url, {
      method: "POST", credentials: "same-origin",
      headers: { "Content-Type": "application/json", "Accept": "application/json", "X-CSRF-Token": csrf() },
      body: JSON.stringify(body || {})
    }).then(function (r) { return r.json().catch(function () { return {}; }).then(function (j) { j.__status = r.status; return j; }); });
  }

  // ---- pencarian layanan di header ----
  function setupSearch(root) {
    var input = $("[data-search-input]", root), box = $("[data-search-results]", root);
    if (!input || !box) return;
    var timer, last = "";
    function render(items, q) {
      box.innerHTML = "";
      if (!q) { box.classList.add("hidden"); return; }
      box.classList.remove("hidden");
      if (!items.length) { box.innerHTML = '<div class="p-4 text-sm text-gray-400">Tidak ditemukan</div>'; return; }
      items.forEach(function (it) {
        var a = document.createElement("a");
        a.className = "search-item";
        a.href = "/" + encodeURIComponent(it.slug) + (String(it.category_name || "").toLowerCase() === "pascabayar" ? "/pascabayar" : "");
        if (it.logo) { var img = document.createElement("img"); img.src = it.logo; img.alt = ""; img.className = "h-10 w-10 rounded object-cover"; a.appendChild(img); }
        var s = document.createElement("span"); s.textContent = it.name; a.appendChild(s);
        box.appendChild(a);
      });
    }
    saatPergi(function () { clearTimeout(timer); });
    input.addEventListener("input", function () {
      var q = input.value.trim();
      clearTimeout(timer);
      if (!q) { render([], ""); return; }
      timer = setTimeout(function () {
        last = q;
        box.classList.remove("hidden");
        box.innerHTML = '<div class="p-4 text-sm text-gray-400">Loading...</div>';
        fetch("/api/services/search?q=" + encodeURIComponent(q)).then(function (r) { return r.json(); })
          .then(function (j) { if (q === last) render(j.data || [], q); }).catch(function () { render([], q); });
      }, 300);
    });
  }

  // Klik di luar kotak pencarian menutup hasilnya.
  document.addEventListener("click", function (e) {
    $$("[data-search]").forEach(function (root) {
      var box = $("[data-search-results]", root);
      if (box && root.id !== "mobile-search" && !root.contains(e.target)) box.classList.add("hidden");
    });
  });

  // ---- daftar harga: saran dari server, produk dimuat saat dibutuhkan ----
  function setupHarga(page) {
    var form = $("[data-harga-form]", page), input = $("[data-harga-cari]", page);
    var kotak = $("[data-harga-saran]", page), kosong = $("[data-harga-kosong]", page);
    if (!form || !input || !kotak) return;
    var kartu = $$("[data-harga-kartu]", page);
    var timer, batal, saran = [], aktif = -1, untuk = null;

    function ambil(url, signal) {
      return fetch(url, { credentials: "same-origin", signal: signal }).then(function (r) {
        return r.ok ? r.text() : Promise.reject(new Error(r.status));
      });
    }

    // Produk satu kartu diambil sekali; gagal boleh dicoba lagi.
    function muat(k) {
      var isi = $("[data-harga-isi]", k);
      if (isi.hasAttribute("data-penuh")) return Promise.resolve();
      if (!k.janji) {
        isi.innerHTML = '<p class="m-0 border-t border-line px-4 py-3 text-center text-sm text-gray-400">Memuat...</p>';
        k.janji = ambil(isi.dataset.src).then(function (html) {
          isi.innerHTML = html;
          isi.setAttribute("data-penuh", "");
        }).catch(function () {
          isi.innerHTML = '<p class="m-0 border-t border-line px-4 py-3 text-center text-sm text-gray-400">Gagal memuat. Tutup lalu buka lagi.</p>';
        }).then(function () { k.janji = null; });
      }
      return k.janji;
    }
    kartu.forEach(function (k) {
      $("summary", k).addEventListener("click", function () { if (!k.open) muat(k); });
    });

    var dipilih = null;
    function tampilSemua() {
      if (dipilih) { dipilih.open = false; dipilih.classList.remove("md:col-span-2"); }
      dipilih = null;
      kartu.forEach(function (k) { k.hidden = false; });
      kosong.hidden = true;
    }

    function tutup() {
      kotak.hidden = true;
      input.setAttribute("aria-expanded", "false");
    }
    function bukaSaran() {
      kotak.hidden = false;
      input.setAttribute("aria-expanded", "true");
    }
    function tandai(n) {
      aktif = saran.length ? (n + saran.length) % saran.length : -1;
      saran.forEach(function (b, i) {
        b.classList.toggle("bg-gray-700", i === aktif);
        b.setAttribute("aria-selected", i === aktif);
      });
    }
    function pesan(teks) {
      saran = []; aktif = -1;
      kotak.innerHTML = "";
      var p = document.createElement("div");
      p.className = "p-4 text-sm text-gray-400";
      p.textContent = teks;
      kotak.appendChild(p);
      bukaSaran();
    }
    function berhenti() {
      clearTimeout(timer);
      if (batal) batal.abort();
      batal = null;
    }

    function cari(q) {
      berhenti();
      var ini = batal = new AbortController();
      return ambil(kotak.dataset.src + "?q=" + encodeURIComponent(q), ini.signal).then(function (html) {
        if (ini !== batal) return;
        kotak.innerHTML = html;
        untuk = q;
        saran = $$("[data-saran]", kotak);
        tandai(0);
        bukaSaran();
      }).catch(function () {
        if (ini === batal) { untuk = null; pesan("Gagal mencari, coba lagi"); }
      });
    }

    // Hanya kartu layanan yang dipilih yang ditampilkan dan dimuat.
    function pilih(tombol) {
      var slug = tombol.dataset.saran, produk = tombol.dataset.produk;
      var k = kartu.filter(function (x) { return x.dataset.slug === slug; })[0];
      if (!k) { location.assign(form.getAttribute("action") + "?q=" + encodeURIComponent(input.value)); return; }
      berhenti();
      tutup();
      input.value = produk || tombol.dataset.nama;
      untuk = null;
      tampilSemua();
      kartu.forEach(function (x) { x.hidden = x !== k; if (x !== k) x.open = false; });
      dipilih = k;
      k.classList.add("md:col-span-2");
      k.open = true;
      input.blur();
      muat(k).then(function () {
        var tanda = null;
        $$("[data-harga-baris]", k).forEach(function (b) {
          var kena = !!produk && !tanda && $("[data-harga-produk]", b).textContent === produk;
          b.classList.toggle("bg-gray-700", kena);
          if (kena) tanda = b;
        });
        if (tanda && dipilih === k) tanda.scrollIntoView({ block: "center" });
      });
    }

    input.addEventListener("input", function () {
      berhenti();
      var q = input.value.trim();
      tampilSemua();
      if (!q) { untuk = null; tutup(); return; }
      timer = setTimeout(function () { cari(q); }, 200);
    });
    input.addEventListener("focus", function () { if (untuk !== null && untuk === input.value.trim()) bukaSaran(); });
    input.addEventListener("blur", tutup);
    input.addEventListener("keydown", function (e) {
      if (e.key === "Escape") { tutup(); e.preventDefault(); return; }
      if ((e.key === "ArrowDown" || e.key === "ArrowUp") && !kotak.hidden && saran.length) {
        e.preventDefault();
        tandai(aktif + (e.key === "ArrowDown" ? 1 : -1));
      }
    });
    // Fokus tetap di kotak cari saat saran ditekan, supaya daftarnya tidak
    // tertutup sebelum kliknya sampai.
    kotak.addEventListener("mousedown", function (e) { e.preventDefault(); });
    kotak.addEventListener("click", function (e) {
      var b = e.target.closest("[data-saran]");
      if (b) pilih(b);
    });
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var q = input.value.trim();
      if (!q) return;
      if (untuk === q && saran[aktif]) { pilih(saran[aktif]); return; }
      cari(q).then(function () { if (untuk === q && saran[0]) pilih(saran[0]); });
    });
    saatPergi(berhenti);
  }

  // ---- carousel banner ----
  function setupCarousel(el) {
    var slides = $$("[data-slide]", el), dots = $$("[data-dot]", el), i = 0;
    if (slides.length < 2) return;
    function show(n) {
      i = n;
      slides.forEach(function (s, k) { s.classList.toggle("opacity-100", k === i); s.classList.toggle("z-10", k === i); s.classList.toggle("opacity-0", k !== i); s.classList.toggle("z-0", k !== i); });
      dots.forEach(function (d, k) { d.classList.toggle("w-4", k === i); d.classList.toggle("bg-white", k === i); d.classList.toggle("w-2", k !== i); d.classList.toggle("bg-white/50", k !== i); });
    }
    dots.forEach(function (d, k) { d.addEventListener("click", function () { show(k); }); });
    var putar = setInterval(function () { show((i + 1) % slides.length); }, 5000);
    saatPergi(function () { clearInterval(putar); });
  }

  // ---- halaman layanan ----
  function setupService(page) {
    var form = $("[data-order-form]", page);
    if (!form) return;
    var appFee = Number(page.dataset.appFee) || 0, isPasca = page.dataset.pasca === "1", isPLN = page.dataset.pln === "1", dual = page.dataset.dual === "1";
    var billOnly = page.dataset.billOnly === "1", billClosed = page.dataset.billClosed === "1";
    var isHP = page.dataset.hp === "1";
    var f1 = $('[data-field="1"]', form), f2 = $('[data-field="2"]', form);
    var qtyBox = $("[data-quantity]", form), qtyInput = $("[data-qty-input]", form);
    var vInput = $("[data-voucher-input]", form), vApply = $("[data-voucher-apply]", form), vRemove = $("[data-voucher-remove]", form);
    var discount = 0, plnName = "", nick = "", minQ = 1, maxQ = 1;
    var bill = null; // hasil cek tagihan untuk produk dan nomor yang sedang dipilih
    var scrollTo = function (el) { if (el) window.scrollTo({ top: el.getBoundingClientRect().top + window.scrollY - 120, behavior: "smooth" }); };

    // tombol Topup/Keterangan di HP
    var toggle = $("[data-view-toggle]", page);
    if (toggle) {
      toggle.hidden = false;
      var view = function (v) {
        $$("[data-view-panel]", page).forEach(function (p) { p.classList.toggle("hidden", p.dataset.viewPanel !== v); if (p.dataset.viewPanel === "topup") p.classList.toggle("md:block", true); if (p.dataset.viewPanel === "info") p.classList.add("md:hidden"); });
        $$("[data-view]", toggle).forEach(function (b) { b.classList.toggle("seg-on", b.dataset.view === v); });
      };
      $$("[data-view]", toggle).forEach(function (b) { b.addEventListener("click", function () { view(b.dataset.view); }); });
      view("topup");
    }

    // tab kategori produk
    var tabs = $$("[data-tab]", form);
    var showTab = function (key) {
      tabs.forEach(function (t) { t.classList.toggle("chip-on", t.dataset.tab === key); t.classList.toggle("chip-off", t.dataset.tab !== key); });
      $$("[data-tab-panel]", form).forEach(function (p) { p.hidden = p.dataset.tabPanel !== key; });
    };
    tabs.forEach(function (t) { t.addEventListener("click", function () { showTab(t.dataset.tab); }); });
    // Keterangan nominal terpilih, di bilah bawah dan Konfirmasi Pembayaran.
    // Tombol "Selengkapnya" hanya bila teksnya terpotong.
    var catatan = $$("[data-note]", form).map(function (box) {
      var d = $("[data-desc]", box), more = $("[data-desc-toggle]", box);
      var cek = function () { if (!d.classList.contains("desc-open")) more.hidden = d.scrollHeight <= d.clientHeight + 1; };
      var buka = function (open) {
        d.classList.toggle("desc-open", open);
        more.textContent = open ? "Tutup" : "Selengkapnya";
        more.setAttribute("aria-expanded", open);
      };
      more.addEventListener("click", function () { buka(!d.classList.contains("desc-open")); });
      if (window.ResizeObserver) new ResizeObserver(cek).observe(d);
      return function (p) {
        var teks = (p && p.dataset.noteText) || "";
        box.hidden = !teks;
        if (d.textContent !== teks) { d.textContent = teks; buka(false); }
        cek();
      };
    });
    // Tombol bantuan naik mengikuti tinggi bilah bawah.
    var bilah = $("[data-orderbar]", form);
    if (bilah && window.ResizeObserver) new ResizeObserver(function () {
      if (bilah.offsetHeight) document.documentElement.style.setProperty("--orderbar", bilah.offsetHeight + "px");
    }).observe(bilah);

    // Kode negara WhatsApp: bendera dan nama negara disusun dari kode ISO.
    var wa = $("[data-wa]", form);
    if (wa) {
      var KODE = "AF93 AX358 AL355 DZ213 AS1 AD376 AO244 AI1 AG1 AR54 AM374 AW297 AU61 AT43 AZ994 BS1 BH973 BD880 BB1 BY375 BE32 BZ501 BJ229 BM1 BT975 BO591 BA387 BW267 BR55 BN673 BG359 BF226 BI257 KH855 CM237 CA1 CV238 KY1 CF236 TD235 CL56 CN86 CO57 KM269 CG242 CD243 CK682 CR506 CI225 HR385 CU53 CW599 CY357 CZ420 DK45 DJ253 DM1 DO1 EC593 EG20 SV503 GQ240 ER291 EE372 SZ268 ET251 FK500 FO298 FJ679 FI358 FR33 GF594 PF689 GA241 GM220 GE995 DE49 GH233 GI350 GR30 GL299 GD1 GP590 GU1 GT502 GN224 GW245 GY592 HT509 HN504 HK852 HU36 IS354 IN91 ID62 IR98 IQ964 IE353 IL972 IT39 JM1 JP81 JO962 KZ7 KE254 KI686 KW965 KG996 LA856 LV371 LB961 LS266 LR231 LY218 LI423 LT370 LU352 MO853 MG261 MW265 MY60 MV960 ML223 MT356 MH692 MQ596 MR222 MU230 MX52 FM691 MD373 MC377 MN976 ME382 MS1 MA212 MZ258 MM95 NA264 NR674 NP977 NL31 NC687 NZ64 NI505 NE227 NG234 NU683 KP850 MK389 MP1 NO47 OM968 PK92 PW680 PS970 PA507 PG675 PY595 PE51 PH63 PL48 PT351 PR1 QA974 RE262 RO40 RU7 RW250 KN1 LC1 VC1 WS685 SM378 ST239 SA966 SN221 RS381 SC248 SL232 SG65 SK421 SI386 SB677 SO252 ZA27 KR82 SS211 ES34 LK94 SD249 SR597 SE46 CH41 SY963 TW886 TJ992 TZ255 TH66 TL670 TG228 TO676 TT1 TN216 TR90 TM993 TC1 TV688 UG256 UA380 AE971 GB44 US1 UY598 UZ998 VU678 VA39 VE58 VN84 VG1 VI1 WF681 YE967 ZM260 ZW263";
      var waNo = $("[data-wa-input]", wa), waKode = $("[data-wa-code]", wa), waBuka = $("[data-wa-open]", wa);
      var waDaftar = $("[data-wa-list]", wa), waCari = $("[data-wa-search]", wa), waUl = $("ul", waDaftar), negara;
      var bendera = function (iso) { return String.fromCodePoint(127397 + iso.charCodeAt(0), 127397 + iso.charCodeAt(1)); };
      var namaNegara = function (bahasa) {
        try { var n = new Intl.DisplayNames([bahasa], { type: "region" }); return function (iso) { return n.of(iso) || iso; }; }
        catch (e) { return function (iso) { return iso; }; }
      };
      var susun = function () {
        var id = namaNegara("id"), en = namaNegara("en"), dulu = ["ID", "MY", "SG"];
        negara = KODE.split(" ").map(function (x) {
          var iso = x.slice(0, 2), dial = x.slice(2), nama = id(iso);
          return { iso: iso, dial: dial, nama: nama, cari: (nama + " " + en(iso) + " " + iso + " +" + dial).toLowerCase(), urut: dulu.indexOf(iso) };
        });
        negara.sort(function (a, b) {
          if (a.urut >= 0 || b.urut >= 0) return (a.urut < 0 ? 9 : a.urut) - (b.urut < 0 ? 9 : b.urut);
          return a.nama.localeCompare(b.nama, "id");
        });
        negara.forEach(function (n) {
          var li = document.createElement("li"), b = document.createElement("button");
          b.type = "button"; b.className = "wa-negara"; b.setAttribute("role", "option");
          [[bendera(n.iso), ""], [n.nama, "min-w-0 flex-1"], ["+" + n.dial, "text-gray-400"]].forEach(function (t) {
            var s = document.createElement("span"); s.textContent = t[0]; s.className = t[1]; b.appendChild(s);
          });
          b.addEventListener("click", function () { pilih(n.iso, n.dial); tutup(); waNo.focus(); });
          li.appendChild(b); waUl.appendChild(li); n.li = li;
        });
      };
      var pilih = function (iso, dial) {
        waKode.value = dial;
        $("[data-wa-flag]", wa).textContent = bendera(iso);
        $("[data-wa-dial]", wa).textContent = "+" + dial;
        waNo.placeholder = dial === "62" ? "81234567890" : "Nomor WhatsApp";
        rapikan();
      };
      // Buang angka 0 di depan dan kode negara yang diketik ulang (server memeriksa lagi).
      var rapikan = function () {
        var v = waNo.value.trim(), dial = waKode.value;
        if (!v) return;
        var plus = v.charAt(0) === "+" || v.slice(0, 2) === "00";
        var d = v.replace(/\D/g, "");
        if (v.slice(0, 2) === "00") d = d.slice(2);
        if (plus && d.indexOf(dial) !== 0) return;
        d = d.replace(/^0+/, "");
        var rancu = ["7", "39", "55", "91"].indexOf(dial) >= 0;
        if (d.indexOf(dial) === 0 && d.length - dial.length >= 7 && (plus || !rancu || d.length > 10)) d = d.slice(dial.length).replace(/^0+/, "");
        waNo.value = d;
      };
      var tutup = function () { waDaftar.hidden = true; waBuka.setAttribute("aria-expanded", "false"); };
      waBuka.addEventListener("click", function () {
        if (!waDaftar.hidden) return tutup();
        if (!negara) susun();
        waCari.value = ""; negara.forEach(function (n) { n.li.hidden = false; });
        waDaftar.hidden = false; waBuka.setAttribute("aria-expanded", "true"); waCari.focus();
      });
      waCari.addEventListener("input", function () {
        var q = waCari.value.trim().toLowerCase();
        negara.forEach(function (n) { n.li.hidden = n.cari.indexOf(q) < 0; });
      });
      waCari.addEventListener("keydown", function (e) { if (e.key === "Enter") e.preventDefault(); });
      wa.addEventListener("keydown", function (e) { if (e.key === "Escape" && !waDaftar.hidden) { tutup(); waBuka.focus(); } });
      document.addEventListener("click", function (e) { if (!wa.contains(e.target)) tutup(); });
      waNo.addEventListener("change", rapikan);
      // Halaman kembali dengan galat: tampilkan lagi negara yang tadi dipilih.
      if (waKode.value !== "62") {
        var awal = KODE.split(" ").filter(function (x) { return x.slice(2) === waKode.value; })[0];
        if (awal) pilih(awal.slice(0, 2), waKode.value);
      } else rapikan();
    }

    var checkedP = $('input[name="product_id"]:checked', form);
    if (tabs.length) showTab(checkedP ? checkedP.closest("[data-tab-panel]").dataset.tabPanel : tabs[0].dataset.tab);

    var product = function () { return $('input[name="product_id"]:checked', form); };
    var method = function () { return $('input[name="payment_method_id"]:checked', form); };
    // Halaman kembali dengan pesan galat: buka lagi kelompok berisi metode yang sudah dipilih.
    if (method() && method().closest("details")) method().closest("details").open = true;
    var qty = function () { var p = product(); return p && p.dataset.type === "socialmedia" ? Math.min(maxQ, Math.max(minQ, Math.floor(Number(qtyInput.value) || minQ))) : 1; };
    var feeOf = function (m, price) {
      if (!m) return 0;
      var nom = Number(m.dataset.nominal) || 0, pct = Number(m.dataset.percent) || 0;
      switch (m.dataset.feeType) {
        case "flat": return nom;
        case "percentage": return pct > 0 ? price * pct / 100 : 0;
        case "mixed": return nom + (pct > 0 ? price * pct / 100 : 0);
      }
      return 0;
    };
    // Spasi dibuang, kecuali di Riot ID yang namanya boleh berspasi.
    var riot = function (inp) {
      var label = document.querySelector('label[for="' + inp.id + '"]');
      return /#|riot/i.test(inp.value + " " + inp.placeholder + " " + (label ? label.textContent : ""));
    };
    var clean = function (inp) {
      if (!inp) return "";
      return riot(inp) ? inp.value.trim().replace(/\s+/g, " ").replace(/ ?# ?/g, "#") : inp.value.replace(/\s+/g, "");
    };
    var customerNo = function () {
      var a = clean(f1), b = clean(f2);
      return dual ? (a && b ? a + " (" + b.replace(/^\(|\)$/g, "") + ")" : a || b) : a;
    };
    var isBill = function (p) { return !!p && p.dataset.bill === "1"; };
    var billOf = function (p) { return isBill(p) && bill && bill.id === p.value && bill.no === customerNo() ? bill : null; };
    var priceOf = function (p) {
      if (!p) return 0;
      if (isBill(p)) return billOf(p) ? Number(billOf(p).total) || 0 : 0;
      return Number(p.dataset.price) || 0;
    };
    var accountOk = function () { return !!(f1 && f1.value.trim()) && (!dual || !!(f2 && f2.value.trim())); };
    // Pulsa dan paket data: nomor HP harus wajar (server memeriksa lagi).
    var hpOk = function () {
      if (!isHP) return true;
      var d = clean(f1).replace(/[-.+]/g, "");
      if (d.indexOf("62") === 0) d = "0" + d.slice(2);
      return /^08\d{8,11}$/.test(d);
    };
    // Langkah berurutan: bagian yang belum boleh diisi diredupkan, tidak bisa
    // diklik, dan menulis apa yang harus diisi dulu.
    var lock = function (el, hint) {
      if (!el) return;
      var note = el.querySelector("[data-lock-hint]");
      if (!note) {
        note = document.createElement("p");
        note.setAttribute("data-lock-hint", "");
        note.setAttribute("role", "status");
        note.className = "mb-4 text-center text-xs text-yellow-400";
        el.insertBefore(note, el.firstElementChild.nextSibling);
      }
      note.textContent = hint;
      note.hidden = !hint;
      Array.prototype.forEach.call(el.children, function (c, i) {
        if (i === 0 || c === note) return;
        c.inert = !!hint;
        c.style.opacity = hint ? "0.35" : "";
        c.style.pointerEvents = hint ? "none" : "";
      });
    };
    var nameInput = $("[data-name-input]", form), waInput = $("[data-wa-input]", form), agree = $("[data-agree]", form);

    // Peringatan cut off sebelum bayar, memakai jam toko (bukan jam HP).
    var cutoffNote = function (p) {
      var start = p && p.dataset.cutStart, end = p && p.dataset.cutEnd;
      if (!start || !end) return "";
      var tz = page.dataset.tz || "Asia/Jakarta";
      var menit = function (v) { var x = v.split(":"); return Number(x[0]) * 60 + Number(x[1]); };
      var jam = function (n) { n = (n + 1440) % 1440; return ("0" + Math.floor(n / 60)).slice(-2) + ":" + ("0" + (n % 60)).slice(-2); };
      var now;
      try { now = menit(new Date().toLocaleTimeString("en-GB", { timeZone: tz, hour: "2-digit", minute: "2-digit", hourCycle: "h23" })); }
      catch (e) { return ""; }
      var a = menit(start), b = menit(end), zona = tz === "Asia/Jakarta" ? " WIB" : "";
      var on = a === 0 && b === 1439 ? true : a > b ? now >= a || now <= b : now >= a && now <= b;
      var kirim = "dikirim otomatis sekitar " + jam(b + 5) + zona + ".";
      if (on) return "Produk ini sedang cut off (" + start + " sampai " + end + zona + "). Kalau dibayar sekarang, pesanan " + kirim;
      if ((a - now + 1440) % 1440 <= 30) return "Cut off mulai " + start + zona + ". Pembayaran yang masuk setelah itu " + kirim;
      return "";
    };

    function update() {
      var p = product(), m = method(), q = qty();
      var note = cutoffNote(p);
      $$("[data-cutoff], [data-bar-cutoff]", form).forEach(function (el) { el.hidden = !note; el.textContent = note; });
      var price = priceOf(p) * q, unchecked = isBill(p) && !billOf(p), fee = p && !unchecked ? feeOf(m, price) : 0;
      var total = unchecked ? 0 : price + fee + appFee - discount;
      $("[data-empty]", form).hidden = !!p;
      $("[data-summary]", form).hidden = !p;
      $("[data-sum-product]", form).textContent = p ? p.dataset.name : "-";
      catatan.forEach(function (tampilkan) { tampilkan(p); });
      $("[data-sum-price]", form).textContent = unchecked ? "Cek tagihan dulu" : rupiah(priceOf(p));
      var billBox = $("[data-bill-box]", form), voucherBox = $("[data-voucher-box]", form);
      if (billBox) billBox.hidden = !billOnly && !isBill(p);
      if (voucherBox) voucherBox.hidden = isBill(p);
      if (bill && !billOf(p)) { bill = null; renderBill(null); } // hasil lama
      $("[data-sum-fee-row]", form).hidden = !(m && fee > 0);
      $("[data-sum-fee]", form).textContent = rupiah(fee);
      $("[data-sum-discount-row]", form).hidden = !(discount > 0);
      $("[data-sum-discount]", form).textContent = "-" + rupiah(discount);
      $("[data-sum-total]", form).textContent = rupiah(total);
      $("[data-sum-method]", form).hidden = !m;
      if (m) $("[data-sum-method-text]", form).textContent = m.dataset.name;
      var acc = isPLN ? !!plnName : accountOk();
      $("[data-sum-account]", form).hidden = !acc;
      $("[data-sum-account-text]", form).textContent = customerNo() + (nick ? " (" + nick + ")" : "");
      var nm = isPLN ? plnName : (nameInput ? nameInput.value.trim() : "");
      $("[data-sum-name]", form).hidden = !nm;
      $("[data-sum-name-text]", form).textContent = nm;
      if (isPLN) { var pn = $("[data-sum-pln-name]", form); if (pn) pn.textContent = plnName; var w = $("[data-pln-warning]", form); if (w) w.hidden = !!plnName; }
      var prev = $("[data-preview]", form);
      if (prev) { prev.hidden = !accountOk(); $("[data-preview-text]", form).textContent = customerNo(); }
      $$("[data-method-total]", form).forEach(function (el) {
        var mi = el.closest("label").querySelector("input"), base = priceOf(p);
        el.textContent = unchecked || (billOnly && !p) ? "Total setelah cek tagihan" : "Total Rp" + Math.round(base + feeOf(mi, base)).toLocaleString("id-ID");
      });
      var hint1 = !accountOk() ? "Isi " + (isPLN || billOnly ? "nomor pelanggan" : isHP ? "nomor HP" : "data akun") + " dulu"
        : !hpOk() ? "Isi nomor HP yang benar dulu (diawali 08, 10 sampai 13 angka)"
        : isPLN && !plnName ? "Cek nomor PLN dulu"
        : billOnly && (!p || unchecked) ? "Cek tagihan dulu" : "";
      var hint2 = hint1 || (!billOnly && (!p || unchecked) ? (!p ? (isPasca ? "Pilih tagihan dulu" : "Pilih nominal dulu") : "Cek tagihan dulu") : "");
      lock($("#nominal", form), hint1);
      lock($("#pembayaran", form), hint2);
      lock($("#pembeli", form), hint2 || (!m ? "Pilih metode pembayaran dulu" : ""));
      // Tombol pesan mati sampai lengkap; tulis apa yang kurang supaya pembeli tidak bingung.
      var miss = [];
      if (!accountOk()) miss.push(isPLN ? "nomor pelanggan" : "data akun");
      else if (!hpOk()) miss.push("nomor HP yang benar");
      else if (isPLN && !plnName) miss.push("cek nomor PLN");
      if (!p) miss.push(billOnly ? "kabupaten/kota atau layanan" : "nominal");
      else if (unchecked) miss.push("cek tagihan");
      if (!m) miss.push("metode pembayaran");
      if (!isPLN && nameInput && !nameInput.value.trim()) miss.push("nama");
      if (!waInput || !waInput.value.trim()) miss.push("nomor WhatsApp");
      if (!agree || !agree.checked) miss.push("centang syarat dan ketentuan");
      var closed = billClosed && isBill(p);
      $("[data-submit]", form).disabled = closed || miss.length > 0;
      var hint = $("[data-missing]", form);
      if (hint) { hint.hidden = !closed && !miss.length; hint.textContent = closed ? "Pembayaran tagihan belum dibuka" : miss.length ? "Lengkapi: " + miss.join(", ") : ""; }
      if (bar) {
        $("[data-bar-product]", bar).textContent = p ? p.dataset.name : "";
        $("[data-bar-method]", bar).textContent = m ? m.dataset.name : "Pilih metode pembayaran";
        $("[data-bar-total]", bar).textContent = rupiah(total);
        showBar();
      }
    }

    // Bilah pesan di HP: muncul setelah nominal dipilih, hilang saat
    // konfirmasi pembayaran sudah terlihat di layar.
    var bar = $("[data-orderbar]", form), summary = $("#ringkasan", form), summarySeen = false;
    function showBar() { bar.hidden = !product() || (isBill(product()) && !billOf(product())) || summarySeen; }
    if (bar && summary && window.IntersectionObserver) {
      var io = new IntersectionObserver(function (es) { summarySeen = es[es.length - 1].isIntersecting; showBar(); });
      io.observe(summary);
      saatPergi(function () { io.disconnect(); });
      $("[data-bar-go]", bar).addEventListener("click", function () {
        var submit = $("[data-submit]", form);
        if (submit.disabled) { summary.scrollIntoView({ behavior: "smooth", block: "start" }); return; }
        form.requestSubmit(submit);
      });
    } else { bar = null; }

    function setQtyRange() {
      var p = product();
      var social = p && p.dataset.type === "socialmedia";
      qtyBox.hidden = !social;
      minQ = social ? Math.max(1, Number(p.dataset.min) || 1) : 1;
      maxQ = social ? Math.max(minQ, Number(p.dataset.max) || minQ) : 1;
      qtyInput.min = minQ; qtyInput.max = maxQ;
      if (social) {
        $("[data-quantity-name]", form).textContent = p.dataset.name;
        $("[data-qty-range]", form).textContent = "Min " + minQ.toLocaleString("id-ID") + " - Max " + maxQ.toLocaleString("id-ID");
      }
      qtyInput.value = social ? Math.min(maxQ, Math.max(minQ, Number(qtyInput.value) || minQ)) : 1;
    }

    $$('input[name="product_id"]', form).forEach(function (r) {
      r.addEventListener("change", function () { setQtyRange(); if (discount) removeVoucher(); bill = null; renderBill(null); update(); if (!billOnly) setTimeout(function () { scrollTo($(isBill(r) ? "#nominal" : "#pembayaran")); }, 150); });
    });
    $$('input[name="payment_method_id"]', form).forEach(function (r) {
      r.addEventListener("change", function () { if (discount) removeVoucher(); update(); setTimeout(function () { scrollTo($("#pembeli")); }, 150); });
    });
    $$("[data-qty]", form).forEach(function (b) {
      b.addEventListener("click", function () { qtyInput.value = Math.min(maxQ, Math.max(minQ, (Number(qtyInput.value) || minQ) + Number(b.dataset.qty))); if (discount) removeVoucher(); update(); });
    });
    qtyInput.addEventListener("change", function () { qtyInput.value = qty(); if (discount) removeVoucher(); update(); });

    // Cek nickname game: tampil otomatis setelah data akun diisi.
    var nickBox = $("[data-nick-result]", form), nickAsked = "", nickTimer;
    saatPergi(function () { clearTimeout(nickTimer); });
    function showNick(text, ok) {
      nickBox.hidden = !text;
      nickBox.textContent = text;
      var tone = ok === true ? ["border-green-500/40", "bg-green-500/10", "text-green-300"] : ok === false ? ["border-yellow-500/40", "bg-yellow-500/10", "text-yellow-200"] : ["border-gray-700", "bg-gray-800", "text-gray-300"];
      nickBox.classList.remove("border-green-500/40", "bg-green-500/10", "text-green-300", "border-yellow-500/40", "bg-yellow-500/10", "text-yellow-200", "border-gray-700", "bg-gray-800", "text-gray-300");
      nickBox.classList.add.apply(nickBox.classList, tone);
    }
    function checkNick() {
      if (!nickBox || !page.dataset.nick) return;
      var zoneNeeded = page.dataset.nickZone === "1";
      var t = f1.value.trim(), z = zoneNeeded && f2 ? f2.value.trim() : "", key = t + "|" + z;
      if (key === nickAsked) return;
      clearTimeout(nickTimer);
      nick = ""; nickAsked = ""; showNick("");
      if (t.length < 4 || (zoneNeeded && !z)) return;
      nickTimer = setTimeout(function () {
        nickAsked = key;
        showNick("Mengecek nickname...");
        post("/api/cek-nickname", { service: page.dataset.nick, target: t, zone: z }).then(function (j) {
          if (nickAsked !== key) return;
          if (j.success) { nick = j.nickname; showNick("Nickname: " + j.nickname + (j.region ? " (" + j.region + ")" : ""), true); }
          else showNick(j.message || "Nama akun belum bisa dicek, pastikan ID benar", false);
          update();
        }).catch(function () { if (nickAsked === key) { nickAsked = ""; showNick("Nama akun belum bisa dicek, pastikan ID benar", false); } });
      }, 800);
    }

    var cutTimer = setInterval(update, 60000);
    saatPergi(function () { clearInterval(cutTimer); });
    // Jangan menggulir halaman saat pembeli mengetik: kolomnya jadi tertutup
    // navbar.
    [f1, f2].forEach(function (inp) {
      if (!inp) return;
      inp.addEventListener("input", function () {
        if (!riot(inp)) inp.value = inp.value.replace(/\s+/g, "");
        if (isPLN) { plnName = ""; renderPLN(null, null); }
        bill = null; renderBill(null);
        checkNick();
        update();
      });
    });
    [nameInput, waInput, agree].forEach(function (el) { if (el) el.addEventListener(el === agree ? "change" : "input", update); });

    // voucher
    function removeVoucher() {
      discount = 0;
      if (vApply) vApply.hidden = false;
      if (vRemove) vRemove.hidden = true;
      update();
    }
    if (vApply) {
      vApply.addEventListener("click", function () {
        var code = vInput.value.trim().toUpperCase();
        if (!code) { toast("Masukkan kode voucher", "err"); return; }
        vInput.value = code;
        var p = product(), price = p ? Number(p.dataset.price) * qty() : 0;
        vApply.disabled = true; vApply.textContent = "...";
        post("/api/vouchers/validate", { code: code, total_amount: price + feeOf(method(), price) + appFee }).then(function (j) {
          if (j.valid) {
            discount = Number(j.data.discount) || 0;
            vApply.hidden = true; vRemove.hidden = false;
            toast("Diskon " + (j.data.discount_type === "percentage" ? j.data.discount_value + "%" : "Rp " + Number(j.data.discount_value).toLocaleString("id-ID")) + " berhasil diterapkan!");
          } else { discount = 0; toast(j.message || "Kode voucher tidak valid", "err"); }
          update();
        }).catch(function () { toast("Kode voucher tidak valid", "err"); })
          .then(function () { vApply.disabled = false; vApply.textContent = "Pakai"; });
      });
      vRemove.addEventListener("click", removeVoucher);
      vInput.addEventListener("input", function () { if (discount) removeVoucher(); });
    }

    // Halaman tagihan: kolom cari kabupaten/kota atau layanan sebagai ganti kartu.
    var rSearch = $("[data-region-search]", form), rList = $("[data-region-list]", form), rEmpty = $("[data-region-empty]", form);
    if (rSearch) {
      var rItems = $$("[data-region-item]", rList);
      var rFilter = function (q) {
        var words = q.toLowerCase().split(/\s+/).filter(Boolean), found = 0;
        rItems.forEach(function (li) {
          var name = $("input", li).dataset.name.toLowerCase();
          li.hidden = words.some(function (w) { return name.indexOf(w) < 0; });
          if (!li.hidden) found++;
        });
        rList.hidden = false;
        rEmpty.hidden = found > 0;
      };
      // Sesudah dipilih, namanya tertulis di kolom cari dan daftarnya ditutup.
      var rPicked = function () {
        var p = product();
        if (!p) return;
        rSearch.value = p.dataset.name;
        rList.hidden = true;
        rEmpty.hidden = true;
      };
      rSearch.addEventListener("focus", function () { rSearch.select(); rFilter(""); });
      rSearch.addEventListener("input", function () {
        var p = product();
        if (p && p.dataset.name !== rSearch.value) { p.checked = false; bill = null; renderBill(null); update(); }
        rFilter(rSearch.value);
      });
      rSearch.addEventListener("keydown", function (e) {
        if (e.key !== "Enter") return;
        e.preventDefault();
        var cocok = rItems.filter(function (li) { return !li.hidden && !$("input", li).disabled; });
        if (cocok.length === 1) $("input", cocok[0]).click();
      });
      // click, bukan hanya change: memilih ulang pilihan yang sama juga menutup daftar.
      rItems.forEach(function (li) { $("input", li).addEventListener("click", function () { rPicked(); f1.focus({ preventScroll: true }); }); });
      rPicked();
    }

    // cek tagihan PDAM / BPJS
    var billBtn = $("[data-bill-check]", form), billResult = $("[data-bill-result]", form);
    function renderBill(data, err) {
      if (!billResult) return;
      billResult.textContent = "";
      billResult.hidden = !data && !err;
      if (err) { billResult.textContent = err; return; }
      if (!data) return;
      var judul = document.createElement("p");
      judul.className = "mt-0 mb-2 font-bold text-gray-100";
      judul.textContent = "Rincian tagihan";
      billResult.appendChild(judul);
      var rows = [["Nama", data.name], ["Periode", data.period], ["Tagihan", rupiah(data.bill)], ["Admin", rupiah(data.admin)], ["Total", rupiah(data.total)]];
      rows.forEach(function (row) {
        if (!row[1]) return;
        var line = document.createElement("div");
        line.className = "row-line";
        row.forEach(function (text) { var s = document.createElement("span"); s.textContent = text; line.appendChild(s); });
        billResult.appendChild(line);
      });
    }
    if (billBtn) {
      // Enter di kolom nomor langsung mengecek tagihan.
      if (billOnly) [f1, f2].forEach(function (inp) {
        if (inp) inp.addEventListener("keydown", function (e) { if (e.key === "Enter") { e.preventDefault(); billBtn.click(); } });
      });
      billBtn.addEventListener("click", function () {
        var p = product(), no = customerNo();
        if (!isBill(p)) { if (billOnly) toast("Pilih dulu dari daftar", "err"); return; }
        if (!accountOk()) { toast("Isi nomor pelanggan dulu", "err"); f1.focus(); return; }
        billBtn.disabled = true; billBtn.textContent = "Cek...";
        bill = null;
        post("/api/tagihan", { product_id: Number(p.value), customer_no: no }).then(function (j) {
          if (product() !== p || customerNo() !== no) return; // pilihan sudah berubah
          if (j.success) { bill = { id: p.value, no: no, total: j.total }; renderBill(j); update(); if (!billOnly && !billClosed) setTimeout(function () { scrollTo($("#pembayaran")); }, 200); }
          else { update(); renderBill(null, j.message || "Tagihan tidak ditemukan"); }
        }).catch(function () { renderBill(null, "Gagal menghubungi server"); })
          .then(function () { billBtn.disabled = false; billBtn.textContent = "Cek Tagihan"; });
      });
    }

    // cek nama pelanggan PLN
    var plnBox = $("[data-pln-result]", form), plnBtn = $("[data-pln-check]", form);
    function renderPLN(data, err) {
      if (!plnBox) return;
      plnBox.innerHTML = "";
      var buyer = $("[data-pln-buyer]", form);
      if (buyer) buyer.hidden = !data;
      if (data) {
        $("[data-pln-name]", form).textContent = data.name || "";
        plnBox.innerHTML = '<div class="mt-3 rounded-xl border border-green-500/40 bg-green-500/10 p-4"><div class="flex items-start justify-between"><div>' +
          '<p class="m-0 mb-1 text-xs font-semibold tracking-wide text-green-400 uppercase">Data Pelanggan Ditemukan</p>' +
          '<p class="m-0 text-lg font-bold text-white" data-v="name"></p><p class="m-0 text-sm text-gray-300">No. Pelanggan: <span class="font-mono text-gray-100" data-v="no"></span></p>' +
          '<p class="m-0 text-sm text-gray-300">No. Meter: <span class="font-mono text-gray-100" data-v="meter"></span></p><p class="m-0 text-sm text-gray-300">Daya: <span class="font-semibold text-yellow-400" data-v="daya"></span></p></div>' +
          '<button type="button" class="ml-2 cursor-pointer border-0 bg-transparent text-xs text-gray-400 hover:text-white" data-pln-reset>Ubah</button></div></div>';
        $('[data-v="name"]', plnBox).textContent = data.name || "";
        $('[data-v="no"]', plnBox).textContent = data.customer_no || "";
        $('[data-v="meter"]', plnBox).textContent = data.meter_no || "";
        $('[data-v="daya"]', plnBox).textContent = data.segment_power || "";
        $("[data-pln-reset]", plnBox).addEventListener("click", function () { plnName = ""; f1.value = ""; f1.disabled = false; renderPLN(null, null); update(); });
        f1.readOnly = true;
        if (plnBtn) plnBtn.hidden = true;
      } else {
        f1.readOnly = false;
        if (plnBtn) plnBtn.hidden = false;
        if (err) {
          plnBox.innerHTML = '<div class="mt-3 rounded-xl border border-red-500/40 bg-red-500/10 p-4"><p class="m-0 text-xs font-semibold tracking-wide text-red-400 uppercase">Tidak Ditemukan</p><p class="m-0 mt-0.5 text-sm text-gray-300" data-v="err"></p></div>';
          $('[data-v="err"]', plnBox).textContent = err;
        }
      }
    }
    if (plnBtn) {
      plnBtn.addEventListener("click", function () {
        var no = f1.value.trim();
        if (!no) return;
        plnBtn.disabled = true; plnBtn.textContent = "Cek...";
        post("/api/inquiry-pln", { customer_no: no, pasca: isPasca ? "1" : "" }).then(function (j) {
          if (j.success) { plnName = j.name || ""; renderPLN(j, null); toast("Pelanggan ditemukan: " + plnName); setTimeout(function () { scrollTo($("#nominal")); }, 200); }
          else { plnName = ""; renderPLN(null, j.message || "Nomor tidak ditemukan"); if (j.__status >= 500) toast(j.message || "Gagal menghubungi server", "err"); }
          update();
        }).catch(function () { renderPLN(null, "Gagal menghubungi server"); toast("Gagal menghubungi server", "err"); })
          .then(function () { plnBtn.disabled = false; plnBtn.textContent = "Cek PLN"; });
      });
    }

    form.addEventListener("submit", function (e) {
      if ($("[data-submit]", form).disabled) { e.preventDefault(); toast("Mohon lengkapi semua data terlebih dahulu.", "err"); return; }
      var b = $("[data-submit]", form);
      setTimeout(function () { b.disabled = true; b.textContent = "Memproses..."; }, 0);
    });

    if (qtyInput) setQtyRange();
    checkNick();
    update();
  }

  // Safari iOS baru memakai gaya :active (efek sentuh kartu) bila ada pendengar sentuh.
  document.addEventListener("touchstart", function () {}, { passive: true });

  // ---- salin teks ----
  document.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copy]");
    if (b) {
      var label = b.querySelector("span"), old = label ? label.textContent : "";
      navigator.clipboard.writeText(b.dataset.copy).then(function () {
        toast(b.dataset.toast || "Berhasil disalin");
        if (label) { label.textContent = b.dataset.copied || "Tersalin"; setTimeout(function () { label.textContent = old; }, 2000); }
      }, function () { toast("Gagal menyalin", "err"); });
    }
    var o = e.target.closest("[data-open]");
    if (o) { var t = document.getElementById(o.dataset.open); t.classList.remove("hidden"); t.classList.add("flex"); var i = $("input", t); if (i) i.focus(); }
    var c = e.target.closest("[data-close]");
    if (c) { var u = document.getElementById(c.dataset.close); u.classList.add("hidden"); u.classList.remove("flex"); }
    if (e.target.closest("[data-print]")) window.print();
  });

  // ---- realtime (Server-Sent Events) ----
  function listen(channel, event, fn, onState) {
    if (!window.EventSource) { if (onState) onState(false); return null; }
    var es = new EventSource("/realtime?channel=" + encodeURIComponent(channel));
    es.addEventListener("open", function () { if (onState) onState(true); });
    es.addEventListener("error", function () { if (onState) onState(false); });
    es.addEventListener(event, function (ev) { try { fn(JSON.parse(ev.data)); } catch (err) { /* abaikan */ } });
    return es;
  }

  // ---- detail transaksi ----
  function setupDetail(box) {
    var id = box.dataset.orderId, live = false, timer = null, es = null, poll = null, prevStatus = box.dataset.status, prevDigi = box.dataset.digi;
    var pergi = false; // sudah pindah halaman: jawaban yang terlambat diabaikan
    saatPergi(function () { pergi = true; clearInterval(timer); stop(); });
    function setLive(on) {
      live = on;
      var a = $("[data-live-on]", box), b = $("[data-live-off]", box), t = $("[data-live-text]", box);
      if (a) { a.classList.toggle("hidden", !on); a.classList.toggle("flex", on); }
      if (b) { b.classList.toggle("hidden", on); b.classList.toggle("flex", !on); }
      if (t) t.textContent = on ? "Live Update" : "Polling Mode";
    }
    function refresh(showToast) {
      return fetch("/history/" + encodeURIComponent(id) + "?partial=1", { credentials: "same-origin" }).then(function (r) { return r.ok ? r.text() : null; }).then(function (html) {
        if (!html || pergi) return;
        var tmp = document.createElement("div");
        tmp.innerHTML = html;
        box.innerHTML = tmp.innerHTML;
        setLive(live);
        countdown();
        var st = statusOf(), dg = digiOf();
        if (showToast) {
          if (st !== prevStatus) { if (st === "success") toast("✅ Pembayaran berhasil!"); else if (st === "failed") toast("❌ Pembayaran gagal", "err"); }
          if (dg !== prevDigi) { if (dg === "success" || dg === "Sukses") toast("✅ Produk berhasil dikirim!"); else if (dg === "failed" || dg === "Gagal") toast("❌ Pengiriman produk gagal", "err"); }
        }
        prevStatus = st; prevDigi = dg;
        if (isTerminal()) stop();
      });
    }
    function state(k) { var m = $("[data-state]", box); return m ? m.getAttribute(k) || "" : ""; }
    function statusOf() { return state("data-state"); }
    function digiOf() { return state("data-digi-state"); }
    function isTerminal() { return state("data-terminal-state") === "1" || (statusOf() === "success" && (digiOf() === "success" || digiOf() === "Sukses")); }
    function stop() { if (es) { es.close(); es = null; } if (poll) { clearInterval(poll); poll = null; } }
    function countdown() {
      if (timer) { clearInterval(timer); timer = null; }
      var el = $("[data-countdown]", box);
      if (!el) return;
      var end = Number(el.dataset.countdown) * 1000, text = $("[data-countdown-text]", el), done = false;
      var tick = function () {
        var s = Math.max(0, Math.floor((end - Date.now()) / 1000));
        var h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = s % 60;
        text.textContent = (h > 0 ? h + ":" + String(m).padStart(2, "0") : m) + ":" + String(x).padStart(2, "0");
        if (s <= 0 && !done) {
          done = true; clearInterval(timer); timer = null;
          var go = el.dataset.owner === "1" ? post(el.dataset.expireUrl, {}) : Promise.resolve();
          go.then(function () { if (pergi) return; toast("⏰ Waktu pembayaran telah habis", "info"); return refresh(false); });
        }
      };
      tick();
      timer = setInterval(tick, 1000);
    }
    countdown();
    // Pesanan yang sudah selesai tidak perlu dipantau lagi, supaya form ulasan
    // tidak tertimpa pembaruan saat sedang diketik.
    if (box.dataset.terminal === "1" || isTerminal()) { setLive(false); return; }
    es = listen("order." + id, "order_update", function () { refresh(true); }, setLive);
    poll = setInterval(function () { if (!live) refresh(true); }, 7000);
  }

  // ---- transaksi terbaru (cek-transaksi) ----
  function setupRecent(box) {
    var body = $("[data-recent-body]", box);
    var badge = function (s) {
      var ok = s === "settlement" || s === "success";
      return ok ? ["bg-green-500/20 text-green-400", "Berhasil"] : s === "pending" ? ["bg-yellow-500/20 text-yellow-400", "Pending"] :
        s === "expired" ? ["bg-gray-500/20 text-gray-400", "Kadaluarsa"] : s === "failed" ? ["bg-red-500/20 text-red-400", "Gagal"] : ["bg-gray-500/20 text-gray-400", s];
    };
    function row(t) {
      var tr = document.createElement("tr");
      tr.className = "border-b border-gray-700/50 text-white transition hover:bg-white/5";
      tr.dataset.order = t.order_id;
      var b = badge(t.payment_status);
      [["py-3 pr-6 font-mono text-xs whitespace-nowrap text-gray-400", t.created_at], ["py-3 pr-6", null],
        ["py-3 pr-6 font-mono text-xs tracking-wider text-gray-300", t.order_id], ["py-3 pr-6 font-mono text-xs tracking-wider text-gray-400", t.customer_no],
        ["py-3 font-mono text-xs text-gray-300", t.gross_amount]].forEach(function (c) {
        var td = document.createElement("td"); td.className = c[0];
        if (c[1] === null) { var sp = document.createElement("span"); sp.className = "badge " + b[0]; sp.textContent = b[1]; td.appendChild(sp); } else td.textContent = c[1];
        tr.appendChild(td);
      });
      return tr;
    }
    function show(list) {
      body.innerHTML = "";
      list.slice(0, 20).forEach(function (t) { body.appendChild(row(t)); });
      $("[data-recent-empty]", box).hidden = list.length > 0;
      $("[data-recent-table]", box).hidden = list.length === 0;
    }
    function load() { fetch("/api/transactions/recent").then(function (r) { return r.json(); }).then(function (j) { if (j.code === 200) show(j.data || []); }); }
    $("[data-recent-refresh]", box).addEventListener("click", load);
    var es = listen("transactions", "public_update", function (t) {
      var old = $('tr[data-order="' + (window.CSS && CSS.escape ? CSS.escape(t.order_id) : t.order_id) + '"]', body);
      if (old) old.replaceWith(row(t)); else { body.insertBefore(row(t), body.firstChild); while (body.children.length > 20) body.lastChild.remove(); }
      $("[data-recent-empty]", box).hidden = true;
      $("[data-recent-table]", box).hidden = false;
    });
    saatPergi(function () { if (es) es.close(); });
  }

  function pasang() {
    $$("[data-search]").forEach(setupSearch);
    $$("[data-carousel]").forEach(setupCarousel);
    $$("[data-service]").forEach(setupService);
    $$("[data-harga]").forEach(setupHarga);
    var d = $("#order-detail");
    if (d) setupDetail(d);
    var r = $("[data-recent]");
    if (r) setupRecent(r);
    // requestSubmit supaya filter ikut pindah tanpa muat ulang.
    $$("[data-autosubmit] select").forEach(function (s) {
      s.addEventListener("change", function () { if (s.form.requestSubmit) s.form.requestSubmit(); else s.form.submit(); });
    });
  }

  document.addEventListener("DOMContentLoaded", pasang);
  document.addEventListener("arvesnav:before-swap", function () { pembersih.splice(0).forEach(function (fn) { fn(); }); });
  document.addEventListener("arvesnav:load", pasang);

  // "Tampilkan lainnya": ambil halaman berikutnya (berisi semua kartu sampai
  // halaman itu) lalu tambahkan kartu barunya di tempat. Halaman tidak pindah,
  // jadi layar tidak bergerak. Tanpa JavaScript tautannya tetap jalan.
  var diperpanjang = ""; // alamat halaman yang kartunya sudah ditambah
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest("a[data-lanjut]");
    if (!a || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    if (a.getAttribute("aria-busy")) return;
    a.setAttribute("aria-busy", "true");
    fetch(a.href, { credentials: "same-origin" })
      .then(function (r) { return r.ok ? r.text() : Promise.reject(); })
      .then(function (html) {
        if (!a.isConnected) return; // sudah pindah halaman
        var baru = new DOMParser().parseFromString(html, "text/html");
        var kartu = $("#layanan .poster-grid", baru), grid = $(".poster-grid", a.closest("#layanan"));
        if (!kartu || !grid) return Promise.reject();
        $$(":scope > *", kartu).slice(grid.children.length).forEach(function (k) { grid.appendChild(k); });
        // Alamat ikut diganti supaya tombol kembali membawa daftar yang sama panjang.
        var alamat = new URL(a.href);
        alamat.hash = "";
        history.replaceState(history.state || { arves: true, x: window.scrollX, y: window.scrollY }, "", alamat.href);
        diperpanjang = location.href;
        var tombol = $("#layanan a[data-lanjut]", baru);
        if (tombol) { a.href = tombol.getAttribute("href"); a.removeAttribute("aria-busy"); }
        else a.parentNode.remove();
      })
      .catch(function () { location.assign(a.href); });
  });
  // {{arves_navigate}} hanya menyimpan posisi gulir untuk alamat yang ia buka
  // sendiri, jadi posisi di daftar yang sudah diperpanjang disimpan di sini.
  document.addEventListener("arvesnav:before-swap", function () {
    if (location.href === diperpanjang) history.replaceState({ arves: true, x: window.scrollX, y: window.scrollY }, "");
    diperpanjang = "";
  });
})();
