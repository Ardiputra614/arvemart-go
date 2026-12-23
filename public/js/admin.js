/* Halaman admin ARVEMART: JavaScript kecil tanpa library.
 *   form[data-confirm]       minta konfirmasi sebelum dikirim
 *   select[data-autosubmit]  kirim form saat pilihan berubah
 *   [data-autorefresh=detik] muat ulang halaman berkala (monitor)
 *   [data-editor]            editor isi blog/kebijakan
 */
(function () {
  "use strict";

  document.addEventListener("submit", function (e) {
    var f = e.target;
    if (f.matches && f.matches("form[data-confirm]") && !window.confirm(f.getAttribute("data-confirm"))) {
      e.preventDefault();
    }
  }, true);

  document.addEventListener("change", function (e) {
    var el = e.target;
    if (el.matches && el.matches("select[data-autosubmit]") && el.form) el.form.submit();
  });

  var auto = document.querySelector("[data-autorefresh]");
  if (auto) {
    var sec = parseInt(auto.getAttribute("data-autorefresh"), 10) || 30;
    setTimeout(function () { if (!document.hidden) location.reload(); }, sec * 1000);
  }

  // ---- editor ----

  var ALLOWED = {
    P: 1, BR: 1, HR: 1, DIV: 1, SPAN: 1, B: 1, STRONG: 1, I: 1, EM: 1, U: 1, S: 1, STRIKE: 1, DEL: 1, INS: 1,
    MARK: 1, SMALL: 1, SUB: 1, SUP: 1, H1: 1, H2: 1, H3: 1, H4: 1, H5: 1, H6: 1, UL: 1, OL: 1, LI: 1,
    BLOCKQUOTE: 1, PRE: 1, CODE: 1, A: 1, IMG: 1, FIGURE: 1, FIGCAPTION: 1, TABLE: 1, THEAD: 1, TBODY: 1,
    TFOOT: 1, TR: 1, TH: 1, TD: 1, CAPTION: 1
  };
  var DROP = { SCRIPT: 1, STYLE: 1, IFRAME: 1, OBJECT: 1, EMBED: 1, NOSCRIPT: 1, TEMPLATE: 1, TEXTAREA: 1, SELECT: 1, SVG: 1, MATH: 1, TITLE: 1, LINK: 1, META: 1 };
  var ATTRS = { href: 1, src: 1, alt: 1, title: 1, width: 1, height: 1, colspan: 1, rowspan: 1, start: 1, align: 1 };

  function safeURL(v) {
    v = (v || "").trim();
    if (/[\u0000-\u001f\u007f]/.test(v)) return false;
    var m = v.match(/^([a-z][a-z0-9+.-]*):/i);
    if (!m) return v.indexOf("//") !== 0;
    return /^(https?|mailto|tel)$/i.test(m[1]);
  }

  // clean: daftar izin yang sama dengan app/htmlaman di server.
  function clean(html) {
    var doc = new DOMParser().parseFromString("<div>" + html + "</div>", "text/html");
    var root = doc.body.firstChild;
    (function walk(node) {
      Array.prototype.slice.call(node.childNodes).forEach(function (n) {
        if (n.nodeType === 8) { n.remove(); return; }
        if (n.nodeType !== 1) return;
        var tag = n.tagName.toUpperCase();
        if (DROP[tag]) { n.remove(); return; }
        walk(n);
        if (!ALLOWED[tag]) {
          while (n.firstChild) n.parentNode.insertBefore(n.firstChild, n);
          n.remove();
          return;
        }
        Array.prototype.slice.call(n.attributes).forEach(function (a) {
          var k = a.name.toLowerCase();
          if (!ATTRS[k] || ((k === "href" || k === "src") && !safeURL(a.value))) n.removeAttribute(a.name);
        });
      });
    })(root);
    return root.innerHTML;
  }

  function csrf() {
    var m = document.querySelector('meta[name="csrf-token"]');
    return m ? m.content : "";
  }

  document.querySelectorAll("[data-editor]").forEach(function (ed) {
    var area = ed.querySelector("[data-editor-area]");
    var src = ed.querySelector("[data-editor-source]");
    var file = ed.querySelector("[data-editor-file]");
    var dirty = false, source = false;
    area.addEventListener("input", function () { dirty = true; });

    function run(cmd, arg) {
      area.focus();
      document.execCommand(cmd, false, arg);
      dirty = true;
    }

    ed.querySelectorAll("[data-cmd]").forEach(function (btn) {
      btn.addEventListener("click", function () {
        var cmd = btn.getAttribute("data-cmd"), arg = btn.getAttribute("data-arg");
        if (cmd === "source") {
          if (!source) {
            if (dirty) src.value = area.innerHTML;
            area.classList.add("hidden");
            src.classList.remove("hidden");
          } else {
            area.innerHTML = clean(src.value);
            dirty = false;
            src.classList.add("hidden");
            area.classList.remove("hidden");
          }
          source = !source;
          return;
        }
        if (source) return;
        if (cmd === "createLink") {
          var url = window.prompt("Alamat link (https://...)");
          if (url && safeURL(url)) run("createLink", url);
          return;
        }
        if (cmd === "image") { if (file) file.click(); return; }
        run(cmd, arg ? "<" + arg + ">" : null);
      });
    });

    if (file) {
      file.addEventListener("change", function () {
        if (!file.files.length) return;
        var body = new FormData();
        body.append("image", file.files[0]);
        fetch(ed.getAttribute("data-upload"), {
          method: "POST", body: body, credentials: "same-origin",
          headers: { "X-CSRF-Token": csrf(), "Accept": "application/json" }
        }).then(function (r) { return r.json().then(function (j) { return { ok: r.ok, j: j }; }); })
          .then(function (res) {
            if (!res.ok || !res.j.url) { window.alert(res.j.message || "Upload gagal"); return; }
            if (safeURL(res.j.url)) run("insertImage", res.j.url);
          })
          .catch(function () { window.alert("Upload gagal"); })
          .finally(function () { file.value = ""; });
      });
    }

    var form = ed.closest("form");
    if (form) {
      form.addEventListener("submit", function () {
        if (!source && dirty) src.value = area.innerHTML;
      });
    }
  });

  // Centang "pilih semua" di kepala tabel.
  document.addEventListener("change", function (e) {
    var all = e.target;
    if (!all.matches || !all.matches("[data-check-all]")) return;
    var table = all.closest("table");
    table.querySelectorAll('tbody input[type="checkbox"]').forEach(function (b) { b.checked = all.checked; });
  });
})();
