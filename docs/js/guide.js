(function () {
  "use strict";

  var BASE = new URL(".", window.location.href);
  var MD_ROOT = new URL("../md/", BASE);
  var manifestCache = null;
  var historyStack = [];
  var currentPath = "";
  var fileBundleReady = null;

  function isFileProtocol() {
    return window.location.protocol === "file:";
  }

  function $(id) {
    return document.getElementById(id);
  }

  function escapeHtml(s) {
    return String(s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function loadScript(src) {
    return new Promise(function (resolve, reject) {
      var s = document.createElement("script");
      s.src = src;
      s.async = true;
      s.onload = function () { resolve(); };
      s.onerror = function () { reject(new Error("Failed to load " + src)); };
      document.head.appendChild(s);
    });
  }

  function ensureFileBundles() {
    if (!isFileProtocol()) return Promise.resolve();
    if (window.DogeGoGuideManifest && window.DogeGoGuideMarkdown) return Promise.resolve();
    if (fileBundleReady) return fileBundleReady;
    fileBundleReady = Promise.resolve()
      .then(function () {
        if (!window.DogeGoGuideManifest) return loadScript(new URL("manifest.js", BASE).href);
      })
      .then(function () {
        if (!window.DogeGoGuideMarkdown) return loadScript(new URL("content-bundle.js", BASE).href);
      })
      .then(function () {
        if (!window.DogeGoGuideSearch) return loadScript(new URL("search-index.js", BASE).href);
      });
    return fileBundleReady;
  }

  function normalizePath(p) {
    p = String(p || "").trim().replace(/\\/g, "/").replace(/^\/+/, "");
    while (p.indexOf("./") === 0) p = p.slice(2);
    var parts = [];
    p.split("/").forEach(function (seg) {
      if (!seg || seg === ".") return;
      if (seg === "..") {
        if (parts.length) parts.pop();
        return;
      }
      parts.push(seg);
    });
    return parts.join("/");
  }

  function resolveHref(basePath, href) {
    href = String(href || "").trim();
    if (!href) return null;
    if (/^https?:\/\//i.test(href) || /^mailto:/i.test(href)) {
      return { external: true, href: href };
    }
    if (href.charAt(0) === "#") {
      // In-doc anchors only (not our file:// path hash)
      if (href.indexOf("doc=") === 1) return null;
      return { path: normalizePath(basePath), anchor: href };
    }
    var hash = "";
    var hashIdx = href.indexOf("#");
    if (hashIdx >= 0) {
      hash = href.slice(hashIdx);
      href = href.slice(0, hashIdx);
    }
    if (!href) return { path: normalizePath(basePath), anchor: hash };
    if (!/\.md$/i.test(href)) return null;
    var baseDir = normalizePath(basePath).split("/").slice(0, -1).join("/");
    var joined = normalizePath((baseDir ? baseDir + "/" : "") + href);
    return { path: joined, anchor: hash };
  }

  function readDocLocation() {
    if (isFileProtocol()) {
      var h = (window.location.hash || "").replace(/^#/, "");
      var doc = "";
      var anchor = "";
      if (h.indexOf("doc=") === 0) {
        var amp = h.indexOf("&h=");
        if (amp >= 0) {
          doc = decodeURIComponent(h.slice(4, amp));
          anchor = decodeURIComponent(h.slice(amp + 3));
        } else {
          doc = decodeURIComponent(h.slice(4));
        }
      } else if (h && /\.md$/i.test(h.split("&")[0])) {
        doc = decodeURIComponent(h.split("&")[0]);
      }
      return { path: doc, anchor: anchor };
    }
    var url = new URL(window.location.href);
    return {
      path: url.searchParams.get("path") || "",
      anchor: (url.hash || "").replace(/^#/, "")
    };
  }

  function readPathFromLocation() {
    return readDocLocation().path;
  }

  function anchorHash(anchor) {
    return String(anchor || "").replace(/^#/, "");
  }

  function setQueryPath(path, replace, anchor) {
    var hash = anchorHash(anchor);
    var state = { path: path, anchor: hash };
    if (isFileProtocol()) {
      var next = path ? "#doc=" + encodeURIComponent(path) : "#";
      if (hash) next += "&h=" + encodeURIComponent(hash);
      if (replace) {
        try { history.replaceState(state, "", next); } catch (_) { window.location.hash = next; }
      } else {
        try { history.pushState(state, "", next); } catch (_) { window.location.hash = next; }
      }
      return;
    }
    var url = new URL(window.location.href);
    if (path) url.searchParams.set("path", path);
    else url.searchParams.delete("path");
    url.hash = hash ? hash : "";
    if (replace) history.replaceState(state, "", url);
    else history.pushState(state, "", url);
  }

  function docHref(path, anchor) {
    var hash = anchorHash(anchor);
    if (isFileProtocol()) {
      var next = "#doc=" + encodeURIComponent(path || "");
      if (hash) next += "&h=" + encodeURIComponent(hash);
      return next;
    }
    var href = "?path=" + encodeURIComponent(path || "");
    if (hash) href += "#" + encodeURIComponent(hash);
    return href;
  }

  function ensureMarked() {
    if (!window.marked) return;
    if (window.marked.__dogegoGuide) return;
    if (typeof window.marked.setOptions === "function") {
      window.marked.setOptions({ gfm: true, breaks: false });
    }
    window.marked.__dogegoGuide = true;
  }

  function renderMath(root) {
    if (!root || typeof window.renderMathInElement !== "function") return;
    try {
      window.renderMathInElement(root, {
        delimiters: [
          { left: "$$", right: "$$", display: true },
          { left: "\\[", right: "\\]", display: true },
          { left: "$", right: "$", display: false },
          { left: "\\(", right: "\\)", display: false }
        ],
        throwOnError: false,
        strict: "ignore"
      });
    } catch (_) { /* ignore */ }
  }

  // Keep $$ / $ math intact so marked does not turn _ into <em>.
  function extractMath(md) {
    var slots = [];
    var out = String(md || "").replace(/\$\$[\s\S]+?\$\$/g, function (m) {
      var i = slots.length;
      slots.push(m);
      return "@@DOGEGO_MATH_" + i + "@@";
    });
    out = out.replace(/(^|[^\\$])\$([^$\n]+?)\$/g, function (_, pre, body) {
      var i = slots.length;
      slots.push("$" + body + "$");
      return pre + "@@DOGEGO_MATH_" + i + "@@";
    });
    return { md: out, slots: slots };
  }

  function restoreMath(html, slots) {
    return String(html || "").replace(/@@DOGEGO_MATH_(\d+)@@/g, function (_, i) {
      return slots[+i] || "";
    });
  }

  function wrapGuideTables(root) {
    if (!root) return;
    root.querySelectorAll("table").forEach(function (table) {
      if (table.parentElement && table.parentElement.classList.contains("guide-table-scroll")) return;
      var wrap = document.createElement("div");
      wrap.className = "guide-table-scroll";
      wrap.setAttribute("role", "region");
      wrap.setAttribute("aria-label", "Table");
      table.parentNode.insertBefore(wrap, table);
      wrap.appendChild(table);
    });
  }

  function parseMarkdown(md) {
    ensureMarked();
    var extracted = extractMath(md);
    var html;
    if (window.marked && typeof window.marked.parse === "function") {
      html = window.marked.parse(extracted.md);
    } else {
      html = "<pre>" + escapeHtml(md) + "</pre>";
    }
    return restoreMath(html, extracted.slots);
  }

  // Same slug rules as core/ui/static/app.js assignDocHeadingIds and the search index.
  function assignHeadingIds(root) {
    if (!root) return;
    var used = new Set();
    root.querySelectorAll("h1, h2, h3, h4, h5, h6").forEach(function (h) {
      if (h.id) { used.add(h.id); return; }
      var slug = headingSlugFromText(h.textContent || "");
      var id = slug;
      var n = 1;
      while (used.has(id)) id = slug + "-" + (n++);
      used.add(id);
      h.id = id;
    });
  }

  function headingSlugFromText(text) {
    var slug = String(text || "").trim().toLowerCase()
      .replace(/[^\p{L}\p{N}\s_-]/gu, "")
      .replace(/\s+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "");
    return slug || "section";
  }

  function scrollToAnchor(anchor) {
    if (!anchor || anchor === "#") return;
    var id = anchor.replace(/^#/, "");
    var el = document.getElementById(id) || document.querySelector('[id="' + id.replace(/"/g, "") + '"]');
    if (el) el.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function bindDocLinks(basePath) {
    var body = $("guide-doc");
    if (!body) return;
    body.querySelectorAll("a[href]").forEach(function (a) {
      var href = (a.getAttribute("href") || "").trim();
      if (!href) return;
      if (/^https?:\/\//i.test(href) || /^mailto:/i.test(href)) {
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        return;
      }
      a.addEventListener("click", function (ev) {
        ev.preventDefault();
        var resolved = resolveHref(basePath, href);
        if (!resolved) return;
        if (resolved.external) {
          window.open(resolved.href, "_blank", "noopener,noreferrer");
          return;
        }
        if (resolved.anchor && (!resolved.path || resolved.path === normalizePath(basePath))) {
          scrollToAnchor(resolved.anchor);
          setQueryPath(normalizePath(basePath), true, resolved.anchor);
          return;
        }
        openDoc(resolved.path, { anchor: resolved.anchor, push: true });
      });
    });
  }

  function markActiveLink(path) {
    document.querySelectorAll(".guide-rail-links a").forEach(function (a) {
      var p = a.getAttribute("data-path") || "";
      a.classList.toggle("is-active", p === path);
    });
  }

  var searchHits = null;
  var searchLoad = null;

  function loadSearchIndex() {
    if (searchHits) return Promise.resolve(searchHits);
    if (searchLoad) return searchLoad;
    searchLoad = ensureFileBundles().then(function () {
      if (window.DogeGoGuideSearch) {
        searchHits = window.DogeGoGuideSearch;
        return searchHits;
      }
      return fetch(new URL("search-index.json", BASE).href, { cache: "no-store" }).then(function (r) {
        if (!r.ok) throw new Error("HTTP " + r.status);
        return r.json();
      }).then(function (data) {
        searchHits = (data && data.hits) || [];
        return searchHits;
      });
    }).catch(function () {
      searchHits = [];
      return searchHits;
    });
    return searchLoad;
  }

  function snippetAround(text, terms) {
    text = String(text || "");
    var lower = text.toLowerCase();
    var at = -1;
    terms.forEach(function (t) {
      var i = lower.indexOf(t);
      if (i >= 0 && (at < 0 || i < at)) at = i;
    });
    if (at < 0) return text.slice(0, 160);
    var start = Math.max(0, at - 48);
    var end = Math.min(text.length, at + 120);
    var s = text.slice(start, end).trim();
    if (start > 0) s = "…" + s;
    if (end < text.length) s += "…";
    return s;
  }

  function termEsc(t) {
    return String(t || "").replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  }

  // Short words must match a whole word so "of" does not hit "off".
  function blobHasTerm(blob, t) {
    if (!t) return false;
    if (t.length >= 4) return blob.indexOf(t) >= 0;
    return new RegExp("(^|[^\\p{L}\\p{N}_])" + termEsc(t) + "($|[^\\p{L}\\p{N}_])", "iu").test(blob);
  }

  function highlightTerms(text, terms) {
    var html = escapeHtml(text);
    terms.forEach(function (t) {
      if (!t) return;
      var re = t.length >= 4
        ? new RegExp("(" + termEsc(t) + ")", "ig")
        : new RegExp("(^|[^\\p{L}\\p{N}_])(" + termEsc(t) + ")(?=$|[^\\p{L}\\p{N}_])", "igu");
      html = html.replace(re, t.length >= 4 ? "<mark>$1</mark>" : "$1<mark>$2</mark>");
    });
    return html;
  }

  function renderSearchHits(q) {
    var box = $("guide-search-results");
    if (!box) return;
    q = String(q || "").trim().toLowerCase();
    var terms = q.split(/\s+/).filter(function (t) { return t.length > 0; });
    if (q.length < 2) {
      box.hidden = true;
      box.innerHTML = "";
      return;
    }
    box.hidden = false;
    box.innerHTML = "<p class=\"guide-search-status\">Searching…</p>";
    loadSearchIndex().then(function (hits) {
      if (($("guide-search") && $("guide-search").value || "").trim().toLowerCase() !== q) return;
      var ranked = [];
      (hits || []).forEach(function (hit) {
        var blob = ((hit.path || "") + " " + (hit.title || "") + " " + (hit.heading || "") + " " + (hit.text || "")).toLowerCase();
        for (var i = 0; i < terms.length; i++) {
          if (!blobHasTerm(blob, terms[i])) return;
        }
        var heading = (hit.heading || "").toLowerCase();
        var title = (hit.title || "").toLowerCase();
        var score = 0;
        if (blobHasTerm(heading, q) || heading.indexOf(q) >= 0) score += 50;
        if (blobHasTerm(title, q) || title.indexOf(q) >= 0) score += 20;
        if ((hit.path || "").toLowerCase().indexOf(q) >= 0) score += 10;
        terms.forEach(function (t) {
          if (blobHasTerm(heading, t)) score += 8;
          if (blobHasTerm((hit.text || "").toLowerCase(), t)) score += 1;
        });
        ranked.push({ hit: hit, score: score });
      });
      ranked.sort(function (a, b) {
        if (b.score !== a.score) return b.score - a.score;
        var ap = a.hit.path + "#" + a.hit.anchor;
        var bp = b.hit.path + "#" + b.hit.anchor;
        return ap < bp ? -1 : ap > bp ? 1 : 0;
      });
      var seen = {};
      var picked = [];
      ranked.forEach(function (row) {
        var key = row.hit.path + "#" + (row.hit.anchor || "");
        if (seen[key]) return;
        seen[key] = true;
        picked.push(row.hit);
      });
      var shown = picked.slice(0, 40);
      if (!shown.length) {
        box.innerHTML = "<p class=\"guide-search-status\">No matching section.</p>";
        return;
      }
      var status = document.createElement("p");
      status.className = "guide-search-status";
      status.textContent = shown.length < picked.length
        ? "Showing " + shown.length + " of " + picked.length + " sections"
        : picked.length + (picked.length === 1 ? " section" : " sections");
      box.innerHTML = "";
      box.appendChild(status);
      shown.forEach(function (hit) {
        var a = document.createElement("a");
        a.className = "guide-search-hit";
        a.href = docHref(hit.path, hit.anchor);
        var snippet = snippetAround(hit.text || "", terms);
        a.innerHTML =
          "<span class=\"guide-search-hit-doc\">" + escapeHtml(hit.path || "") + "</span>" +
          "<span class=\"guide-search-hit-heading\">" + highlightTerms(hit.heading || hit.title || "", terms) + "</span>" +
          (snippet ? "<span class=\"guide-search-hit-text\">" + highlightTerms(snippet, terms) + "</span>" : "");
        a.addEventListener("click", function (ev) {
          if (ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey || ev.button !== 0) return;
          ev.preventDefault();
          openDoc(hit.path || "", { push: true, anchor: hit.anchor ? "#" + hit.anchor : "" });
          setTocOpen(false);
        });
        box.appendChild(a);
      });
    });
  }

  function filterRail(q) {
    q = String(q || "").trim().toLowerCase();
    document.querySelectorAll(".guide-rail-section").forEach(function (sec) {
      var title = ((sec.querySelector(".guide-rail-section-copy h2") || {}).textContent || "").toLowerCase();
      var body = ((sec.querySelector(".guide-rail-section-copy p") || {}).textContent || "").toLowerCase();
      var links = sec.querySelectorAll(".guide-rail-links li");
      var any = false;
      links.forEach(function (li) {
        var text = (li.textContent || "").toLowerCase();
        var show = !q || text.indexOf(q) >= 0 || title.indexOf(q) >= 0 || body.indexOf(q) >= 0;
        li.hidden = !show;
        if (show) any = true;
      });
      sec.hidden = !!(q && !any);
    });
  }

  function sectionIcon(sec) {
    return escapeHtml(sec.icon || "folder");
  }

  function renderRail(manifest) {
    var root = $("guide-rail-sections");
    if (!root) return;
    root.innerHTML = "";
    (manifest.sections || []).forEach(function (sec) {
      var wrap = document.createElement("section");
      wrap.className = "guide-rail-section";
      wrap.innerHTML =
        '<div class="guide-rail-section-head">' +
        '<span class="guide-rail-section-icon" aria-hidden="true"><span class="material-icons-round">' +
        sectionIcon(sec) +
        "</span></span>" +
        '<div class="guide-rail-section-copy">' +
        "<h2>" +
        escapeHtml(sec.title || "") +
        "</h2>" +
        (sec.body ? "<p>" + escapeHtml(sec.body) + "</p>" : "") +
        "</div></div>" +
        '<ul class="guide-rail-links"></ul>';
      var ul = wrap.querySelector("ul");
      (sec.links || []).forEach(function (link) {
        var li = document.createElement("li");
        var a = document.createElement("a");
        a.href = isFileProtocol()
          ? "#doc=" + encodeURIComponent(link.path || "")
          : "?path=" + encodeURIComponent(link.path || "");
        a.setAttribute("data-path", link.path || "");
        a.innerHTML =
          '<span class="material-icons-round guide-link-icon" aria-hidden="true">description</span>' +
          '<span class="guide-link-label">' +
          escapeHtml(link.label || link.path || "") +
          "</span>" +
          '<span class="material-icons-round guide-link-chevron" aria-hidden="true">chevron_right</span>';
        a.addEventListener("click", function (ev) {
          ev.preventDefault();
          openDoc(link.path || "", { push: true });
          setTocOpen(false);
        });
        li.appendChild(a);
        ul.appendChild(li);
      });
      root.appendChild(wrap);
    });
  }

  function setTocOpen(open) {
    var layout = $("guide-main");
    var toggle = $("guide-toc-toggle");
    var backdrop = $("guide-toc-backdrop");
    var closeBtn = $("guide-toc-close");
    if (!layout) return;
    layout.classList.toggle("guide-toc-open", !!open);
    document.body.classList.toggle("guide-toc-lock", !!open);
    if (toggle) {
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
    }
    if (backdrop) {
      backdrop.hidden = !open;
      backdrop.setAttribute("aria-hidden", open ? "false" : "true");
    }
    if (closeBtn) closeBtn.tabIndex = open ? 0 : -1;
  }

  function bindTocDrawer() {
    var toggle = $("guide-toc-toggle");
    var backdrop = $("guide-toc-backdrop");
    var closeBtn = $("guide-toc-close");
    if (toggle) {
      toggle.addEventListener("click", function () {
        var layout = $("guide-main");
        setTocOpen(!(layout && layout.classList.contains("guide-toc-open")));
      });
    }
    if (backdrop) {
      backdrop.addEventListener("click", function () {
        setTocOpen(false);
      });
    }
    if (closeBtn) {
      closeBtn.addEventListener("click", function () {
        setTocOpen(false);
      });
    }
    window.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape") setTocOpen(false);
    });
    window.addEventListener("resize", function () {
      if (window.matchMedia("(min-width: 961px)").matches) setTocOpen(false);
    });
  }

  async function loadManifest() {
    if (manifestCache) return manifestCache;
    await ensureFileBundles();
    if (window.DogeGoGuideManifest) {
      manifestCache = window.DogeGoGuideManifest;
      return manifestCache;
    }
    var r = await fetch(new URL("manifest.json", BASE).href + "?ts=" + Date.now(), { cache: "no-store" });
    if (!r.ok) throw new Error("Could not load docs index (HTTP " + r.status + ")");
    manifestCache = await r.json();
    return manifestCache;
  }

  async function loadMarkdown(path) {
    await ensureFileBundles();
    if (window.DogeGoGuideMarkdown && Object.prototype.hasOwnProperty.call(window.DogeGoGuideMarkdown, path)) {
      return window.DogeGoGuideMarkdown[path];
    }
    if (isFileProtocol()) {
      throw new Error("Document not in local bundle: " + path + ". Run: node docs/scripts/sync-guide-md.js");
    }
    var url = new URL(path, MD_ROOT).href;
    var r = await fetch(url + (url.indexOf("?") >= 0 ? "&" : "?") + "ts=" + Date.now(), { cache: "no-store" });
    if (!r.ok) throw new Error("Document not found: " + path);
    return r.text();
  }

  async function openDoc(rel, opts) {
    opts = opts || {};
    var path = normalizePath(rel);
    var body = $("guide-doc");
    var crumb = $("guide-crumb");
    var title = $("guide-doc-title");
    if (!body) return;
    if (!path) {
      body.className = "guide-empty";
      body.textContent = "Pick a document from the list.";
      return;
    }
    body.className = "guide-doc markdown-body";
    body.innerHTML = "<p class=\"label\">Loading…</p>";
    if (crumb) crumb.textContent = path;
    markActiveLink(path);

    try {
      var md = await loadMarkdown(path);
      if (window.marked && typeof window.marked.parse === "function") {
        body.innerHTML = parseMarkdown(md);
      } else {
        body.innerHTML = "<pre>" + escapeHtml(md) + "</pre>";
      }
      renderMath(body);
      wrapGuideTables(body);
      if (title) {
        var h1 = body.querySelector("h1");
        title.textContent = h1 ? h1.textContent : path;
      }
      document.title = (title && title.textContent ? title.textContent + " · " : "") + "DogeGo Docs";
      assignHeadingIds(body);
      bindDocLinks(path);
      if (opts.push) {
        if (currentPath && historyStack[historyStack.length - 1] !== currentPath) {
          historyStack.push(currentPath);
        }
        setQueryPath(path, false, opts.anchor);
      } else if (opts.replace) {
        setQueryPath(path, true, opts.anchor);
      }
      currentPath = path;
      if (opts.anchor) scrollToAnchor(opts.anchor);
      else window.scrollTo({ top: 0, behavior: "smooth" });
    } catch (e) {
      body.className = "guide-error";
      var msg = e.message || String(e);
      if (isFileProtocol()) {
        msg += " Prefer HTTP preview: from repo root run npx serve docs then open http://localhost:3000/guide/";
      }
      body.textContent = msg;
    }
  }

  function goBack() {
    if (historyStack.length) {
      var prev = historyStack.pop();
      openDoc(prev, { replace: true });
      return;
    }
    window.location.href = "../";
  }

  async function boot() {
    bindTocDrawer();
    var search = $("guide-search");
    if (search) {
      search.addEventListener("input", function () {
        filterRail(search.value);
        renderSearchHits(search.value);
      });
    }
    var back = $("guide-back");
    if (back) back.addEventListener("click", goBack);
    var home = $("guide-home-doc");
    if (home) {
      home.addEventListener("click", function () {
        openDoc((manifestCache && manifestCache.defaultPath) || "docs/DOCUMENTATION.md", { push: true });
      });
    }

    window.addEventListener("popstate", function (ev) {
      var loc = readDocLocation();
      var p = (ev.state && ev.state.path) || loc.path;
      var anchor = (ev.state && ev.state.anchor) || loc.anchor;
      if (p) openDoc(p, { replace: true, anchor: anchor ? "#" + anchor : "" });
    });
    window.addEventListener("hashchange", function () {
      if (!isFileProtocol()) return;
      var loc = readDocLocation();
      if (!loc.path || loc.path === currentPath) {
        if (loc.anchor) scrollToAnchor("#" + loc.anchor);
        return;
      }
      openDoc(loc.path, { replace: true, anchor: loc.anchor ? "#" + loc.anchor : "" });
    });

    try {
      var manifest = await loadManifest();
      var heroTitle = $("guide-hero-title");
      var heroLead = $("guide-hero-lead");
      if (heroTitle && manifest.title) heroTitle.textContent = manifest.title;
      if (heroLead && manifest.subtitle) heroLead.textContent = manifest.subtitle;
      renderRail(manifest);
      var loc = readDocLocation();
      var initial =
        loc.path ||
        manifest.defaultPath ||
        "docs/DOCUMENTATION.md";
      await openDoc(initial, { replace: true, anchor: loc.anchor ? "#" + loc.anchor : "" });
    } catch (e) {
      var body = $("guide-doc");
      if (body) {
        body.className = "guide-error";
        var msg = e.message || String(e);
        if (isFileProtocol()) {
          msg += " Prefer HTTP preview: from repo root run npx serve docs then open http://localhost:3000/guide/";
        }
        body.textContent = msg;
      }
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
