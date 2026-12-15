/*
 * Copyright (c) 2026 Paulo Vidal (https://x.com/inevitable360, https://github.com/qlpqlp)
 *
 * SPDX-License-Identifier: MIT
 * See LICENSE for copyright attribution to upstream Bitcoin/Dogecoin Core.
 */
/* Settings list editors: update sources, DNS seeds, own peers, allowed RPC clients.
 * Each editor is a list of rows the operator can add, edit, switch off or remove.
 * app.js calls applyConfig / applyRuntime when the form loads and collect when it saves. */
(function (global) {
  "use strict";

  var DEFAULT_REPO = "dogego-org/dogego";

  function $(id) {
    return document.getElementById(id);
  }

  function tr(key, fallback, params) {
    var s = null;
    if (global.DogeGoI18n && global.DogeGoI18n.t) {
      var got = global.DogeGoI18n.t("settingsLists." + key);
      if (got && got !== "settingsLists." + key) s = got;
    }
    if (s == null) s = fallback;
    if (params) {
      Object.keys(params).forEach(function (k) {
        s = s.replace(new RegExp("\\{" + k + "\\}", "g"), String(params[k]));
      });
    }
    return s;
  }

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }

  function iconButton(icon, label, cls) {
    var b = el("button", "btn btn-ghost btn-sm list-editor-btn" + (cls ? " " + cls : ""));
    b.type = "button";
    b.title = label;
    b.setAttribute("aria-label", label);
    var i = el("span", "material-icons-round", icon);
    i.setAttribute("aria-hidden", "true");
    b.appendChild(i);
    return b;
  }

  /* ---- value checks: each returns { value } or { error } ---- */

  function checkRepo(raw) {
    var r = String(raw || "").trim();
    var low = r.toLowerCase();
    ["https://github.com/", "http://github.com/", "github.com/"].some(function (p) {
      if (low.indexOf(p) === 0) {
        r = r.slice(p.length);
        return true;
      }
      return false;
    });
    var parts = r.replace(/^\/+|\/+$/g, "").split("/");
    if (parts.length >= 2) r = parts[0] + "/" + parts[1].replace(/\.git$/i, "");
    if (!/^[A-Za-z0-9][A-Za-z0-9-]{0,38}\/[A-Za-z0-9._-]{1,100}$/.test(r) || r.indexOf("..") >= 0) {
      return { error: tr("errRepo", "Write a GitHub repository as owner/name, for example dogego-org/dogego.") };
    }
    return { value: r };
  }

  function checkHost(raw) {
    var h = String(raw || "").trim().toLowerCase();
    if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/.test(h) || h.length > 253) {
      return { error: tr("errHost", "Write a hostname only, for example seed.example.org. No port, no http://.") };
    }
    return { value: h };
  }

  function checkPeer(raw) {
    var p = String(raw || "").trim();
    if (!p || /[\s\/\\]/.test(p) || p.length > 260) {
      return { error: tr("errPeer", "Write a host or host:port, for example 192.168.1.20:22556 or node.example.org.") };
    }
    var m = p.match(/:(\d+)$/);
    if (m && p.indexOf("]") < 0 && p.split(":").length === 2) {
      var port = parseInt(m[1], 10);
      if (!(port > 0 && port < 65536)) {
        return { error: tr("errPort", "The port must be between 1 and 65535.") };
      }
    }
    return { value: p };
  }

  function checkAllowIP(raw) {
    var a = String(raw || "").trim();
    if (!a || !/^[0-9a-fA-F:.]+(\/\d{1,3})?$/.test(a)) {
      return { error: tr("errAllow", "Write an IP address or a network, for example 192.168.1.80 or 192.168.1.0/24.") };
    }
    return { value: a };
  }

  /* ---- the editor ---- */

  function ListEditor(root, opts) {
    this.root = root;
    this.opts = opts || {};
    this.items = [];
    this.editing = -1;
    this.disabled = false;
    this.build();
  }

  /* canToggle: some lists only let certain rows be switched off (built-in seeds). */
  ListEditor.prototype.canToggle = function (item) {
    if (!this.opts.toggle) return false;
    return this.opts.canToggle ? !!this.opts.canToggle(item) : true;
  };

  ListEditor.prototype.build = function () {
    var self = this;
    this.root.textContent = "";
    this.root.classList.add("list-editor");

    this.rows = el("ul", "list-editor-rows");
    this.rows.setAttribute("role", "list");
    this.empty = el("p", "list-editor-empty");
    this.error = el("p", "list-editor-error");
    this.error.setAttribute("role", "alert");
    this.error.hidden = true;

    var add = el("div", "list-editor-add");
    this.addInput = el("input", "list-editor-input");
    this.addInput.type = "text";
    this.addInput.autocomplete = "off";
    this.addInput.spellcheck = false;
    this.addInput.setAttribute("autocapitalize", "off");
    this.addBtn = el("button", "btn btn-ghost btn-sm list-editor-add-btn");
    this.addBtn.type = "button";
    var plus = el("span", "material-icons-round", "add");
    plus.setAttribute("aria-hidden", "true");
    this.addLabel = el("span");
    this.addBtn.appendChild(plus);
    this.addBtn.appendChild(document.createTextNode(" "));
    this.addBtn.appendChild(this.addLabel);
    add.appendChild(this.addInput);
    add.appendChild(this.addBtn);

    this.addBtn.addEventListener("click", function () {
      self.commitAdd(true);
    });
    this.addInput.addEventListener("keydown", function (ev) {
      if (ev.key === "Enter") {
        ev.preventDefault();
        self.commitAdd(true);
      }
    });
    this.addInput.addEventListener("input", function () {
      self.setError("");
    });

    this.root.appendChild(this.rows);
    this.root.appendChild(this.empty);
    this.root.appendChild(add);
    this.root.appendChild(this.error);
    this.render();
  };

  ListEditor.prototype.setError = function (msg) {
    this.error.textContent = msg || "";
    this.error.hidden = !msg;
  };

  ListEditor.prototype.key = function (v) {
    return String(v || "").toLowerCase();
  };

  ListEditor.prototype.indexOfValue = function (v, skip) {
    var k = this.key(v);
    for (var i = 0; i < this.items.length; i++) {
      if (i !== skip && this.key(this.items[i].value) === k) return i;
    }
    return -1;
  };

  ListEditor.prototype.changed = function () {
    if (typeof this.opts.onChange === "function") this.opts.onChange(this);
  };

  /* commitAdd adds what is typed in the add box. It returns false when the text is not valid. */
  ListEditor.prototype.commitAdd = function (focusBack) {
    var raw = this.addInput.value;
    if (!String(raw).trim()) {
      this.setError("");
      return true;
    }
    var res = this.opts.check ? this.opts.check(raw) : { value: String(raw).trim() };
    if (res.error) {
      this.setError(res.error);
      return false;
    }
    var at = this.indexOfValue(res.value, -1);
    if (at >= 0) {
      // Already listed: switch the row on instead of adding it twice.
      if (this.canToggle(this.items[at]) && !this.items[at].enabled) {
        this.items[at].enabled = true;
      } else {
        this.setError(tr("errDuplicate", "{value} is already in the list.", { value: res.value }));
        return false;
      }
    } else {
      if (this.opts.max && this.items.length >= this.opts.max) {
        this.setError(tr("errMax", "This list holds at most {n} rows.", { n: this.opts.max }));
        return false;
      }
      this.items.push({ value: res.value, enabled: true, builtin: false });
    }
    this.addInput.value = "";
    this.setError("");
    this.render();
    this.changed();
    if (focusBack) this.addInput.focus();
    return true;
  };

  ListEditor.prototype.commitEdit = function (index, raw) {
    var item = this.items[index];
    if (!item) return true;
    var res = this.opts.check ? this.opts.check(raw) : { value: String(raw).trim() };
    if (res.error) {
      this.setError(res.error);
      return false;
    }
    if (this.indexOfValue(res.value, index) >= 0) {
      this.setError(tr("errDuplicate", "{value} is already in the list.", { value: res.value }));
      return false;
    }
    item.value = res.value;
    this.editing = -1;
    this.setError("");
    this.render();
    this.changed();
    return true;
  };

  ListEditor.prototype.render = function () {
    var self = this;
    var o = this.opts;
    this.rows.textContent = "";
    this.addInput.placeholder = o.placeholder ? o.placeholder() : "";
    this.addLabel.textContent = o.addLabel ? o.addLabel() : tr("add", "Add");
    this.addInput.disabled = this.disabled;
    this.addBtn.disabled = this.disabled;
    this.root.classList.toggle("is-disabled", this.disabled);

    this.items.forEach(function (item, index) {
      var li = el("li", "list-editor-row");
      li.setAttribute("role", "listitem");
      var togglable = self.canToggle(item);
      var off = (togglable && !item.enabled) || self.disabled;
      if (off) li.classList.add("is-off");

      if (o.toggle && !togglable) {
        // Keeps the values lined up with the rows that do have a switch.
        li.appendChild(el("span", "list-editor-toggle-gap"));
      } else if (o.toggle) {
        var sw = el("input", "toggle-input list-editor-toggle");
        sw.type = "checkbox";
        sw.checked = !!item.enabled;
        sw.disabled = self.disabled;
        sw.setAttribute("role", "switch");
        sw.setAttribute("aria-label", tr("toggleAria", "Use {value}", { value: item.value }));
        sw.addEventListener("change", function () {
          item.enabled = sw.checked;
          self.render();
          self.changed();
        });
        li.appendChild(sw);
      }

      if (self.editing === index) {
        var input = el("input", "list-editor-input list-editor-edit");
        input.type = "text";
        input.value = item.value;
        input.autocomplete = "off";
        input.spellcheck = false;
        input.setAttribute("aria-label", tr("editAria", "Edit {value}", { value: item.value }));
        var done = false;
        var finish = function (save) {
          if (done) return;
          if (!save) {
            done = true;
            self.editing = -1;
            self.setError("");
            self.render();
            return;
          }
          if (self.commitEdit(index, input.value)) done = true;
        };
        input.addEventListener("keydown", function (ev) {
          if (ev.key === "Enter") {
            ev.preventDefault();
            finish(true);
          } else if (ev.key === "Escape") {
            ev.preventDefault();
            finish(false);
          }
        });
        li.appendChild(input);
        var actionsE = el("span", "list-editor-actions");
        var ok = iconButton("check", tr("save", "Save"), "list-editor-ok");
        var cancel = iconButton("close", tr("cancel", "Cancel"));
        ok.addEventListener("click", function () {
          finish(true);
        });
        cancel.addEventListener("click", function () {
          finish(false);
        });
        actionsE.appendChild(ok);
        actionsE.appendChild(cancel);
        li.appendChild(actionsE);
        self.rows.appendChild(li);
        setTimeout(function () {
          input.focus();
          input.select();
        }, 0);
        return;
      }

      var value = el("span", "list-editor-value", item.value);
      value.title = item.value;
      li.appendChild(value);

      var chipText = o.chip ? o.chip(item) : "";
      if (chipText) li.appendChild(el("span", "list-editor-chip", chipText));
      if (togglable && !item.enabled) li.appendChild(el("span", "list-editor-chip is-off", tr("off", "Off")));

      var actions = el("span", "list-editor-actions");
      if (!item.builtin) {
        var edit = iconButton("edit", tr("edit", "Edit"));
        var del = iconButton("delete_outline", tr("remove", "Remove"), "list-editor-del");
        edit.disabled = self.disabled;
        del.disabled = self.disabled;
        edit.addEventListener("click", function () {
          self.editing = index;
          self.setError("");
          self.render();
        });
        del.addEventListener("click", function () {
          self.items.splice(index, 1);
          self.editing = -1;
          self.setError("");
          self.render();
          self.changed();
        });
        actions.appendChild(edit);
        actions.appendChild(del);
      }
      li.appendChild(actions);
      self.rows.appendChild(li);
    });

    var emptyText = o.emptyText ? o.emptyText() : "";
    this.empty.textContent = emptyText;
    this.empty.hidden = this.items.length > 0 || !emptyText;
  };

  ListEditor.prototype.set = function (items) {
    this.items = (items || []).map(function (it) {
      return { value: it.value, enabled: it.enabled !== false, builtin: !!it.builtin };
    });
    this.editing = -1;
    this.addInput.value = "";
    this.setError("");
    this.render();
  };

  ListEditor.prototype.setDisabled = function (off) {
    this.disabled = !!off;
    this.render();
  };

  /* flush commits text left in the add box, so Save config does not drop it. */
  ListEditor.prototype.flush = function (name) {
    if (this.disabled) return;
    if (!this.commitAdd(false)) {
      throw new Error(name + ": " + this.error.textContent);
    }
  };

  /* ---- wiring to the settings form ---- */

  var editors = {};
  var savedConfig = {};
  var runtime = {};
  var ready = false;

  function strList(v) {
    return Array.isArray(v) ? v.map(function (s) { return String(s || "").trim(); }).filter(Boolean) : [];
  }

  function builtinSeeds() {
    return strList(runtime.dns_seeds_builtin).map(function (s) { return s.toLowerCase(); });
  }

  function defaultRepo() {
    return String(runtime.update_source_default || DEFAULT_REPO);
  }

  function init() {
    if (ready) return true;
    if (!$("st-update-sources") && !$("st-dns-seeds") && !$("st-addnodes") && !$("st-rpc-allow-list")) return false;
    ready = true;

    if ($("st-update-sources")) {
      editors.sources = new ListEditor($("st-update-sources"), {
        toggle: true,
        max: 8,
        check: checkRepo,
        placeholder: function () { return tr("repoPlaceholder", "owner/name or a GitHub link"); },
        addLabel: function () { return tr("addRepo", "Add repository"); },
        emptyText: function () { return tr("sourcesEmpty", "No repository listed. DogeGo uses {repo}.", { repo: defaultRepo() }); },
        chip: function (item) {
          return item.value.toLowerCase() === defaultRepo().toLowerCase() ? tr("chipDefault", "Default") : "";
        },
        onChange: syncNotes,
      });
    }
    if ($("st-dns-seeds")) {
      editors.seeds = new ListEditor($("st-dns-seeds"), {
        toggle: true,
        // Only built-in seeds have an off state. A seed of your own is edited or removed.
        canToggle: function (item) { return item.builtin; },
        check: checkHost,
        placeholder: function () { return tr("seedPlaceholder", "seed.example.org"); },
        addLabel: function () { return tr("addSeed", "Add seed"); },
        emptyText: function () { return tr("seedsEmpty", "No DNS seed listed."); },
        chip: function (item) { return item.builtin ? tr("chipBuiltin", "Built in") : tr("chipYours", "Yours"); },
        onChange: syncNotes,
      });
    }
    if ($("st-addnodes")) {
      editors.peers = new ListEditor($("st-addnodes"), {
        check: checkPeer,
        placeholder: function () { return tr("peerPlaceholder", "192.168.1.20:22556 or node.example.org"); },
        addLabel: function () { return tr("addPeer", "Add peer"); },
        emptyText: function () { return tr("peersEmpty", "No peer of your own. This node uses the peers it discovers."); },
        onChange: syncNotes,
      });
    }
    if ($("st-rpc-allow-list")) {
      editors.allow = new ListEditor($("st-rpc-allow-list"), {
        check: checkAllowIP,
        placeholder: function () { return tr("allowPlaceholder", "192.168.1.80 or 192.168.1.0/24"); },
        addLabel: function () { return tr("addClient", "Add computer"); },
        emptyText: function () { return tr("allowEmpty", "Only this computer (127.0.0.1) can call JSON-RPC."); },
        onChange: function (ed) {
          // app.js still reads the hidden textarea when it builds the config.
          var ta = $("st-rpc-allow");
          if (ta) ta.value = ed.items.map(function (i) { return i.value; }).join("\n");
          syncNotes();
        },
      });
    }

    ["st-dnsseed-lookup", "st-fixedseeds", "st-update-auto", "st-ext-remote-install"].forEach(function (id) {
      var box = $(id);
      if (box) box.addEventListener("change", syncNotes);
    });
    var peer = $("st-peer");
    if (peer) peer.addEventListener("input", syncNotes);
    var reset = $("st-update-sources-reset");
    if (reset) {
      reset.addEventListener("click", function () {
        if (!editors.sources) return;
        editors.sources.set([{ value: defaultRepo(), enabled: true }]);
        syncNotes();
      });
    }
    document.addEventListener("dogego:locale", renderAll);
    return true;
  }

  function renderAll() {
    Object.keys(editors).forEach(function (k) {
      // An error shown in the previous language would be stale: drop it.
      editors[k].setError("");
      editors[k].render();
    });
    syncNotes();
  }

  function fillSeeds() {
    if (!editors.seeds) return;
    var builtin = builtinSeeds();
    var disabled = strList(savedConfig.dnsseed_disabled).map(function (s) { return s.toLowerCase(); });
    var custom = strList(savedConfig.dnsseed).map(function (s) { return s.toLowerCase(); });
    var items = builtin.map(function (h) {
      // A built-in seed the operator also lists as their own stays on (the node does the same).
      var on = disabled.indexOf(h) < 0 || custom.indexOf(h) >= 0;
      return { value: h, enabled: on, builtin: true };
    });
    custom.forEach(function (h) {
      if (builtin.indexOf(h) < 0) items.push({ value: h, enabled: true, builtin: false });
    });
    editors.seeds.set(items);
  }

  function fillSources() {
    if (!editors.sources) return;
    var list = Array.isArray(savedConfig.update_sources) ? savedConfig.update_sources : [];
    var items = list
      .filter(function (s) { return s && String(s.repo || "").trim(); })
      .map(function (s) { return { value: String(s.repo).trim(), enabled: s.enabled !== false }; });
    if (!items.length) items = [{ value: defaultRepo(), enabled: true }];
    editors.sources.set(items);
  }

  function applyConfig(f) {
    if (!init()) return;
    savedConfig = f || {};
    fillSources();
    fillSeeds();
    if (editors.peers) {
      editors.peers.set(strList(savedConfig.addnode).map(function (v) { return { value: v }; }));
    }
    if (editors.allow) {
      editors.allow.set(strList(savedConfig.rpcallowip).map(function (v) { return { value: v }; }));
    }
    if ($("st-ext-remote-install")) $("st-ext-remote-install").checked = !!savedConfig.allow_remote_extension_install;
    if ($("st-update-auto")) $("st-update-auto").checked = savedConfig.update_check !== false;
    if ($("st-dnsseed-lookup")) $("st-dnsseed-lookup").checked = savedConfig.dnsseed_lookup !== false;
    if ($("st-fixedseeds")) $("st-fixedseeds").checked = savedConfig.fixedseeds !== false;
    syncNotes();
  }

  function applyRuntime(rt) {
    if (!init()) return;
    runtime = rt || {};
    // The built-in seed list arrives with the runtime block: rebuild those rows.
    fillSeeds();
    if (editors.sources && !(Array.isArray(savedConfig.update_sources) && savedConfig.update_sources.length)) {
      fillSources();
    }
    syncNotes();
  }

  function syncNotes() {
    var dnsOn = !$("st-dnsseed-lookup") || $("st-dnsseed-lookup").checked;
    var fixedOn = !$("st-fixedseeds") || $("st-fixedseeds").checked;
    if (editors.seeds && editors.seeds.disabled !== !dnsOn) editors.seeds.setDisabled(!dnsOn);

    var seedsOn = editors.seeds
      ? editors.seeds.items.filter(function (i) { return !i.builtin || i.enabled; }).length
      : 1;
    var peers = editors.peers ? editors.peers.items.length : 0;
    var pinned = $("st-peer") && $("st-peer").value.trim() ? 1 : 0;
    var warn = $("st-seeds-warn");
    if (warn) warn.hidden = (dnsOn && seedsOn > 0) || fixedOn || peers > 0 || pinned > 0;

    var count = $("st-fixedseeds-count");
    if (count) {
      var n = parseInt(runtime.fixed_seed_count, 10);
      count.hidden = !(n > 0);
      if (n > 0) count.textContent = tr("fixedCount", "{n} addresses ship with this version for the network this node runs on.", { n: n });
    }

    var checkOn = !$("st-update-auto") || $("st-update-auto").checked;
    if (editors.sources && editors.sources.disabled !== !checkOn) editors.sources.setDisabled(!checkOn);
    var envNote = $("st-update-env-note");
    if (envNote) envNote.hidden = !runtime.update_check_env_off;
    var srcWarn = $("st-update-sources-warn");
    if (srcWarn && editors.sources) {
      var def = defaultRepo().toLowerCase();
      srcWarn.hidden = !editors.sources.items.some(function (i) {
        return i.enabled && i.value.toLowerCase() !== def;
      });
    }

    var remote = $("st-ext-remote-install");
    var remoteNote = $("st-ext-remote-note");
    if (remote && remoteNote) remoteNote.classList.toggle("list-editor-warn", remote.checked);
  }

  /* collect writes the list settings into the config object app.js is about to save.
   * It throws when text left in an add box is not valid, so nothing is saved by surprise. */
  function collect(body) {
    if (!init() || !body) return body;
    if (editors.sources) editors.sources.flush(tr("nameSources", "Update sources"));
    if (editors.seeds) editors.seeds.flush(tr("nameSeeds", "DNS seeds"));
    if (editors.peers) editors.peers.flush(tr("namePeers", "Your own peers"));
    if (editors.allow) editors.allow.flush(tr("nameAllow", "Allowed RPC clients"));

    if ($("st-ext-remote-install")) {
      if ($("st-ext-remote-install").checked) body.allow_remote_extension_install = true;
      else delete body.allow_remote_extension_install;
    }

    if ($("st-update-auto")) {
      if ($("st-update-auto").checked) delete body.update_check;
      else body.update_check = false;
    }
    if (editors.sources) {
      var src = editors.sources.items.map(function (i) { return { repo: i.value, enabled: !!i.enabled }; });
      var onlyDefault = src.length === 1 && src[0].enabled && src[0].repo.toLowerCase() === defaultRepo().toLowerCase();
      if (!src.length || onlyDefault) delete body.update_sources;
      else body.update_sources = src;
    }

    if ($("st-dnsseed-lookup")) {
      if ($("st-dnsseed-lookup").checked) delete body.dnsseed_lookup;
      else body.dnsseed_lookup = false;
    }
    if ($("st-fixedseeds")) {
      if ($("st-fixedseeds").checked) delete body.fixedseeds;
      else body.fixedseeds = false;
    }
    if (editors.seeds) {
      var builtin = builtinSeeds();
      var custom = [];
      var off = [];
      editors.seeds.items.forEach(function (i) {
        if (i.builtin) {
          if (!i.enabled) off.push(i.value);
        } else {
          custom.push(i.value);
        }
      });
      // Seeds switched off for the other network are kept: both networks can share one file.
      strList(savedConfig.dnsseed_disabled).forEach(function (h) {
        h = h.toLowerCase();
        if (builtin.indexOf(h) < 0 && off.indexOf(h) < 0) off.push(h);
      });
      if (custom.length) body.dnsseed = custom;
      else delete body.dnsseed;
      if (off.length) body.dnsseed_disabled = off;
      else delete body.dnsseed_disabled;
    }
    if (editors.peers) {
      var peers = editors.peers.items.map(function (i) { return i.value; });
      if (peers.length) body.addnode = peers;
      else delete body.addnode;
    }
    if (editors.allow) {
      body.rpcallowip = editors.allow.items.map(function (i) { return i.value; });
    }
    return body;
  }

  global.DogeGoSettingsLists = {
    applyConfig: applyConfig,
    applyRuntime: applyRuntime,
    collect: collect,
  };
})(window);
