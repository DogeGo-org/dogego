// Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
//
// SPDX-License-Identifier: MIT

package pos

// customerPageHTML is the terminal page. It has no third-party scripts.
// The layout follows the Dogecoin Wallet shop: categories, products, quantity, then payment.
const customerPageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>Shop</title>
<style>
:root { color-scheme: light; --accent:#d9a70f; --deep:#8a6a08; --bg:#f4f7fb; --card:#ffffff; --ink:#142033; --muted:#5c6b82; --line:#e1e7f0; --soft:#e8eef8; }
* { box-sizing: border-box; }
[hidden] { display: none !important; }
body { margin: 0; font-family: system-ui, sans-serif; background: var(--bg); color: var(--ink); }
header { background: linear-gradient(120deg, var(--deep), var(--accent)); color: #fff; padding: 12px 22px; }
header h1 { margin: 0; font-size: 22px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
main { max-width: 1100px; margin: 0 auto; padding: 22px 22px 48px; }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 16px; }
button.tile { aspect-ratio: 1.05; border: 0; border-radius: 28px; padding: 18px; text-align: left; cursor: pointer; color: #fff; background: linear-gradient(160deg, var(--accent), var(--deep)); box-shadow: 0 14px 30px rgba(20,32,51,.18); display: flex; flex-direction: column; justify-content: flex-end; font-size: 22px; font-weight: 800; overflow: hidden; position: relative; }
button.tile img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
button.tile.has-photo::after { content: ""; position: absolute; left: 0; right: 0; bottom: 0; height: 48%; background: linear-gradient(transparent, rgba(8,12,20,.62)); pointer-events: none; }
button.tile span { position: relative; z-index: 1; }
button.tile.has-photo span { text-shadow: 0 1px 2px rgba(0,0,0,.9), 0 0 14px rgba(0,0,0,.7); }
button.product { border: 1px solid var(--line); border-radius: 28px; background: var(--card); padding: 0; overflow: hidden; text-align: left; cursor: pointer; display: flex; flex-direction: column; color: inherit; box-shadow: 0 10px 24px rgba(20,32,51,.05); }
button.product img, button.product .ph { width: 100%; height: 168px; object-fit: cover; display: block; background: var(--soft); }
button.product .meta { padding: 14px 16px 16px; width: 100%; }
button.product b { font-size: 18px; }
.price, .qtyrow b, .addr { font-family: ui-monospace, Consolas, monospace; }
.price { font-size: 26px; font-weight: 800; margin-top: 8px; }
.mi { width: 22px; height: 22px; fill: currentColor; display: block; flex: 0 0 auto; }
.back { background: transparent; border: 0; color: var(--accent); font-weight: 800; padding: 0 0 14px; cursor: pointer; display: inline-flex; align-items: center; gap: 6px; }
.stage { max-width: 440px; margin: 12px auto; background: var(--card); border-radius: 32px; padding: 22px; border: 1px solid var(--line); text-align: center; box-shadow: 0 16px 40px rgba(20,32,51,.08); }
.stage h2 { margin: 0 0 6px; font-size: 26px; }
.stage img.hero { width: 100%; height: 180px; object-fit: cover; border-radius: 20px; background: var(--soft); margin-bottom: 12px; }
.qtyrow { display: flex; align-items: center; justify-content: center; gap: 18px; margin: 8px 0; }
.qtyrow button { width: 52px; height: 52px; border-radius: 16px; border: 1px solid var(--line); background: var(--soft); color: var(--ink); font-size: 28px; font-weight: 800; cursor: pointer; display: inline-flex; align-items: center; justify-content: center; }
.qtyrow .mi { width: 28px; height: 28px; }
.qtyrow b { font-size: 32px; min-width: 36px; }
button.checkout, a.pay { display: flex; align-items: center; justify-content: center; gap: 8px; width: 100%; background: var(--accent); color: #fff; text-decoration: none; border: 0; border-radius: 16px; padding: 16px 18px; font-size: 16px; font-weight: 800; cursor: pointer; margin-top: 12px; }
button.ghost { display: inline-flex; align-items: center; justify-content: center; gap: 8px; background: transparent; border: 1px solid var(--line); color: var(--ink); border-radius: 16px; padding: 10px 14px; cursor: pointer; margin-top: 10px; }
body.is-pay main { padding: 8px 14px 16px; }
body.is-pay header { padding: 8px 16px; }
body.is-pay header h1 { font-size: 18px; }
body.is-pay .back { padding-bottom: 6px; }
.paybox { max-width: 400px; margin: 0 auto; background: var(--card); border-radius: 24px; padding: 14px 14px 16px; border: 1px solid var(--line); text-align: center; box-shadow: 0 12px 28px rgba(20,32,51,.08); }
.paybox h2 { margin: 0; font-size: 20px; }
.paybox .price { font-size: 22px; margin: 2px 0 8px; }
.qr { width: min(156px, 42vw); height: auto; background: #fff; border-radius: 14px; padding: 6px; display: block; margin: 0 auto; }
.addrrow { display: flex; align-items: center; gap: 8px; margin-top: 10px; padding: 4px 4px 4px 12px; border: 1px solid var(--line); border-radius: 14px; background: var(--soft); }
.addrrow .addr { flex: 1; min-width: 0; margin: 0; text-align: left; word-break: break-all; color: var(--ink); font-size: 12px; line-height: 1.35; }
.addrrow button { margin: 0; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 12px; background: var(--card); color: var(--ink); cursor: pointer; display: inline-flex; align-items: center; justify-content: center; flex: 0 0 auto; }
.live { display: flex; gap: 8px; align-items: center; justify-content: center; margin: 0 0 8px; color: var(--accent); font-weight: 700; font-size: 14px; }
.spin { width: 16px; height: 16px; border-radius: 50%; border: 2px solid color-mix(in srgb, var(--accent) 28%, transparent); border-top-color: var(--accent); animation: spin .8s linear infinite; flex: 0 0 auto; }
@keyframes spin { to { transform: rotate(360deg); } }
.paybox a.pay, .paybox button.checkout { margin-top: 10px; padding: 12px 14px; border-radius: 14px; }
.paynote { margin: 8px 0 0; font-size: 12px; }
.ok { padding: 28px 8px 12px; }
.mark { width: 92px; height: 92px; margin: 0 auto 12px; border-radius: 50%; background: var(--soft); display: flex; align-items: center; justify-content: center; color: #047857; }
.mark .mi { width: 48px; height: 48px; }
.err { color: #8a2a1a; }
.empty { color: var(--muted); padding: 24px 0; }
.muted { color: var(--muted); }
</style>
</head>
<body>
<header>
  <h1 id="shop">Point of sale</h1>
</header>
<main>
  <button class="back" id="back" type="button" hidden></button>
  <div id="main"></div>
</main>
<script>
(function () {
  var POS_BASE = "__POS_BASE__";
  function posURL(path) {
    path = String(path || "");
    if (path.indexOf("data:") === 0 || path.indexOf("http:") === 0 || path.indexOf("https:") === 0) return path;
    if (path.charAt(0) === "/") path = path.slice(1);
    if (!POS_BASE) return "/" + path;
    var b = POS_BASE;
    if (b.charAt(b.length - 1) !== "/") b += "/";
    return b + path;
  }
  var catalog = { shop: "Shop", pay_button: true, categories: [], products: [], theme: null };
  var view = "home";
  var catId = "";
  var product = null;
  var qty = 1;
  var sale = null;
  var poll = null;
  var buying = false;
  var main = document.getElementById("main");
  var back = document.getElementById("back");

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }
  var ICONS = {
    arrow_back: "M20 11H7.83l5.58-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z",
    remove: "M19 13H5v-2h14v2z",
    add: "M19 13h-6v6h-2v-6H5v-2h6V5h2v6h6v2z",
    shopping_cart: "M7 18c-1.1 0-1.99.9-1.99 2S5.9 22 7 22s2-.9 2-2-.9-2-2-2zM1 2v2h2l3.6 7.59-1.35 2.45c-.16.28-.25.61-.25.96 0 1.1.9 2 2 2h12v-2H7.42c-.14 0-.25-.11-.25-.25l.03-.12.9-1.63h7.45c.75 0 1.41-.41 1.75-1.03l3.58-6.49c.08-.14.12-.31.12-.48 0-.55-.45-1-1-1H5.21l-.94-2H1zm16 16c-1.1 0-1.99.9-1.99 2s.89 2 1.99 2 2-.9 2-2-.9-2-2-2z",
    content_copy: "M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z",
    account_balance_wallet: "M21 18v1c0 1.1-.9 2-2 2H5c-1.11 0-2-.9-2-2V5c0-1.1.89-2 2-2h14c1.1 0 2 .9 2 2v1h-9c-1.11 0-2 .9-2 2v8c0 1.1.89 2 2 2h9zm-9-2h10V8H12v8zm4-2.5c-.83 0-1.5-.67-1.5-1.5s.67-1.5 1.5-1.5 1.5.67 1.5 1.5-.67 1.5-1.5 1.5z",
    add_shopping_cart: "M11 9h2V6h3V4h-3V1h-2v3H8v2h3v3zm-4 9c-1.1 0-1.99.9-1.99 2S5.9 22 7 22s2-.9 2-2-.9-2-2-2zm10 0c-1.1 0-1.99.9-1.99 2s.89 2 1.99 2 2-.9 2-2-.9-2-2-2zm-9.83-3.25l.03-.12.9-1.63h7.45c.75 0 1.41-.41 1.75-1.03l3.86-7.01L19.42 4h-.01l-1.1 2-2.76 5H8.53l-.13-.27L6.16 6l-.95-2-.94-2H1v2h2l3.6 7.59-1.35 2.45c-.16.28-.25.61-.25.96 0 1.1.9 2 2 2h12v-2H7.42c-.13 0-.25-.11-.25-.25z",
    check: "M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"
  };
  function iconNode(name) {
    var svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("class", "mi");
    svg.setAttribute("aria-hidden", "true");
    var path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", ICONS[name] || "");
    svg.appendChild(path);
    return svg;
  }
  function setBtn(btn, icon, label) {
    btn.textContent = "";
    if (icon) btn.appendChild(iconNode(icon));
    if (label) btn.appendChild(el("span", "", label));
  }
  function clearPoll() {
    if (poll) { clearInterval(poll); poll = null; }
  }
  function applyTheme(theme) {
    if (!theme) return;
    var root = document.documentElement.style;
    ["accent", "deep", "bg", "card", "ink", "muted", "line", "soft"].forEach(function (key) {
      if (theme[key]) root.setProperty("--" + key, theme[key]);
    });
    root.colorScheme = theme.dark ? "dark" : "light";
  }
  function maxQty(p) {
    if (!p || p.unlimited) return 10000;
    var n = Number(p.stock);
    if (!n || n < 1) return 1;
    return n > 10000 ? 10000 : n;
  }
  function lineTotal(price, q) {
    var s = String(price || "0");
    var dot = s.indexOf(".");
    var whole = dot < 0 ? s : s.slice(0, dot);
    var frac = dot < 0 ? "" : s.slice(dot + 1);
    frac = (frac + "00000000").slice(0, 8);
    var koinu = (Number(whole) * 100000000) + Number(frac);
    if (!isFinite(koinu)) return String(price || "");
    var total = koinu * q;
    var w = Math.floor(total / 100000000);
    var f = Math.round(total - (w * 100000000));
    if (!f) return String(w);
    var fs = ("00000000" + String(f)).slice(-8).replace(/0+$/, "");
    return String(w) + "." + fs;
  }
  function productsIn(id) {
    return (catalog.products || []).filter(function (p) {
      return String(p.category_id || "") === String(id || "");
    });
  }
  function getJSON(url, opts) {
    return fetch(url, opts).then(function (r) {
      return r.json().then(function (body) {
        if (!r.ok) throw new Error((body && body.error) || "Request failed");
        return body;
      });
    });
  }
  function copyText(value, btn) {
    var done = function () {
      if (btn.getAttribute("aria-label") === "Copy address") setBtn(btn, "check", "");
      else setBtn(btn, "check", "Copied");
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(value).then(done, fallback);
      return;
    }
    fallback();
    function fallback() {
      var ta = document.createElement("textarea");
      ta.value = value;
      document.body.appendChild(ta);
      ta.select();
      try { document.execCommand("copy"); done(); } catch (e) {}
      ta.remove();
    }
  }
  function grouped() {
    return (catalog.categories || []).some(function (c) { return productsIn(c.id).length; });
  }

  function render() {
    main.textContent = "";
    document.body.classList.toggle("is-pay", view === "wait" || view === "done");
    back.hidden = view === "home";
    if (view === "home") renderHome();
    else if (view === "products") renderProducts();
    else if (view === "pay") renderPay();
    else if (view === "wait") renderWait();
    else renderDone();
  }

  function renderHome() {
    document.getElementById("shop").textContent = catalog.shop || "Point of sale";
    var cats = catalog.categories || [];
    var loose = productsIn("");
    if (!cats.length || (!grouped() && loose.length)) {
      renderProductGrid(catalog.products || [], "Nothing is for sale right now.");
      return;
    }
    var grid = el("div", "grid");
    cats.forEach(function (c) { grid.appendChild(categoryTile(c)); });
    if (loose.length) grid.appendChild(categoryTile({ id: "", name: "Other" }));
    main.appendChild(grid);
  }

  function categoryTile(c) {
    var b = el("button", "tile");
    b.type = "button";
    if (c.image) {
      b.className = "tile has-photo";
      var img = document.createElement("img");
      img.src = posURL(c.image);
      img.alt = "";
      b.appendChild(img);
    }
    b.appendChild(el("span", "", c.name));
    b.addEventListener("click", function () {
      catId = c.id || "";
      view = "products";
      render();
    });
    return b;
  }

  function renderProducts() {
    var cat = (catalog.categories || []).filter(function (c) { return String(c.id) === String(catId); })[0];
    document.getElementById("shop").textContent = (cat && cat.name) || (catId ? "Products" : "Other");
    renderProductGrid(productsIn(catId), "Nothing in this category right now.");
  }

  function renderProductGrid(list, empty) {
    if (!list.length) {
      main.appendChild(el("p", "empty", empty));
      return;
    }
    var grid = el("div", "grid");
    list.forEach(function (p) {
      var b = el("button", "product");
      b.type = "button";
      if (p.image) {
        var img = document.createElement("img");
        img.src = posURL(p.image);
        img.alt = "";
        b.appendChild(img);
      } else {
        b.appendChild(el("span", "ph"));
      }
      var meta = el("span", "meta");
      meta.appendChild(el("b", "", p.name));
      meta.appendChild(el("div", "price", p.price + " Ð"));
      b.appendChild(meta);
      b.addEventListener("click", function () {
        product = p;
        qty = 1;
        view = "pay";
        render();
      });
      grid.appendChild(b);
    });
    main.appendChild(grid);
  }

  function renderPay() {
    if (!product) { view = "home"; render(); return; }
    document.getElementById("shop").textContent = product.name || "Checkout";
    var stage = el("div", "stage");
    if (product.image) {
      var img = document.createElement("img");
      img.className = "hero";
      img.src = posURL(product.image);
      img.alt = "";
      stage.appendChild(img);
    }
    stage.appendChild(el("h2", "", product.name));
    stage.appendChild(el("p", "muted", product.price + " DOGE each"));
    var row = el("div", "qtyrow");
    var minus = el("button", "");
    minus.type = "button";
    minus.setAttribute("aria-label", "Fewer");
    setBtn(minus, "remove", "");
    var count = el("b", "", String(qty));
    var plus = el("button", "");
    plus.type = "button";
    plus.setAttribute("aria-label", "More");
    setBtn(plus, "add", "");
    var total = el("div", "price", lineTotal(product.price, qty) + " DOGE");
    function paintQty() {
      count.textContent = String(qty);
      total.textContent = lineTotal(product.price, qty) + " DOGE";
    }
    minus.addEventListener("click", function () { if (qty > 1) { qty--; paintQty(); } });
    plus.addEventListener("click", function () { if (qty < maxQty(product)) { qty++; paintQty(); } });
    row.append(minus, count, plus);
    var go = el("button", "checkout");
    go.type = "button";
    setBtn(go, "shopping_cart", "Checkout");
    var err = el("p", "err", "");
    go.addEventListener("click", function () {
      buying = true;
      go.disabled = true;
      setBtn(go, "shopping_cart", "Preparing payment");
      err.textContent = "";
      getJSON(posURL("buy"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: product.id, qty: qty })
      }).then(function (body) {
        buying = false;
        sale = body;
        view = body.paid ? "done" : "wait";
        render();
      }).catch(function (e) {
        buying = false;
        err.textContent = e.message;
        go.disabled = false;
        setBtn(go, "shopping_cart", "Checkout");
      });
    });
    stage.append(row, total, go, err);
    main.appendChild(stage);
  }

  function renderWait() {
    if (!sale) { view = "home"; render(); return; }
    if (sale.paid) { view = "done"; render(); return; }
    document.getElementById("shop").textContent = "Payment";
    var box = el("div", "paybox");
    var status = el("p", "live");
    status.appendChild(el("span", "spin"));
    var statusText = el("span", "live-text", sale.status_text || "Waiting for payment.");
    status.appendChild(statusText);
    box.appendChild(status);
    box.appendChild(el("h2", "", sale.name || "Payment"));
    box.appendChild(el("div", "price", (sale.total || "") + " DOGE"));
    if (sale.qr) {
      var img = document.createElement("img");
      img.className = "qr";
      img.alt = "Payment QR code";
      img.src = sale.qr;
      box.appendChild(img);
    }
    if (sale.address) {
      var row = el("div", "addrrow");
      row.appendChild(el("div", "addr", sale.address));
      var copy = el("button", "");
      copy.type = "button";
      copy.setAttribute("aria-label", "Copy address");
      copy.title = "Copy address";
      setBtn(copy, "content_copy", "");
      copy.addEventListener("click", function () {
        copyText(sale.address, copy);
      });
      row.appendChild(copy);
      box.appendChild(row);
    }
    if (sale.pay_button && sale.uri) {
      var a = document.createElement("a");
      a.className = "pay";
      a.href = sale.uri;
      setBtn(a, "account_balance_wallet", "Pay with a wallet");
      box.appendChild(a);
    }
    box.appendChild(el("p", "muted paynote", "Leave this open until the payment is seen."));
    main.appendChild(box);
    clearPoll();
    function checkPay() {
      getJSON(posURL("order?id=" + encodeURIComponent(sale.id))).then(function (body) {
        sale = body;
        if (body.paid) { clearPoll(); view = "done"; render(); return; }
        if (statusText) statusText.textContent = body.status_text || "";
        var link = box.querySelector("a.pay");
        if (body.pay_button && body.uri) {
          if (!link) {
            link = document.createElement("a");
            link.className = "pay";
            setBtn(link, "account_balance_wallet", "Pay with a wallet");
            box.insertBefore(link, box.querySelector(".paynote"));
          }
          link.href = body.uri;
          link.hidden = false;
        } else if (link) {
          link.hidden = true;
        }
      }).catch(function () {});
    }
    checkPay();
    poll = setInterval(checkPay, 2000);
  }

  function renderDone() {
    clearPoll();
    document.getElementById("shop").textContent = "Paid";
    var box = el("div", "stage ok");
    var mark = el("div", "mark");
    mark.appendChild(iconNode("check"));
    box.appendChild(mark);
    box.appendChild(el("h2", "", (sale && sale.name) || "Thank you"));
    box.appendChild(el("p", "muted", (sale && sale.status_text) || "Paid. Thank you."));
    var again = el("button", "checkout");
    again.type = "button";
    setBtn(again, "add_shopping_cart", "New sale");
    again.addEventListener("click", function () {
      sale = null;
      product = null;
      view = "home";
      loadCatalog();
    });
    box.appendChild(again);
    main.appendChild(box);
  }

  function loadCatalog() {
    return getJSON(posURL("catalog")).then(function (c) {
      catalog = c || catalog;
      applyTheme(catalog.theme);
      document.title = catalog.shop || "Shop";
      if (view === "home") document.getElementById("shop").textContent = catalog.shop || "Point of sale";
      render();
    });
  }

  setBtn(back, "arrow_back", "Back");
  back.addEventListener("click", function () {
    clearPoll();
    if (view === "pay" && grouped()) view = "products";
    else if (view === "wait") view = "pay";
    else view = "home";
    render();
  });

  loadCatalog().catch(function (e) {
    main.appendChild(el("p", "err", e.message));
  });
  setInterval(function () {
    if (buying || view === "wait" || view === "done") return;
    getJSON(posURL("theme")).then(applyTheme).catch(function () {});
  }, 8000);
})();
</script>
</body>
</html>
`
