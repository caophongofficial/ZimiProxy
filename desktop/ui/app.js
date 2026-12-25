(function () {
  "use strict";

  const CATALOG = (window.ZIMI_CATALOG && window.ZIMI_CATALOG.countries) || [];
  const CATALOG_ALIASES = (window.ZIMI_CATALOG && window.ZIMI_CATALOG.aliases) || {};
  const BR = window.ZIMI_BRIDGE;

  const svg = (name, cls) => `<svg class="icon${cls ? " " + cls : ""}"><use href="#i-${name}"></use></svg>`;
  const esc = (v) => String(v == null ? "" : v).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  const $ = (id) => document.getElementById(id);
  const FMT = window.ZIMI_FORMAT;
  const { hostShort, serverParts, idFromName, formatRelative, formatClock, relativeUpdateLabel, fallbackCopy, refreshText, refreshShort, flag } = FMT;

  const DEFAULT_SETTINGS = {
    server: "https://your-server.example:26742",
    theme: "dark",
    accent: "prism",
    density: "comfortable",
    glass: true,
    refreshSec: 3,
    format: "http",
    copyFormat: "url",
    showPasswords: false,
    autoCopy: false,
    acceptSelfSigned: true,
    remember: true,
    pinned: [],
  };
  const REFRESH_OPTIONS = [3, 5, 10, 0];

  const state = {
    loggedIn: false,
    server: "",
    slots: [],
    countries: [],
    anyUser: "",
    anyPass: "",
    selectedId: null,
    checked: new Set(),
    page: "proxies",
    filter: "all",
    countryFilter: "all",
    search: "",
    actFilter: "all",
    showInspector: false,
    settings: Object.assign({}, DEFAULT_SETTINGS, { pinned: [] }),
    activities: [],
    pending: new Map(),
    testing: new Set(),
    awaitToast: null,
    lastSyncAt: 0,
    rawSig: "",
    modal: null,
    modalSig: "",
    pollTimer: null,
    pollBusy: false,
    saveTimer: null,
    toastTimer: null,
    serverMs: null,
    serverOk: true,
    windowShown: false,
    version: "1.0.0",
    catalog: null,
    catalogPending: false,
    catalogSeen: false,
  };

  /* ------------------------------------------------------------------ */
  /* Helpers                                                             */
  /* ------------------------------------------------------------------ */

  function hostAddr() {
    return String(state.server || "").replace(/^https?:\/\//, "").replace(/\/+$/, "");
  }

  function formatCredUrl(user, pass, proto) {
    return FMT.credUrl(user, pass, proto, hostAddr(), state.settings.copyFormat || "url");
  }

  function proxyUrl(s, proto) {
    return formatCredUrl(s.user, s.pass, proto);
  }

  function usageByServer() {
    const map = new Map();
    state.slots.forEach((s) => {
      if (!s.server) return;
      if (!map.has(s.server)) map.set(s.server, []);
      map.get(s.server).push(s.name);
    });
    return map;
  }

  function duplicateWith(s, usage) {
    const map = usage || usageByServer();
    const users = map.get(s.server) || [];
    return users.filter((n) => n !== s.name);
  }

  function isAttention(s) {
    return s.status !== "connected" || duplicateWith(s).length > 0;
  }

  function endpointFreeFor(host, targetName, usage) {
    const users = usage.get(host) || [];
    return users.every((n) => n === targetName);
  }

  function firstFreeEndpoint(country, targetName) {
    if (!country) return "";
    const usage = usageByServer();
    const host = (country.hosts || []).find((h) => endpointFreeFor(h.host, targetName, usage));
    return host ? host.host : "";
  }

  function countryByName(name) {
    return state.countries.find((c) => c.name === name) || null;
  }

  function slotById(id) {
    return state.slots.find((s) => s.id === Number(id)) || null;
  }

  function slotByName(name) {
    return state.slots.find((s) => s.name === name) || null;
  }

  // Nhịp nhẹ mỗi giây: chỉ cập nhật chữ thời gian tương đối ở cột "Cập nhật"
  // và dòng trạng thái trong bảng chi tiết — không dựng lại bảng, không gây nháy.
  function tickRelativeTimes() {
    if (!state.loggedIn || state.page !== "proxies") return;
    document.querySelectorAll("#proxyRows .row").forEach((row) => {
      const id = Number(row.getAttribute("data-row"));
      const s = slotById(id);
      const cell = row.querySelector(".updatedcell");
      if (!s || !cell) return;
      const text = relativeUpdateLabel(s.lastChangeAt);
      if (cell.textContent !== text) cell.textContent = text;
    });
    if (state.showInspector) {
      const s = slotById(state.selectedId);
      const sub = document.querySelector("#inspector .insp-sub");
      if (s && sub && s.status === "connected") {
        const text = `Đã kết nối · ${formatRelative(s.lastChangeAt)}`;
        if (sub.textContent !== text) sub.textContent = text;
      }
    }
  }

  function copyText(text, msg) {
    if (text == null || text === "") { toast("Không có nội dung để copy", "alert"); return; }
    const value = String(text);
    const done = () => toast(msg || "Đã copy");
    const fail = () => toast("Không copy được — hãy chọn và copy thủ công", "alert");
    if (BR && BR.inTauri) {
      BR.copyText(value).then(done, () => { if (fallbackCopy(value)) done(); else fail(); });
      return;
    }
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(value).then(done, () => { if (fallbackCopy(value)) done(); else fail(); });
    } else if (fallbackCopy(value)) {
      done();
    } else {
      fail();
    }
  }

  function toast(msg, tone) {
    const el = $("toast");
    if (!el) return;
    $("toastText").textContent = msg;
    const ico = $("toastIcon");
    const use = ico.querySelector("use");
    use.setAttribute("href", tone === "alert" ? "#i-alert" : tone === "info" ? "#i-info" : "#i-check");
    const wrap = ico.parentElement;
    wrap.style.color = tone === "alert" ? "var(--warning)" : tone === "info" ? "var(--accent)" : "var(--success)";
    wrap.style.background = tone === "alert" ? "rgb(var(--warning-rgb)/.14)" : tone === "info" ? "rgb(var(--accent-rgb)/.14)" : "rgb(var(--success-rgb)/.14)";
    positionToast();
    el.classList.add("show");
    if (state.toastTimer) clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => el.classList.remove("show"), 3000);
  }

  // Toast nằm giữa card đang thao tác: bảng proxy (khi có/không có card chi tiết bên
  // phải) hoặc vùng nội dung chính ở các trang khác; cách mép dưới card 16px để
  // không đè lên đường viền dưới.
  function toastAnchorRect() {
    if (state.page === "proxies") {
      const table = document.querySelector(".tablearea");
      if (table) {
        const r = table.getBoundingClientRect();
        if (r.width > 0 && r.height > 0) return r;
      }
    }
    const area = document.querySelector(".workarea");
    if (area) {
      const r = area.getBoundingClientRect();
      if (r.width > 0 && r.height > 0) return r;
    }
    return null;
  }

  function positionToast() {
    const el = $("toast");
    if (!el) return;
    const r = toastAnchorRect();
    if (!r) return;
    el.style.left = Math.round(r.left + r.width / 2) + "px";
    el.style.bottom = Math.max(12, Math.round(window.innerHeight - r.bottom + 16)) + "px";
    el.style.maxWidth = Math.max(180, Math.min(520, Math.round(r.width - 32))) + "px";
  }

  function setSwitch(id, on) {
    const el = $(id);
    if (el) el.setAttribute("aria-checked", on ? "true" : "false");
  }

  /* ------------------------------------------------------------------ */
  /* Status / settings presentation                                      */
  /* ------------------------------------------------------------------ */

  function updateServerPresentation() {
    const { host, port } = serverParts(state.server || state.settings.server || "");
    const hp = host + (port ? ":" + port : "");
    if ($("scHost")) $("scHost").textContent = host || "—";
    if ($("scPort")) $("scPort").textContent = port ? ":" + port : "";
    if ($("scMs")) $("scMs").textContent = state.serverMs ? `${state.serverMs} ms` : "—";
    if ($("scInfo")) $("scInfo").textContent = state.serverOk ? "HTTPS · Kết nối mã hoá" : "Mất kết nối";
    if ($("sbServer")) $("sbServer").textContent = `${hp || "—"} · HTTPS`;
    const st = document.querySelector(".servercard__state");
    if (st) {
      st.innerHTML = `<span class="status-dot${state.serverOk ? " live-dot" : ""}"></span>${state.serverOk ? "Trực tuyến" : "Mất kết nối"}`;
      st.style.color = state.serverOk ? "" : "var(--danger)";
    }
  }

  function applySettingsToUI() {
    const s = state.settings;
    document.documentElement.setAttribute("data-theme", s.theme === "light" ? "light" : "dark");
    document.documentElement.setAttribute("data-accent", s.accent || "prism");
    document.documentElement.setAttribute("data-density", s.density === "compact" ? "compact" : "comfortable");
    document.documentElement.classList.toggle("no-blur", !s.glass);
    document.querySelectorAll("#themeSeg [data-theme-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-theme-choice") === s.theme ? "true" : "false");
    });
    document.querySelectorAll("#swatches [data-accent-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-accent-choice") === s.accent ? "true" : "false");
    });
    document.querySelectorAll("#densitySeg [data-density-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-density-choice") === s.density ? "true" : "false");
    });
    document.querySelectorAll("#formatSeg [data-format]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-format") === s.format ? "true" : "false");
    });
    document.querySelectorAll("#copyFormatSeg [data-copy-format]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-copy-format") === (s.copyFormat || "url") ? "true" : "false");
    });
    setSwitch("glassSwitch", s.glass);
    setSwitch("showPassSwitch", s.showPasswords);
    setSwitch("rememberSwitch", s.remember);
    setSwitch("acceptSelfSwitch", s.acceptSelfSigned);
    setSwitch("autoCopySwitch", s.autoCopy);
    setSwitch("loginRememberBox", s.remember);
    if ($("refreshLabel")) $("refreshLabel").textContent = refreshText(s.refreshSec);
    if ($("sbRefreshLabel")) $("sbRefreshLabel").textContent = refreshShort(s.refreshSec);
    if ($("setServer")) $("setServer").value = s.server || "";
    if ($("loginServer") && !state.loggedIn) $("loginServer").value = s.server || "";
    const themeBtn = $("themeBtn");
    if (themeBtn) {
      const use = themeBtn.querySelector("use");
      if (use) use.setAttribute("href", s.theme === "light" ? "#i-sun" : "#i-moon");
      themeBtn.title = s.theme === "light" ? "Chuyển sang giao diện tối" : "Chuyển sang giao diện sáng";
    }
    updateServerPresentation();
  }

  function persistSettings() {
    if (state.saveTimer) clearTimeout(state.saveTimer);
    const snapshot = JSON.parse(JSON.stringify(state.settings));
    state.saveTimer = setTimeout(() => {
      BR.saveSettings(snapshot).then((saved) => {
        if (saved && typeof saved === "object") {
          state.settings = Object.assign({}, DEFAULT_SETTINGS, saved, { pinned: Array.isArray(saved.pinned) ? saved.pinned : state.settings.pinned });
        }
      }, () => {});
    }, 180);
  }

  function applyTheme(theme) {
    state.settings.theme = theme === "light" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", state.settings.theme);
    document.querySelectorAll("#themeSeg [data-theme-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-theme-choice") === state.settings.theme ? "true" : "false");
    });
    const themeBtn = $("themeBtn");
    if (themeBtn) {
      const use = themeBtn.querySelector("use");
      if (use) use.setAttribute("href", state.settings.theme === "light" ? "#i-sun" : "#i-moon");
      themeBtn.title = state.settings.theme === "light" ? "Chuyển sang giao diện tối" : "Chuyển sang giao diện sáng";
    }
    persistSettings();
  }

  function applyAccent(accent) {
    state.settings.accent = accent;
    document.documentElement.setAttribute("data-accent", accent);
    document.querySelectorAll("#swatches [data-accent-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-accent-choice") === accent ? "true" : "false");
    });
    persistSettings();
  }

  function applyDensity(density) {
    state.settings.density = density === "compact" ? "compact" : "comfortable";
    document.documentElement.setAttribute("data-density", state.settings.density);
    document.querySelectorAll("#densitySeg [data-density-choice]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-density-choice") === state.settings.density ? "true" : "false");
    });
    persistSettings();
  }

  function applyGlass(on) {
    state.settings.glass = !!on;
    document.documentElement.classList.toggle("no-blur", !on);
    setSwitch("glassSwitch", on);
    persistSettings();
  }

  function resetUiDefaults() {
    const d = DEFAULT_SETTINGS;
    state.settings.theme = d.theme;
    state.settings.accent = d.accent;
    state.settings.density = d.density;
    state.settings.glass = d.glass;
    state.settings.format = d.format;
    state.settings.copyFormat = d.copyFormat;
    state.settings.showPasswords = d.showPasswords;
    state.settings.autoCopy = d.autoCopy;
    applySettingsToUI();
    persistSettings();
    if (state.page === "proxies") renderInspector();
    toast("Đã khôi phục giao diện và tùy chọn copy về mặc định");
  }

  /* ------------------------------------------------------------------ */
  /* Server state → UI state                                             */
  /* ------------------------------------------------------------------ */

  function mapSlot(raw, idx) {
    const id = idFromName(raw.name, idx);
    const c = state.countries.find((x) => x.name === raw.country) || { vi: raw.country || "", code: "", tint: "#6b7280", hosts: [] };
    const host = (c.hosts || []).find((h) => h.host === raw.server);
    const p = state.pending.get(raw.name);
    let status = raw.connected ? "connected" : "error";
    if (p && Date.now() < p.until) status = "reconnecting";
    return {
      id,
      name: raw.name,
      user: raw.user || "",
      pass: raw.pass || "",
      server: raw.server || "",
      country: raw.country || "",
      countryVi: c.vi || raw.country || "",
      code: c.code || "",
      tint: c.tint || "#6b7280",
      city: raw.city || (host && host.city) || "",
      exitIp: raw.exit_ip || "",
      latency: Number(raw.latency_ms) || 0,
      checkedAt: Number(raw.checked_at) || 0,
      lastChangeAt: Number(raw.last_change) || 0,
      pinned: state.settings.pinned.includes(raw.name),
      status,
      connected: !!raw.connected,
      reconnecting: status === "reconnecting",
    };
  }

  function applyServerState(data) {
    if (!data) return;
    const prevCatalog = state.catalog;
    state.catalog = data.catalog || prevCatalog || null;
    state.countries = FMT.mergeCountries(CATALOG, CATALOG_ALIASES, data.countries || []);
    state.anyUser = (data.any && data.any.user) || "";
    state.anyPass = (data.any && data.any.pass) || "";
    const raws = data.slots || [];
    for (const raw of raws) {
      const p = state.pending.get(raw.name);
      if (!p) continue;
      if (!raw.connected) p.sawDown = true;
      if (Date.now() > p.until) state.pending.delete(raw.name);
      else if (raw.connected && p.sawDown) state.pending.delete(raw.name);
      else if (raw.connected && Date.now() >= p.holdUntil) state.pending.delete(raw.name);
    }
    const prevName = (slotById(state.selectedId) || {}).name;
    state.slots = raws.map(mapSlot);
    if (prevName) {
      const again = state.slots.find((s) => s.name === prevName);
      if (again) state.selectedId = again.id;
    }
    if (!state.slots.some((s) => s.id === state.selectedId)) {
      state.selectedId = state.slots.length ? state.slots[0].id : null;
    }
    const ids = new Set(state.slots.map((s) => s.id));
    [...state.checked].forEach((id) => { if (!ids.has(id)) state.checked.delete(id); });
    [...state.testing].forEach((n) => { if (!state.slots.some((s) => s.name === n)) state.testing.delete(n); });

    state.lastSyncAt = Date.now();
    const sig = JSON.stringify({
      slots: state.slots.map((s) => [s.name, s.server, s.status, s.exitIp, s.latency, s.user, s.pass, s.country, s.city, s.lastChangeAt, s.pinned]),
      any: [state.anyUser, state.anyPass],
      countries: state.countries.length,
      page: state.page,
      filter: state.filter,
      search: state.search,
      sel: state.selectedId,
      insp: state.showInspector,
      showPasswords: state.settings.showPasswords,
      testing: [...state.testing].sort(),
      serverOk: state.serverOk,
      catalog: state.catalog ? [state.catalog.updated_at, state.catalog.updating, state.catalog.last_error || ""] : null,
      catalogBusy: !!state.catalogPending,
    });
    const changed = sig !== state.rawSig;
    if (changed) {
      state.rawSig = sig;
      renderAll();
    } else {
      renderStatus();
    }
    checkAwaitToast();
    const cat = data.catalog || null;
    const catChanged = !!(cat && state.catalogSeen && Number(cat.updated_at || 0) !== Number((prevCatalog && prevCatalog.updated_at) || 0));
    if (catChanged) {
      if (cat.source === "auto" && ((Number(cat.added) || 0) > 0 || (Number(cat.removed) || 0) > 0)) {
        toast(`Danh sách endpoint vừa tự cập nhật · +${cat.added || 0} mới · -${cat.removed || 0} bỏ`, "info");
      }
      setTimeout(() => { if (state.loggedIn) loadActivity(); }, 50);
    }
    if (cat) state.catalogSeen = true;
    if (state.modal && state.modal.type === "country" && $("modalBackdrop") && !$("modalBackdrop").classList.contains("hidden")) {
      const m = state.modal;
      let changed = false;
      const target = slotById(m.targets[0]);
      if (!countryByName(m.country)) {
        const fallback = (target && countryByName(target.country)) || state.countries[0];
        if (fallback) {
          m.country = fallback.name;
          m.endpoint = m.targets.length === 1 ? firstFreeEndpoint(fallback, target ? target.name : "") : "";
          m.search = "";
          changed = true;
        }
      }
      if (m.targets.length === 1) {
        const c = countryByName(m.country);
        if (c && target && m.endpoint && !endpointFreeFor(m.endpoint, target.name, usageByServer())) {
          m.endpoint = firstFreeEndpoint(c, target.name);
          changed = true;
        }
      }
      const sig = modalDataSig();
      if (catChanged) {
        // Danh mục vừa đổi: dựng lại một lần (không phát lại hiệu ứng mở).
        state.modalSig = sig;
        renderModal();
      } else if (changed || sig !== state.modalSig) {
        // Chỉ cập nhật tại chỗ khi dữ liệu slot/endpoint thực sự thay đổi.
        state.modalSig = sig;
        renderModalOptions();
      }
    }
  }

  function checkAwaitToast() {
    const a = state.awaitToast;
    if (!a) return;
    const slots = [...a.names].map((n) => state.slots.find((s) => s.name === n)).filter(Boolean);
    if (!slots.length) { state.awaitToast = null; return; }
    const allReady = slots.length === a.names.size && slots.every((s) => s.connected && !state.pending.has(s.name));
    if (allReady) {
      state.awaitToast = null;
      if (a.kind === "change") {
        toast(slots.length > 1 ? `Đã đổi vị trí ${slots.length} proxy sang ${a.label}` : `Đã đổi ${slots[0].name} sang ${a.label}`);
      } else {
        toast(slots.length > 1 ? `Đã kết nối lại ${slots.length} proxy` : `Đã kết nối lại ${slots[0].name}`);
      }
      return;
    }
    const settled = slots.every((s) => !state.pending.has(s.name));
    if (settled) {
      state.awaitToast = null;
      toast("Một số proxy chưa kết nối lại được — hãy thử kiểm tra lại", "alert");
    }
  }

  /* ------------------------------------------------------------------ */
  /* Rendering                                                           */
  /* ------------------------------------------------------------------ */

  function visibleSlots() {
    let list = state.slots;
    if (state.filter === "pinned") list = list.filter((s) => s.pinned);
    else if (state.filter === "connected") list = list.filter((s) => s.status === "connected");
    else if (state.filter === "attention") list = list.filter(isAttention);
    const q = state.search.trim().toLowerCase();
    if (q) {
      list = list.filter((s) => [s.name, s.user, s.country, s.countryVi, s.city, s.server, s.exitIp].join(" ").toLowerCase().includes(q));
    }
    return list;
  }

  function testPill(s) {
    if (state.testing.has(s.name)) return `<span class="test-pill wait">Đang kiểm tra…</span>`;
    if (s.status === "reconnecting") return `<span class="test-pill wait">Đang kết nối…</span>`;
    if (s.status !== "connected") return `<span class="test-pill err">Thất bại</span>`;
    if (s.latency > 0) return `<span class="test-pill ok">OK ${s.latency} ms</span>`;
    return `<span class="test-pill wait">Đang đo…</span>`;
  }

  function dotClass(s) {
    return s.status === "connected" ? "" : s.status === "reconnecting" ? " wait" : " err";
  }

  function catalogCounts() {
    return {
      countries: state.countries.length,
      endpoints: state.countries.reduce((n, c) => n + c.hosts.length, 0),
    };
  }

  function catalogUpdating() {
    return !!state.catalogPending || !!(state.catalog && state.catalog.updating);
  }

  function renderCatalogInfo() {
    const m = state.catalog || {};
    const busy = catalogUpdating();
    const counts = catalogCounts();
    const updated = m.updated_at ? formatRelative(m.updated_at) : "chưa cập nhật";
    const summary = `${counts.countries} quốc gia · ${counts.endpoints} endpoint`;
    const top = $("catalogUpdated");
    if (top) {
      top.innerHTML = busy
        ? `${svg("refresh", "icon--sm spin")} Đang đồng bộ danh sách endpoint…`
        : `<span class="status-dot live-dot"></span> Tự động đồng bộ · ${esc(updated)}`;
    }
    const info = $("catalogInfo");
    if (info) {
      info.textContent = busy
        ? "Đang làm mới danh sách endpoint từ nhà cung cấp…"
        : `Tự động cập nhật ngầm · ${summary} · ${updated}`;
    }
    ["btnRefreshCatalog", "btnRefreshCatalogTop"].forEach((id) => {
      const btn = $(id);
      if (!btn) return;
      btn.disabled = busy;
      const ic = btn.querySelector("svg");
      if (ic) ic.classList.toggle("spin", busy);
      const label = btn.querySelector(".btn-label");
      if (label) label.textContent = busy ? "Đang làm mới…" : "Làm mới";
    });
  }

  async function refreshCatalogManual() {
    if (catalogUpdating()) return;
    state.catalogPending = true;
    renderCatalogInfo();
    toast("Đang làm mới danh sách endpoint từ nhà cung cấp…", "info");
    const startedUpdated = state.catalog ? Number(state.catalog.updated_at) || 0 : 0;
    try {
      await BR.refreshCatalog(true);
      let meta = null;
      const startedAt = Date.now();
      for (let i = 0; i < 160; i++) {
        await new Promise((r) => setTimeout(r, 800));
        let data;
        try {
          data = await BR.fetchState();
        } catch (err) {
          const msg = String(err && err.message ? err.message : err);
          if (msg.includes("unauthorized")) { state.catalogPending = false; sessionExpired(); return; }
          throw err;
        }
        applyServerState(data);
        meta = data.catalog || null;
        if (meta && !meta.updating && (Number(meta.updated_at || 0) !== startedUpdated || meta.last_error)) break;
        if (Date.now() - startedAt > 115000) break;
      }
      state.catalogPending = false;
      renderCatalogInfo();
      renderAll();
      const m = state.catalog || {};
      if (m.last_error) {
        toast("Không cập nhật được danh sách endpoint: " + m.last_error, "alert");
      } else {
        const add = Number(m.added) || 0;
        const rem = Number(m.removed) || 0;
        const counts = catalogCounts();
        const total = `${counts.countries} quốc gia / ${counts.endpoints} endpoint`;
        if (add || rem) toast(`Đã cập nhật danh sách endpoint · +${add} mới · -${rem} bỏ · ${total}`);
        else toast(`Danh sách endpoint đã là mới nhất · ${total}`);
      }
      loadActivity();
    } catch (err) {
      state.catalogPending = false;
      renderCatalogInfo();
      const msg = String(err && err.message ? err.message : err);
      if (msg.includes("unauthorized")) { sessionExpired(); return; }
      toast("Không làm mới được danh sách endpoint: " + msg, "alert");
    }
  }

  function renderNav() {
    const connected = state.slots.filter((s) => s.status === "connected").length;
    const pinned = state.slots.filter((s) => s.pinned).length;
    const attention = state.slots.filter(isAttention).length;
    $("countAll").textContent = state.slots.length;
    $("countPinned").textContent = pinned;
    $("countAttention").textContent = attention;
    $("countCountries").textContent = state.countries.length;
    $("countActivity").textContent = state.activities.length;
    document.querySelectorAll("#nav [data-nav]").forEach((b) => {
      const nav = b.getAttribute("data-nav");
      let cur = nav === state.page;
      if (cur && state.page === "proxies") {
        const f = b.getAttribute("data-filter");
        cur = f === state.filter || (state.filter === "connected" && f === "all");
      }
      if (cur) b.setAttribute("aria-current", "page");
      else b.removeAttribute("aria-current");
    });
  }

  function renderHeader() {
    const connected = state.slots.filter((s) => s.status === "connected").length;
    const pinned = state.slots.filter((s) => s.pinned).length;
    const attention = state.slots.filter(isAttention).length;
    let title = "Proxy";
    let sub = `${state.slots.length} proxy · ${connected} đang kết nối · ${state.countries.length} quốc gia khả dụng`;
    if (state.page === "proxies") {
      if (state.filter === "pinned") { title = "Đã ghim"; sub = `${pinned} proxy đã ghim · ${connected} đang hoạt động`; }
      else if (state.filter === "attention") { title = "Cần chú ý"; sub = attention ? `${attention} proxy đang kết nối lại, gặp lỗi hoặc trùng endpoint` : "Tất cả proxy đều hoạt động bình thường"; }
      else if (state.filter === "connected") { title = "Đang kết nối"; sub = `${connected} proxy đang hoạt động ổn định`; }
    } else if (state.page === "countries") {
      title = "Quốc gia";
      sub = `${state.countries.length} quốc gia · ${state.countries.reduce((n, c) => n + c.hosts.length, 0)} endpoint FastestVPN khả dụng`;
    } else if (state.page === "activity") {
      title = "Nhật ký hoạt động";
      sub = "Các thay đổi và kết nối gần đây được lưu trên máy chủ";
    } else if (state.page === "settings") {
      title = "Cài đặt";
      sub = "Kết nối, giao diện, cách copy proxy và phiên đăng nhập";
    }
    $("pageTitle").textContent = title;
    $("pageSub").textContent = sub;
    $("proxyActions").classList.toggle("hidden", state.page !== "proxies");
    $("activityActions").classList.toggle("hidden", state.page !== "activity");
    if ($("countryActions")) $("countryActions").classList.toggle("hidden", state.page !== "countries");
    $("searchBox").classList.toggle("hidden", state.page === "settings");
    $("btnInspector").classList.toggle("hidden", state.page !== "proxies");
    if ($("pageHelp")) $("pageHelp").classList.toggle("hidden", state.page !== "countries");
    document.querySelectorAll("#filterSeg [data-filter]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-filter") === state.filter ? "true" : "false");
    });
    $("segAll").textContent = state.slots.length;
    $("segConnected").textContent = connected;
    $("segAttention").textContent = attention;
    if ($("chipTotal")) $("chipTotal").textContent = `${state.slots.length} proxy`;
    if ($("chipOnline")) $("chipOnline").textContent = `${connected} trực tuyến`;
    document.querySelectorAll("#activitySeg [data-actfilter]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-actfilter") === state.actFilter ? "true" : "false");
    });
    const placeholders = {
      proxies: "Tìm proxy, quốc gia, endpoint…",
      countries: "Tìm quốc gia hoặc endpoint…",
      activity: "Tìm trong nhật ký…",
    };
    if ($("searchInput")) $("searchInput").placeholder = placeholders[state.page] || "";
  }

  function renderStatus() {
    const connected = state.slots.filter((s) => s.status === "connected").length;
    if ($("sbOnline")) $("sbOnline").textContent = `${connected}/${state.slots.length}`;
    if ($("sbSync")) $("sbSync").textContent = FMT.syncAgeLabel(state.lastSyncAt);
    const okEl = document.querySelector(".statusbar .ok");
    if (okEl) okEl.style.color = state.slots.length > 0 && connected === state.slots.length ? "" : "var(--warning)";
    updateServerPresentation();
  }

  function renderRows() {
    const list = visibleSlots();
    const rows = $("proxyRows");
    if (!list.length) {
      rows.innerHTML = `<div class="empty">${svg("search", "icon--lg")}<div>Không có proxy phù hợp với bộ lọc hiện tại.</div></div>`;
    } else {
      const usage = usageByServer();
      rows.innerHTML = list.map((s) => {
        const selected = s.id === state.selectedId && state.showInspector;
        const checked = state.checked.has(s.id);
        const ip = s.status === "connected" ? (s.exitIp ? esc(s.exitIp) : "…") : "—";
        const dup = duplicateWith(s, usage);
        const dupTitle = dup.length ? ` title="Trùng endpoint với ${esc(dup.join(", "))}"` : "";
        return `<div class="row cols${selected ? " is-selected" : ""}${checked ? " is-checked" : ""}" data-row="${s.id}">
          <div class="chk"><button class="checkbox" role="checkbox" aria-checked="${checked}" data-check="${s.id}" title="Chọn"><svg class="icon"><use href="#i-check"></use></svg></button></div>
          <div class="namecell">
            <span class="row-dot${dotClass(s)}"></span>
            <div class="name"><div class="name__t">${esc(s.name)} ${FMT.starSvg(s.pinned)}${dup.length ? `<span class="dup-ico"${dupTitle}>${svg("alert", "icon--sm")}</span>` : ""}</div></div>
          </div>
          <div class="countrycell" title="${esc(s.countryVi || s.country || "")}">${flag(s.code, 15)}<span class="countrycell__name">${esc(s.countryVi || s.country || "—")}</span></div>
          <div class="citycell" title="${esc(s.city || "")}">${esc(s.city || "—")}</div>
          <div><span class="ep" title="${dup.length ? `Trùng endpoint với ${esc(dup.join(", "))}` : esc(s.server)}">${esc(s.server)}</span></div>
          <div><span class="ip">${ip}</span></div>
          <div>${testPill(s)}</div>
          <div class="updatedcell" title="Lần kết nối thành công gần nhất">${esc(relativeUpdateLabel(s.lastChangeAt))}</div>
          <div class="row-actions"><button class="tb-btn" data-copy-http="${s.id}" title="Copy HTTP">${svg("link", "icon--sm")}</button><button class="tb-btn" data-copy-socks="${s.id}" title="Copy SOCKS5">${svg("route", "icon--sm")}</button><button class="tb-btn" data-test="${s.id}" title="Kiểm tra kết nối">${svg("check-circle", "icon--sm")}</button><button class="tb-btn" data-reconnect="${s.id}" title="Kết nối lại">${svg("refresh", "icon--sm")}</button><button class="tb-btn" data-open-change="${s.id}" title="Đổi vị trí">${svg("pin", "icon--sm")}</button></div>
        </div>`;
      }).join("");
    }
    renderBulk();
    renderCheckAll();
  }

  function renderBulk() {
    const bar = $("bulkbar");
    const n = state.checked.size;
    bar.classList.toggle("hidden", n === 0);
    $("bulkCount").textContent = n;
  }

  function renderCheckAll() {
    const list = visibleSlots();
    const checkedOnPage = list.filter((s) => state.checked.has(s.id)).length;
    const el = $("checkAll");
    el.setAttribute("aria-checked", checkedOnPage === 0 ? "false" : checkedOnPage === list.length ? "true" : "mixed");
  }

  function renderInspector() {
    const insp = $("inspector");
    const appView = $("appView");
    if (appView) appView.classList.toggle("inspector-open", !!state.showInspector);
    insp.classList.toggle("hidden", !state.showInspector);
    $("btnInspector").setAttribute("aria-pressed", state.showInspector ? "true" : "false");
    if (!state.showInspector) return;
    const s = slotById(state.selectedId) || state.slots[0];
    if (!s) { insp.innerHTML = `<div class="empty">${svg("server", "icon--lg")}<div>Chưa có proxy nào.</div></div>`; return; }
    state.selectedId = s.id;
    const showPass = !!state.settings.showPasswords;
    const dup = duplicateWith(s);
    const passText = showPass ? esc(s.pass) : "••••••••••";
    const sub = s.status === "connected" ? `Đã kết nối · ${formatRelative(s.lastChangeAt)}` : s.status === "reconnecting" ? "Đang kết nối lại…" : "Kết nối thất bại";
    insp.innerHTML = `
      <div class="insp-head">
        <div class="insp-head__main">
          <div class="insp-name">${esc(s.name)}</div>
          <div class="insp-sub">${sub}</div>
        </div>
        ${testPill(s)}
        <button class="insp-star" data-star="${s.id}" aria-pressed="${s.pinned ? "true" : "false"}" title="${s.pinned ? "Bỏ ghim" : "Ghim proxy"}">${svg(s.pinned ? "star-fill" : "star")}</button>
        <button class="insp-close" data-close-inspector title="Đóng bảng chi tiết">${svg("close", "icon--sm")}</button>
      </div>
      <div class="insp-actions">
        <button class="btn btn--soft" data-test="${s.id}">${svg("check-circle", "icon--sm")} Kiểm tra ngay</button>
        <button class="btn" data-reconnect="${s.id}">${svg("refresh", "icon--sm")} Kết nối lại</button>
      </div>
      ${dup.length ? `<div class="dup-warning">${svg("alert", "icon--sm")} <span>Trùng endpoint <b>${esc(s.server)}</b> với <b>${esc(dup.join(", "))}</b> — hãy đổi vị trí một trong hai proxy để mỗi proxy dùng một điểm riêng.</span></div>` : ""}
      <div class="insp-section">
        <div class="insp-label"><span>Chi tiết</span></div>
        <div class="detail-row"><span class="detail-label">Loại</span><span class="detail-val">HTTP · SOCKS5</span></div>
        <div class="detail-row"><span class="detail-label">Quốc gia</span><span class="detail-val">${flag(s.code, 15)} ${esc(s.countryVi)}</span></div>
        <div class="detail-row"><span class="detail-label">Máy chủ</span><span class="detail-val"><code>${esc(s.server)}</code></span></div>
        <div class="detail-row"><span class="detail-label">Tên người dùng</span><span class="detail-val"><code>${esc(s.user)}</code><button class="copy-btn" data-copy-user="${s.id}" title="Copy user">${svg("copy", "icon--sm")}</button></span></div>
        <div class="detail-row"><span class="detail-label">Mật khẩu</span><span class="detail-val"><code>${passText}</code><button class="mini-btn" data-reveal-pass="${s.id}" title="${showPass ? "Ẩn mật khẩu" : "Hiện mật khẩu"}">${svg(showPass ? "eye-off" : "eye", "icon--sm")}</button><button class="copy-btn" data-copy-pass="${s.id}" title="Copy mật khẩu">${svg("copy", "icon--sm")}</button></span></div>
      </div>
      <div class="insp-section">
        <div class="insp-label"><span>Kết nối</span></div>
        <div class="ip-line">
          <span class="ip-big">${s.status === "connected" ? (s.exitIp ? esc(s.exitIp) : "…") : "…"}</span>
          <button class="copy-btn" data-copy-ip="${s.id}" title="Copy IP">${svg("copy", "icon--sm")}</button>
        </div>
        <div class="detail-row"><span class="detail-label">Vị trí</span><span class="detail-val">${flag(s.code, 15)} ${esc(s.city ? s.city + ", " : "")}${esc(s.countryVi)}</span></div>
        <div class="detail-row"><span class="detail-label">Endpoint</span><span class="detail-val"><code>${esc(s.server)}</code></span></div>
        <div class="detail-row"><span class="detail-label">Độ trễ</span><span class="detail-val">${s.status === "connected" ? (s.latency > 0 ? s.latency + " ms" : "Đang đo…") : "—"}</span></div>
      </div>
      <div class="insp-section">
        <div class="btn-row">
          <button class="btn btn--sm" data-copy-http="${s.id}">${svg("link", "icon--sm")} Copy HTTP</button>
          <button class="btn btn--sm" data-copy-socks="${s.id}">${svg("route", "icon--sm")} Copy SOCKS5</button>
        </div>
        <button class="btn btn--soft loc-change" data-open-change="${s.id}">${svg("pin", "icon--sm")} Đổi vị trí…</button>
      </div>`;
  }

  function renderCountries() {
    const q = state.search.trim().toLowerCase();
    const grid = $("countryGrid");
    const inUse = {};
    state.slots.forEach((s) => { inUse[s.country] = (inUse[s.country] || 0) + 1; });
    document.querySelectorAll("#countryFilterSeg [data-country-filter]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-country-filter") === state.countryFilter ? "true" : "false");
    });
    let list = state.countries.filter((c) => {
      if (state.countryFilter === "used" && !inUse[c.name]) return false;
      if (state.countryFilter === "unused" && inUse[c.name]) return false;
      if (q && ![c.name, c.vi, c.code].join(" ").toLowerCase().includes(q) && !c.hosts.some((h) => h.host.toLowerCase().includes(q))) return false;
      return true;
    });
    if (!list.length) {
      let msg = "Không tìm thấy quốc gia phù hợp.";
      if (state.countryFilter === "used" && !q) msg = "Chưa có quốc gia nào đang được proxy sử dụng.";
      else if (state.countryFilter === "unused" && !q) msg = "Tất cả quốc gia đều đang được sử dụng.";
      grid.innerHTML = `<div class="empty">${svg("search", "icon--lg")}<div>${esc(msg)}</div></div>`;
      return;
    }
    grid.innerHTML = list.map((c) => {
      const chips = c.hosts.slice(0, 3).map((h) => `<span class="host-chip">${esc(hostShort(h.host))}</span>`).join("");
      const more = c.hosts.length > 3 ? `<span class="host-chip">+${c.hosts.length - 3}</span>` : "";
      const usedCount = inUse[c.name] || 0;
      const foot = usedCount
        ? `<span class="country-state used"><span class="status-dot"></span>${usedCount} proxy đang dùng</span>`
        : `<span class="country-state">Chưa dùng</span>`;
      return `<button class="country-card${usedCount ? " is-used" : ""}" data-country-card="${esc(c.name)}">
        <div class="country-head">${flag(c.code, 19)}<div class="country-head__txt"><div class="country-name">${esc(c.vi)}</div><div class="country-en">${esc(c.name)}</div></div><span class="country-badge">${c.hosts.length} endpoint</span></div>
        <div class="country-hosts">${chips}${more}</div>
        <div class="country-foot">${foot}</div>
      </button>`;
    }).join("");
  }

  function renderActivity() {
    const q = state.search.trim().toLowerCase();
    const list = state.activities.filter((a) => {
      if (state.actFilter !== "all" && a.type !== state.actFilter) return false;
      if (q && ![a.title, a.detail, a.time].join(" ").toLowerCase().includes(q)) return false;
      return true;
    });
    const wrap = $("activityList");
    if (!list.length) {
      wrap.innerHTML = `<div class="empty">${svg("activity", "icon--lg")}<div>Không có hoạt động phù hợp.</div></div>`;
      return;
    }
    wrap.innerHTML = list.map((a) => `<div class="activity-row">
      <span class="activity-ico ${esc(a.tone || "")}">${svg(a.icon || "activity", "icon--sm")}</span>
      <div class="activity-main"><div class="activity-title">${esc(a.title)}</div><div class="activity-detail">${esc(a.detail)}</div></div>
      <div class="activity-side"><span class="activity-tag">${a.type === "change" ? "Thay đổi" : "Kết nối"}</span><span class="tnum">${esc(a.time)}</span></div>
    </div>`).join("");
  }

  function renderAll() {
    $("pageProxies").classList.toggle("hidden", state.page !== "proxies");
    $("pageCountries").classList.toggle("hidden", state.page !== "countries");
    $("pageActivity").classList.toggle("hidden", state.page !== "activity");
    $("pageSettings").classList.toggle("hidden", state.page !== "settings");
    renderNav();
    renderHeader();
    renderStatus();
    renderCatalogInfo();
    if (state.page === "proxies") {
      renderRows();
      renderInspector();
    } else if (state.page === "countries") {
      renderCountries();
    } else if (state.page === "activity") {
      renderActivity();
    }
    const toastEl = $("toast");
    if (toastEl && toastEl.classList.contains("show")) positionToast();
  }

  function switchPage(page, filter) {
    state.page = page;
    if (page === "proxies") state.filter = filter || "all";
    state.search = "";
    if ($("searchInput")) $("searchInput").value = "";
    state.rawSig = "";
    renderAll();
    if (page === "activity") loadActivity();
  }

  /* ------------------------------------------------------------------ */
  /* Network actions                                                     */
  /* ------------------------------------------------------------------ */

  async function refreshState(silent) {
    if (!state.loggedIn || state.pollBusy) return false;
    state.pollBusy = true;
    try {
      const data = await BR.fetchState();
      state.serverOk = true;
      applyServerState(data);
      return true;
    } catch (err) {
      const msg = String(err && err.message ? err.message : err);
      if (msg.includes("unauthorized")) {
        sessionExpired();
        return false;
      }
      state.serverOk = false;
      state.rawSig = "";
      renderStatus();
      if (silent === false) toast("Không kết nối được máy chủ: " + msg, "alert");
      return false;
    } finally {
      state.pollBusy = false;
    }
  }

  async function loadActivity() {
    try {
      const arr = await BR.fetchActivity();
      state.activities = (Array.isArray(arr) ? arr : []).map((a) => Object.assign({}, a, { time: formatClock(a.time) }));
      renderNav();
      if (state.page === "activity") renderActivity();
    } catch (err) {
      const msg = String(err && err.message ? err.message : err);
      if (msg.includes("unauthorized")) sessionExpired();
    }
  }

  function schedulePoll() {
    if (state.pollTimer) clearTimeout(state.pollTimer);
    if (!state.loggedIn) return;
    const sec = Number(state.settings.refreshSec) || 0;
    if (sec <= 0) return;
    state.pollTimer = setTimeout(async () => {
      await refreshState(true);
      schedulePoll();
    }, sec * 1000);
  }

  function scheduleFollowUps() {
    [700, 1600, 3000, 5200].forEach((ms) => {
      setTimeout(() => { if (state.loggedIn) refreshState(true); }, ms);
    });
  }

  function setPending(names) {
    const now = Date.now();
    names.forEach((name) => state.pending.set(name, { start: now, until: now + 20000, holdUntil: now + 60000, sawDown: false }));
  }

  function holdPendingFromNow(names) {
    const hold = Date.now() + 1800;
    names.forEach((name) => {
      const p = state.pending.get(name);
      if (p) p.holdUntil = hold;
    });
  }

  async function reconnectSlots(ids) {
    const names = ids.map((id) => slotById(id)).filter(Boolean).map((s) => s.name);
    if (!names.length) return;
    const items = names.map((name) => {
      const s = slotByName(name);
      return { name, server: s ? s.server : "" };
    });
    setPending(names);
    names.forEach((name) => {
      const s = slotByName(name);
      if (!s) return;
      s.status = "reconnecting";
      s.reconnecting = true;
      s.exitIp = "";
      s.latency = 0;
    });
    state.rawSig = "";
    renderAll();
    toast(names.length > 1 ? `Đang kết nối lại ${names.length} proxy…` : `Đang kết nối lại ${names[0]}…`, "info");
    try {
      await BR.changeSlots(items);
      holdPendingFromNow(names);
      state.awaitToast = { names: new Set(names), kind: "reconnect" };
      await refreshState(true);
      scheduleFollowUps();
      loadActivity();
    } catch (err) {
      const msg = String(err && err.message ? err.message : err);
      if (msg.includes("unauthorized")) { sessionExpired(); return; }
      names.forEach((name) => state.pending.delete(name));
      state.awaitToast = null;
      state.rawSig = "";
      toast("Không kết nối lại được: " + msg, "alert");
      refreshState(true);
    }
  }

  function allocationForCountry(countryName, targetIds) {
    const c = countryByName(countryName);
    const targetSlots = targetIds.map((id) => slotById(id)).filter(Boolean);
    const result = { available: [], assignment: [], complete: false, outsideUsed: new Set() };
    if (!c) return result;
    const usage = usageByServer();
    const targetNames = new Set(targetSlots.map((s) => s.name));
    usage.forEach((users, server) => {
      if (users.some((n) => !targetNames.has(n))) result.outsideUsed.add(server);
    });
    result.available = (c.hosts || []).filter((h) => !result.outsideUsed.has(h.host));
    const used = new Set();
    const remaining = [];
    for (const s of targetSlots) {
      if (result.available.some((h) => h.host === s.server) && !used.has(s.server)) {
        result.assignment.push({ id: s.id, name: s.name, host: s.server });
        used.add(s.server);
      } else {
        remaining.push(s);
      }
    }
    for (const s of remaining) {
      const pick = result.available.find((h) => !used.has(h.host));
      if (!pick) break;
      result.assignment.push({ id: s.id, name: s.name, host: pick.host });
      used.add(pick.host);
    }
    const order = new Map(targetIds.map((id, i) => [id, i]));
    result.assignment.sort((a, b) => (order.get(a.id) ?? 0) - (order.get(b.id) ?? 0));
    result.complete = result.assignment.length === targetSlots.length;
    return result;
  }

  async function applyLocationItems(items, countryName) {
    const c = countryByName(countryName);
    if (!c) return;
    const valid = (items || []).filter((it) => it && it.name && it.server);
    if (!valid.length) return;
    if (new Set(valid.map((it) => it.server)).size !== valid.length) {
      toast("Mỗi proxy phải nhận một endpoint khác nhau — không thể chọn trùng điểm", "alert");
      return;
    }
    const names = valid.map((it) => it.name);
    setPending(names);
    valid.forEach((it) => {
      const s = slotByName(it.name);
      if (!s) return;
      const host = (c.hosts || []).find((h) => h.host === it.server) || {};
      s.server = it.server;
      s.country = c.name;
      s.countryVi = c.vi;
      s.code = c.code;
      s.tint = c.tint;
      s.city = host.city || "";
      s.exitIp = "";
      s.latency = 0;
      s.status = "reconnecting";
      s.reconnecting = true;
    });
    state.rawSig = "";
    renderAll();
    const title = valid.length > 1 ? `${valid.length} proxy` : valid[0].name;
    toast(valid.length > 1
      ? `Đang đổi ${title} sang ${c.vi} (mỗi proxy một endpoint khác nhau)…`
      : `Đang đổi ${title} sang ${c.vi} (${hostShort(valid[0].server)})…`, "info");
    try {
      await BR.changeSlots(valid);
      holdPendingFromNow(names);
      state.awaitToast = { names: new Set(names), kind: "change", label: c.vi };
      if (state.settings.autoCopy && valid.length === 1) {
        const s = slotByName(names[0]);
        if (s) copyText(proxyUrl(s, state.settings.format === "socks" ? "socks5" : "http"), "Đã copy proxy sau khi đổi vị trí");
      }
      await refreshState(true);
      scheduleFollowUps();
      loadActivity();
    } catch (err) {
      const msg = String(err && err.message ? err.message : err);
      if (msg.includes("unauthorized")) { sessionExpired(); return; }
      names.forEach((name) => state.pending.delete(name));
      state.awaitToast = null;
      state.rawSig = "";
      toast("Không đổi được vị trí: " + msg, "alert");
      refreshState(true);
    }
  }

  async function probeSlots(names) {
    const list = (names || []).filter(Boolean);
    if (!list.length) return;
    list.forEach((n) => state.testing.add(n));
    state.rawSig = "";
    renderAll();
    toast(list.length > 1 ? `Đang kiểm tra ${list.length} proxy…` : `Đang kiểm tra ${list[0]}…`, "info");
    if (list.length === 1) {
      try {
        const res = await BR.probeSlots(list);
        const r = (res && res.results && res.results[0]) || null;
        state.testing.delete(list[0]);
        await refreshState(true);
        if (r && r.ok) toast(`${r.name} hoạt động tốt · IP ${r.exit_ip} · ${r.latency_ms} ms`);
        else toast(`${list[0]} kiểm tra thất bại${r && r.error ? ": " + r.error : ""}`, "alert");
      } catch (err) {
        const msg = String(err && err.message ? err.message : err);
        state.testing.delete(list[0]);
        state.rawSig = "";
        if (msg.includes("unauthorized")) { sessionExpired(); return; }
        renderAll();
        toast("Kiểm tra thất bại: " + msg, "alert");
      }
      return;
    }
    // Kiểm tra nhiều proxy: gửi từng proxy song song để dòng nào xong trước
    // hiện kết quả ngay, không bắt cả bảng chờ proxy chậm nhất.
    let unauthorized = false;
    const results = [];
    await Promise.all(list.map(async (name) => {
      try {
        const res = await BR.probeSlots([name]);
        const r = (res && res.results && res.results[0]) || null;
        if (r) {
          results.push(r);
          const s = slotByName(name);
          if (s && r.ok) {
            s.exitIp = r.exit_ip || s.exitIp;
            s.latency = Number(r.latency_ms) || s.latency;
          }
        } else {
          results.push({ name, ok: false, error: "không có kết quả" });
        }
      } catch (err) {
        const msg = String(err && err.message ? err.message : err);
        if (msg.includes("unauthorized")) unauthorized = true;
        results.push({ name, ok: false, error: msg });
      } finally {
        state.testing.delete(name);
        state.rawSig = "";
        renderAll();
      }
    }));
    if (unauthorized) { sessionExpired(); return; }
    await refreshState(true);
    const ok = results.filter((r) => r.ok);
    const total = results.length || list.length;
    toast(`Đã kiểm tra xong · ${ok.length}/${total} proxy hoạt động tốt`, ok.length === total ? undefined : "alert");
  }

  async function testServer() {
    const btn = $("btnTestServer");
    if (!btn || btn.disabled) return;
    const server = ($("setServer").value || "").trim() || state.settings.server;
    const info = $("setServerInfo");
    btn.disabled = true;
    const original = btn.textContent;
    btn.textContent = "Đang kiểm tra…";
    if (info) info.textContent = "Đang kết nối…";
    try {
      const res = await BR.testServer(server, state.settings.acceptSelfSigned);
      const { host, port } = serverParts(res.server || server);
      const hp = host + (port ? ":" + port : "");
      if (info) info.textContent = `${hp} · phản hồi ${res.ms} ms · TLS`;
      if (res.server && res.server !== state.settings.server) {
        state.settings.server = res.server;
        $("setServer").value = res.server;
        persistSettings();
      }
      state.serverMs = res.ms;
      state.serverOk = true;
      updateServerPresentation();
      toast(`Kết nối OK · ${hp} · ${res.ms} ms`);
    } catch (err) {
      const msg = String(err && err.message ? err.message : err);
      if (info) info.textContent = "Không kết nối được: " + msg;
      state.serverOk = false;
      updateServerPresentation();
      toast("Kiểm tra kết nối thất bại: " + msg, "alert");
    } finally {
      btn.disabled = false;
      btn.textContent = original || "Kiểm tra";
    }
  }

  /* ------------------------------------------------------------------ */
  /* Modal                                                               */
  /* ------------------------------------------------------------------ */

  function openModal() {
    const bd = $("modalBackdrop");
    bd.classList.remove("hidden");
    bd.classList.remove("is-opening");
    // Chỉ phát hiệu ứng mở đúng một lần khi mở hộp thoại.
    void bd.offsetWidth;
    bd.classList.add("is-opening");
    setTimeout(() => bd.classList.remove("is-opening"), 260);
  }
  function closeModal() {
    state.modal = null;
    state.modalSig = "";
    $("modalBackdrop").classList.add("hidden");
    $("modalBackdrop").classList.remove("is-opening");
    $("modalContent").innerHTML = "";
  }

  function modalDataSig() {
    return JSON.stringify(state.slots.map((s) => [s.name, s.server])) + "|" +
      state.countries.map((c) => [c.name, c.hosts.map((h) => h.host).join(",")]).join("|");
  }

  function openCountryModal(targets) {
    if (!state.slots.length) return;
    const ids = targets && targets.length ? targets : (state.checked.size ? [...state.checked] : [state.selectedId]);
    const first = slotById(ids[0]) || state.slots[0];
    const c = countryByName(first.country) || state.countries[0];
    const endpoint = ids.length === 1 && c ? firstFreeEndpoint(c, first.name) : "";
    state.modal = { type: "country", targets: ids, country: c ? c.name : first.country, endpoint, search: "" };
    state.modalSig = modalDataSig();
    renderModal();
    openModal();
  }

  function selectModalCountry(name) {
    const m = state.modal;
    if (!m || m.type !== "country") return;
    const c = countryByName(name);
    if (!c) return;
    const first = slotById(m.targets[0]);
    m.country = name;
    m.endpoint = m.targets.length > 1 ? "" : firstFreeEndpoint(c, first ? first.name : "");
    // Cập nhật tại chỗ: không dựng lại hộp thoại, không nháy.
    renderModalOptions();
  }

  function computeModalView(m, first, selCountry) {
    const multi = m.targets.length > 1;
    const usage = usageByServer();
    let endpoints = "";
    let hintHtml = "";
    let hintClass = "ok";
    let applyDisabled = true;
    if (multi) {
      const alloc = allocationForCountry(selCountry.name, m.targets);
      const assignedTo = new Map(alloc.assignment.map((a) => [a.host, a.name]));
      const targetNames = new Set(m.targets.map((id) => slotById(id)).filter(Boolean).map((s) => s.name));
      endpoints = (selCountry.hosts || []).map((h) => {
        const users = usage.get(h.host) || [];
        const outside = users.filter((n) => !targetNames.has(n));
        const assignedName = assignedTo.get(h.host);
        let badge = "";
        let cls = " is-static";
        if (outside.length) {
          badge = `<span class="endpoint-badge used">Đang dùng · ${esc(outside.join(", "))}</span>`;
        } else if (assignedName) {
          badge = `<span class="endpoint-badge assigned">Gán cho ${esc(assignedName)}</span>`;
          cls += " is-assigned";
        } else {
          badge = `<span class="endpoint-badge free">Trống</span>`;
        }
        return `<div class="endpoint-row${cls}" aria-selected="${assignedName ? "true" : "false"}">
          <span class="radio"></span>
          <span class="endpoint-row__txt"><span class="endpoint-host">${esc(h.host)}</span><span class="endpoint-sub">${esc(selCountry.vi)}${h.city ? " · " + esc(h.city) : ""}${h.ip ? " · " + esc(h.ip) : ""}</span></span>
          <span class="endpoint-row__badges">${badge}</span>
        </div>`;
      }).join("");
      applyDisabled = !alloc.complete;
      if (alloc.complete) {
        hintClass = "ok";
        hintHtml = `${svg("info", "icon--sm")} Tự gán ${alloc.assignment.length} endpoint khác nhau — không trùng điểm`;
      } else {
        hintClass = "warn";
        hintHtml = `${svg("alert", "icon--sm")} ${esc(selCountry.vi)} chỉ còn ${alloc.available.length} endpoint trống cho ${m.targets.length} proxy — chọn quốc gia khác hoặc giảm số proxy`;
      }
    } else {
      const freeHosts = (selCountry.hosts || []).filter((h) => endpointFreeFor(h.host, first.name, usage));
      if (m.endpoint && !freeHosts.some((h) => h.host === m.endpoint)) m.endpoint = "";
      if (!m.endpoint && freeHosts.length) m.endpoint = freeHosts[0].host;
      endpoints = (selCountry.hosts || []).map((h) => {
        const users = usage.get(h.host) || [];
        const others = users.filter((n) => n !== first.name);
        const blocked = others.length > 0;
        const isCurrent = h.host === first.server;
        const selected = h.host === m.endpoint && !blocked;
        let badge = "";
        if (blocked) badge = `<span class="endpoint-badge used">Đang dùng · ${esc(others.join(", "))}</span>`;
        else if (isCurrent) badge = `<span class="endpoint-badge current">Hiện tại</span>`;
        return `<button class="endpoint-row" data-pick-endpoint="${esc(h.host)}" data-endpoint-country="${esc(selCountry.name)}" data-endpoint-city="${esc(h.city || "")}" data-endpoint-ip="${esc(h.ip || "")}" aria-selected="${selected ? "true" : "false"}"${blocked ? " disabled" : ""} title="${blocked ? `Endpoint đang được ${esc(others.join(", "))} sử dụng` : esc(h.host)}">
          <span class="radio"></span>
          <span class="endpoint-row__txt"><span class="endpoint-host">${esc(h.host)}</span><span class="endpoint-sub">${esc(selCountry.vi)}${h.city ? " · " + esc(h.city) : ""}${h.ip ? " · " + esc(h.ip) : ""}</span></span>
          ${badge ? `<span class="endpoint-row__badges">${badge}</span>` : ""}
        </button>`;
      }).join("");
      applyDisabled = !m.endpoint;
      if (freeHosts.length) {
        hintClass = "ok";
        hintHtml = `${svg("info", "icon--sm")} Endpoint đang được proxy khác dùng sẽ bị khoá để tránh trùng điểm`;
      } else {
        hintClass = "warn";
        hintHtml = `${svg("alert", "icon--sm")} ${esc(selCountry.vi)} không còn endpoint trống — hãy chọn quốc gia khác`;
      }
    }
    return { endpoints, hintHtml, hintClass, applyDisabled };
  }

  // Cập nhật phần bên phải + nút áp dụng tại chỗ, không dựng lại toàn bộ hộp thoại
  // (dựng lại làm hiệu ứng mở chạy lại và gây nháy mỗi lần chọn quốc gia/endpoint).
  function renderModalOptions() {
    const m = state.modal;
    if (!m || m.type !== "country") return;
    const first = slotById(m.targets[0]) || state.slots[0];
    if (!first) return;
    const selCountry = countryByName(m.country) || state.countries[0];
    if (!selCountry) return;
    const listEl = $("endpointList");
    if (!listEl) { renderModal(); return; }
    m.country = selCountry.name;
    const view = computeModalView(m, first, selCountry);
    const titleEl = $("endpointTitle");
    if (titleEl) titleEl.textContent = `${selCountry.vi} · ${selCountry.name}`;
    const countEl = $("endpointCount");
    if (countEl) countEl.textContent = `${selCountry.hosts.length} endpoint`;
    listEl.innerHTML = view.endpoints;
    const hintEl = $("modalHint");
    if (hintEl) {
      hintEl.className = "dialog__hint " + view.hintClass;
      hintEl.innerHTML = view.hintHtml;
    }
    const applyBtn = $("modalApply");
    if (applyBtn) applyBtn.disabled = view.applyDisabled;
    document.querySelectorAll("#pickerList [data-pick-country]").forEach((b) => {
      b.setAttribute("aria-selected", b.getAttribute("data-pick-country") === selCountry.name ? "true" : "false");
    });
  }

  function renderModal() {
    const m = state.modal;
    if (!m) return;
    if (m.type === "shared") { renderSharedModal(); return; }
    if (m.type === "password") { renderPasswordModal(); return; }
    const first = slotById(m.targets[0]) || state.slots[0];
    if (!first) return;
    const selCountry = countryByName(m.country) || state.countries[0];
    if (!selCountry) return;
    const multi = m.targets.length > 1;
    const q = m.search.trim().toLowerCase();
    let countries = state.countries.filter((c) => !q || [c.name, c.vi, c.code].join(" ").toLowerCase().includes(q));
    if (!countries.length) countries = [selCountry];
    const countryRows = countries.map((c) => `<button class="picker-row" data-pick-country="${esc(c.name)}" aria-selected="${c.name === selCountry.name ? "true" : "false"}">
      ${flag(c.code, 15)}
      <span class="picker-row__txt"><span class="picker-row__t">${esc(c.vi)}</span><span class="picker-row__s">${esc(c.name)}</span></span>
      <span class="count">${c.hosts.length}</span>
    </button>`).join("");
    const view = computeModalView(m, first, selCountry);
    const title = multi ? `Đổi vị trí cho ${m.targets.length} proxy` : `Đổi vị trí cho ${first.name}`;
    const sub = multi
      ? "Chọn quốc gia — hệ thống tự gán cho mỗi proxy một endpoint khác nhau, không trùng điểm."
      : `Hiện tại: ${first.countryVi}${first.city ? " · " + first.city : ""} — ${first.server}. Endpoint đã dùng bởi proxy khác sẽ bị khoá.`;
    $("modalContent").innerHTML = `<div class="dialog glass-strong" role="dialog" aria-modal="true" aria-label="${esc(title)}">
      <div class="dialog__header">
        <div class="dialog__header-txt"><div class="dialog__title">${esc(title)}</div><div class="dialog__sub">${esc(sub)}</div></div>
        <button class="modal-close" data-modal-close title="Đóng">${svg("close", "icon--sm")}</button>
      </div>
      <div class="dialog__body">
        <div class="country-picker">
          <div class="picker-col">
            <div class="picker-search">${svg("search", "icon--sm")}<input id="modalSearch" placeholder="Tìm quốc gia…" value="${esc(m.search)}" spellcheck="false"></div>
            <div class="picker-list" id="pickerList">${countryRows}</div>
          </div>
          <div class="picker-col">
            <div class="picker-search" style="justify-content:space-between"><span id="endpointTitle" style="font-weight:600;color:var(--text-secondary)">${esc(selCountry.vi)} · ${esc(selCountry.name)}</span><span id="endpointCount" style="font-size:11px">${selCountry.hosts.length} endpoint</span></div>
            <div class="endpoint-list" id="endpointList">${view.endpoints}</div>
          </div>
        </div>
      </div>
      <div class="dialog__footer">
        <span id="modalHint" class="dialog__hint ${view.hintClass}">${view.hintHtml}</span>
        <span class="spacer"></span>
        <button class="btn btn--sm" data-modal-close>Hủy</button>
        <button class="btn btn--sm btn--primary" id="modalApply"${view.applyDisabled ? " disabled" : ""}>${svg("pin", "icon--sm")} Đổi vị trí</button>
      </div>
    </div>`;
  }

  function renderSharedModal() {
    const httpUrl = formatCredUrl(state.anyUser, state.anyPass, "http");
    const socksUrl = formatCredUrl(state.anyUser, state.anyPass, "socks5");
    $("modalContent").innerHTML = `<div class="dialog dialog--sm glass-strong" role="dialog" aria-modal="true" aria-label="Tài khoản dùng chung">
      <div class="dialog__header"><div class="dialog__header-txt"><div class="dialog__title">Tài khoản dùng chung</div><div class="dialog__sub">Một tài khoản proxy tự chọn ngẫu nhiên một slot đang kết nối ở mỗi lần dùng.</div></div><button class="modal-close" data-modal-close title="Đóng">${svg("close", "icon--sm")}</button></div>
      <div class="dialog__body">
        <div class="shared-box">
          <div class="cred-row"><span class="cred-label">User</span><span class="cred-val">${esc(state.anyUser)}</span><button class="copy-btn" data-copy-text="${esc(state.anyUser)}" data-copy-msg="Đã copy user dùng chung" title="Copy user">${svg("copy", "icon--sm")}</button></div>
          <div class="cred-row"><span class="cred-label">Pass</span><span class="cred-val">${esc(state.anyPass)}</span><button class="copy-btn" data-copy-text="${esc(state.anyPass)}" data-copy-msg="Đã copy mật khẩu dùng chung" title="Copy pass">${svg("copy", "icon--sm")}</button></div>
          <div class="shared-urls">
            <button class="shared-url" data-copy-text="${esc(httpUrl)}" data-copy-msg="Đã copy HTTP proxy dùng chung">${svg("link", "icon--sm")}<span>${esc(httpUrl)}</span>${svg("copy", "icon--sm")}</button>
            <button class="shared-url" data-copy-text="${esc(socksUrl)}" data-copy-msg="Đã copy SOCKS5 dùng chung">${svg("route", "icon--sm")}<span>${esc(socksUrl)}</span>${svg("copy", "icon--sm")}</button>
          </div>
        </div>
      </div>
      <div class="dialog__footer"><span class="dialog__hint">${svg("info", "icon--sm")} Cùng host ${esc(hostAddr())} · HTTP &amp; SOCKS5</span><span class="spacer"></span><button class="btn btn--sm btn--primary" data-modal-close>Đóng</button></div>
    </div>`;
  }

  function renderPasswordModal() {
    $("modalContent").innerHTML = `<div class="dialog dialog--sm glass-strong" role="dialog" aria-modal="true" aria-label="Đổi mật khẩu quản trị">
      <div class="dialog__header"><div class="dialog__header-txt"><div class="dialog__title">Đổi mật khẩu quản trị</div><div class="dialog__sub">Mật khẩu mới dùng để đăng nhập ZimiProxy Manager từ mọi thiết bị.</div></div><button class="modal-close" data-modal-close title="Đóng">${svg("close", "icon--sm")}</button></div>
      <div class="dialog__body">
        <div class="shared-box" style="gap:10px">
          <label class="field"><span class="field__label">Mật khẩu hiện tại</span><div class="input">${svg("lock", "icon--sm")}<input id="passCurrent" type="password" autocomplete="current-password" placeholder="Nhập mật khẩu hiện tại"></div></label>
          <label class="field"><span class="field__label">Mật khẩu mới</span><div class="input">${svg("key", "icon--sm")}<input id="passNew" type="password" autocomplete="new-password" placeholder="Ít nhất 4 ký tự"></div></label>
          <label class="field"><span class="field__label">Nhập lại mật khẩu mới</span><div class="input">${svg("key", "icon--sm")}<input id="passConfirm" type="password" autocomplete="new-password" placeholder="Nhập lại mật khẩu mới"></div></label>
          <div id="passError" class="login-err"></div>
        </div>
      </div>
      <div class="dialog__footer"><span class="dialog__hint">${svg("info", "icon--sm")} Mật khẩu lưu trên máy chủ, không lưu trên thiết bị</span><span class="spacer"></span><button class="btn btn--sm" data-modal-close>Hủy</button><button class="btn btn--sm btn--primary" id="passApply">${svg("check", "icon--sm")} Đổi mật khẩu</button></div>
    </div>`;
    const btn = $("passApply");
    if (btn) btn.addEventListener("click", submitPasswordChange);
    ["passCurrent", "passNew", "passConfirm"].forEach((id) => {
      const el = $(id);
      if (el) el.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); submitPasswordChange(); } });
    });
    setTimeout(() => { const el = $("passCurrent"); if (el) el.focus(); }, 60);
  }

  async function submitPasswordChange() {
    const cur = $("passCurrent") ? $("passCurrent").value : "";
    const nw = $("passNew") ? $("passNew").value : "";
    const cf = $("passConfirm") ? $("passConfirm").value : "";
    const err = $("passError");
    if (!cur) { err.textContent = "Vui lòng nhập mật khẩu hiện tại."; return; }
    if (nw.length < 4) { err.textContent = "Mật khẩu mới cần ít nhất 4 ký tự."; return; }
    if (nw !== cf) { err.textContent = "Mật khẩu nhập lại không khớp."; return; }
    const btn = $("passApply");
    if (!btn || btn.disabled) return;
    btn.disabled = true;
    const original = btn.innerHTML;
    btn.textContent = "Đang đổi…";
    try {
      await BR.changePassword(cur, nw);
      closeModal();
      toast("Đã đổi mật khẩu quản trị");
      loadActivity();
    } catch (e) {
      const msg = String(e && e.message ? e.message : e);
      if (msg.includes("unauthorized")) { closeModal(); sessionExpired(); return; }
      if (err) err.textContent = msg;
      btn.disabled = false;
      btn.innerHTML = original;
    }
  }

  /* ------------------------------------------------------------------ */
  /* Events                                                              */
  /* ------------------------------------------------------------------ */

  document.addEventListener("click", (e) => {
    const t = e.target;
    const closest = (sel) => (t.closest ? t.closest(sel) : null);

    if (closest("[data-modal-close]")) { closeModal(); return; }

    const navBtn = closest("#nav [data-nav]");
    if (navBtn) { switchPage(navBtn.getAttribute("data-nav"), navBtn.getAttribute("data-filter")); return; }
    if (closest("#navShared")) {
      if (!state.loggedIn) return;
      state.modal = { type: "shared" };
      renderModal();
      openModal();
      return;
    }

    if (closest("#brandToggle")) {
      const collapsed = $("appView").classList.toggle("sidebar-collapsed");
      try { localStorage.setItem("zp.sidebarCollapsed", collapsed ? "1" : "0"); } catch (e) {}
      const btn = $("brandToggle");
      if (btn) btn.title = collapsed ? "Mở rộng thanh bên" : "Thu gọn thanh bên";
      requestAnimationFrame(positionToast);
      setTimeout(positionToast, 220);
      return;
    }

    const fseg = closest("#filterSeg [data-filter]");
    if (fseg) { state.filter = fseg.getAttribute("data-filter"); state.rawSig = ""; renderAll(); return; }
    const cseg = closest("#countryFilterSeg [data-country-filter]");
    if (cseg) { state.countryFilter = cseg.getAttribute("data-country-filter"); renderCountries(); return; }
    const aseg = closest("#activitySeg [data-actfilter]");
    if (aseg) { state.actFilter = aseg.getAttribute("data-actfilter"); renderHeader(); renderActivity(); return; }

    if (closest("[data-close-inspector]")) {
      state.showInspector = false;
      renderRows();
      renderInspector();
      return;
    }

    const row = closest("[data-row]");
    if (row && !closest("button")) {
      const id = Number(row.getAttribute("data-row"));
      if (state.selectedId === id && state.showInspector) state.showInspector = false;
      else { state.selectedId = id; state.showInspector = true; }
      state.rawSig = "";
      renderRows();
      renderInspector();
      return;
    }
    const check = closest("[data-check]");
    if (check) {
      e.stopPropagation();
      const id = Number(check.getAttribute("data-check"));
      if (state.checked.has(id)) state.checked.delete(id); else state.checked.add(id);
      renderRows();
      return;
    }
    if (closest("#checkAll")) {
      const list = visibleSlots();
      const all = list.length && list.every((s) => state.checked.has(s.id));
      list.forEach((s) => { if (all) state.checked.delete(s.id); else state.checked.add(s.id); });
      renderRows();
      return;
    }
    if (closest("#bulkClear")) { state.checked.clear(); renderRows(); return; }
    if (closest("#bulkChange")) { openCountryModal([...state.checked]); return; }
    if (closest("#bulkReconnect")) { const ids = [...state.checked]; if (ids.length) reconnectSlots(ids); return; }

    const copyHttp = closest("[data-copy-http]");
    if (copyHttp) {
      const s = slotById(copyHttp.getAttribute("data-copy-http"));
      if (s) copyText(proxyUrl(s, "http"), `Đã copy HTTP proxy ${s.name}`);
      return;
    }
    const copySocks = closest("[data-copy-socks]");
    if (copySocks) {
      const s = slotById(copySocks.getAttribute("data-copy-socks"));
      if (s) copyText(proxyUrl(s, "socks5"), `Đã copy SOCKS5 ${s.name}`);
      return;
    }
    const copyIp = closest("[data-copy-ip]");
    if (copyIp) {
      const s = slotById(copyIp.getAttribute("data-copy-ip"));
      if (s) {
        if (s.exitIp) copyText(s.exitIp, `Đã copy IP ${s.exitIp}`);
        else toast("Chưa có IP đầu ra — hãy kiểm tra proxy trước", "alert");
      }
      return;
    }
    const copyUser = closest("[data-copy-user]");
    if (copyUser) { const s = slotById(copyUser.getAttribute("data-copy-user")); if (s) copyText(s.user, "Đã copy user"); return; }
    const copyPass = closest("[data-copy-pass]");
    if (copyPass) { const s = slotById(copyPass.getAttribute("data-copy-pass")); if (s) copyText(s.pass, "Đã copy mật khẩu"); return; }
    const copyTextBtn = closest("[data-copy-text]");
    if (copyTextBtn) { copyText(copyTextBtn.getAttribute("data-copy-text"), copyTextBtn.getAttribute("data-copy-msg")); return; }

    if (closest("[data-reveal-pass]")) {
      state.settings.showPasswords = !state.settings.showPasswords;
      setSwitch("showPassSwitch", state.settings.showPasswords);
      persistSettings();
      renderInspector();
      return;
    }
    const star = closest("[data-star]");
    if (star) {
      const s = slotById(star.getAttribute("data-star"));
      if (s) {
        s.pinned = !s.pinned;
        const pinned = new Set(state.settings.pinned);
        if (s.pinned) pinned.add(s.name); else pinned.delete(s.name);
        state.settings.pinned = [...pinned];
        persistSettings();
        state.rawSig = "";
        renderAll();
        toast(s.pinned ? `Đã ghim ${s.name}` : `Đã bỏ ghim ${s.name}`);
      }
      return;
    }
    const openChange = closest("[data-open-change]");
    if (openChange) { openCountryModal([Number(openChange.getAttribute("data-open-change"))]); return; }
    const testBtn = closest("[data-test]");
    if (testBtn) {
      const s = slotById(testBtn.getAttribute("data-test"));
      if (s) probeSlots([s.name]);
      return;
    }
    const rec = closest("[data-reconnect]");
    if (rec) { const s = slotById(rec.getAttribute("data-reconnect")); if (s) reconnectSlots([s.id]); return; }

    const pickCountry = closest("[data-pick-country]");
    if (pickCountry) {
      selectModalCountry(pickCountry.getAttribute("data-pick-country"));
      return;
    }
    const pickEndpoint = closest("[data-pick-endpoint]");
    if (pickEndpoint) {
      if (state.modal && state.modal.type === "country" && state.modal.targets.length === 1) {
        state.modal.endpoint = pickEndpoint.getAttribute("data-pick-endpoint");
        // Chọn điểm tại chỗ — không dựng lại danh sách, không nháy.
        document.querySelectorAll("#endpointList [data-pick-endpoint]").forEach((b) => {
          b.setAttribute("aria-selected", b.getAttribute("data-pick-endpoint") === state.modal.endpoint ? "true" : "false");
        });
        const applyBtn = $("modalApply");
        if (applyBtn) applyBtn.disabled = !state.modal.endpoint;
      }
      return;
    }
    if (closest("#modalApply")) {
      const m = state.modal;
      if (!m || m.type !== "country") return;
      if (m.targets.length === 1) {
        const target = slotById(m.targets[0]);
        if (!target || !m.endpoint) return;
        const country = m.country;
        const server = m.endpoint;
        closeModal();
        applyLocationItems([{ name: target.name, server }], country);
      } else {
        const alloc = allocationForCountry(m.country, m.targets);
        if (!alloc.complete) {
          toast("Không đủ endpoint trống để gán khác nhau cho các proxy đã chọn", "alert");
          return;
        }
        const items = alloc.assignment.map((a) => ({ name: a.name, server: a.host }));
        const country = m.country;
        closeModal();
        applyLocationItems(items, country);
      }
      return;
    }

    if (closest("#btnChangeLocation")) { openCountryModal(state.checked.size ? [...state.checked] : [state.selectedId]); return; }
    if (closest("#btnReconnect")) { const ids = state.checked.size ? [...state.checked] : [state.selectedId]; reconnectSlots(ids); return; }
    if (closest("#btnTestAll")) { probeSlots(state.slots.map((s) => s.name)); return; }
    if (closest("#btnReconnectAll")) { reconnectSlots(state.slots.map((s) => s.id)); return; }
    if (closest("#btnRefresh")) {
      const btn = $("btnRefresh");
      const ic = btn ? btn.querySelector("svg") : null;
      if (ic) ic.classList.add("spin");
      if (state.checked.size === 0) toast("Đang làm mới trạng thái…", "info");
      Promise.all([refreshState(false), loadActivity()]).then(([ok]) => {
        if (ic) ic.classList.remove("spin");
        if (ok && state.loggedIn) toast("Đã đồng bộ trạng thái mới nhất");
      });
      return;
    }
    if (closest("#btnCopyAllList") || closest("#btnCopyAll")) {
      if (!state.slots.length) return;
      const proto = state.settings.format === "socks" ? "socks5" : "http";
      const all = state.slots.map((s) => formatCredUrl(s.user, s.pass, proto)).join("\n");
      const mode = state.settings.copyFormat || "url";
      const modeLabel = mode === "userat" ? "User:Pass@IP" : mode === "ipfirst" ? "IP:Port:User:Pass" : (proto === "socks5" ? "URL SOCKS5" : "URL HTTP");
      copyText(all, `Đã copy ${state.slots.length} proxy (${modeLabel})`);
      return;
    }
    if (closest("#btnInspector")) {
      state.showInspector = !state.showInspector;
      state.rawSig = "";
      renderRows();
      renderInspector();
      requestAnimationFrame(positionToast);
      return;
    }

    const countryCard = closest("[data-country-card]");
    if (countryCard) {
      openCountryModal(state.checked.size ? [...state.checked] : [state.selectedId]);
      selectModalCountry(countryCard.getAttribute("data-country-card"));
      return;
    }

    if (closest("#themeSeg [data-theme-choice]")) {
      applyTheme(closest("#themeSeg [data-theme-choice]").getAttribute("data-theme-choice"));
      return;
    }
    const accentChoice = closest("#swatches [data-accent-choice]");
    if (accentChoice) { applyAccent(accentChoice.getAttribute("data-accent-choice")); return; }
    const densityChoice = closest("#densitySeg [data-density-choice]");
    if (densityChoice) { applyDensity(densityChoice.getAttribute("data-density-choice")); return; }
    const formatChoice = closest("#formatSeg [data-format]");
    if (formatChoice) {
      state.settings.format = formatChoice.getAttribute("data-format");
      document.querySelectorAll("#formatSeg [data-format]").forEach((b) => {
        b.setAttribute("aria-selected", b === formatChoice ? "true" : "false");
      });
      persistSettings();
      toast(state.settings.format === "http" ? "Giao thức tự copy: HTTP" : "Giao thức tự copy: SOCKS5");
      return;
    }
    const copyFormatChoice = closest("#copyFormatSeg [data-copy-format]");
    if (copyFormatChoice) {
      state.settings.copyFormat = copyFormatChoice.getAttribute("data-copy-format");
      document.querySelectorAll("#copyFormatSeg [data-copy-format]").forEach((b) => {
        b.setAttribute("aria-selected", b === copyFormatChoice ? "true" : "false");
      });
      persistSettings();
      const labels = { url: "URL đầy đủ", userat: "User:Pass@IP:Port", ipfirst: "IP:Port:User:Pass" };
      toast("Kiểu copy: " + (labels[state.settings.copyFormat] || "URL đầy đủ"));
      return;
    }
    if (closest("#glassSwitch")) {
      applyGlass(!state.settings.glass);
      toast(state.settings.glass ? "Đã bật hiệu ứng kính" : "Đã tắt hiệu ứng kính");
      return;
    }
    if (closest("#showPassSwitch")) {
      state.settings.showPasswords = !state.settings.showPasswords;
      setSwitch("showPassSwitch", state.settings.showPasswords);
      persistSettings();
      if (state.page === "proxies") renderInspector();
      return;
    }
    if (closest("#acceptSelfSwitch")) {
      state.settings.acceptSelfSigned = !state.settings.acceptSelfSigned;
      setSwitch("acceptSelfSwitch", state.settings.acceptSelfSigned);
      persistSettings();
      updateServerPresentation();
      toast(state.settings.acceptSelfSigned ? "Đã bật chấp nhận chứng chỉ tự ký" : "Đã tắt chấp nhận chứng chỉ tự ký");
      return;
    }
    if (closest("#autoCopySwitch")) {
      state.settings.autoCopy = !state.settings.autoCopy;
      setSwitch("autoCopySwitch", state.settings.autoCopy);
      persistSettings();
      toast(state.settings.autoCopy ? "Đã bật tự copy sau khi đổi vị trí" : "Đã tắt tự copy sau khi đổi vị trí");
      return;
    }
    if (closest("#rememberSwitch")) {
      state.settings.remember = !state.settings.remember;
      setSwitch("rememberSwitch", state.settings.remember);
      setSwitch("loginRememberBox", state.settings.remember);
      persistSettings();
      toast(state.settings.remember ? "Đã bật ghi nhớ đăng nhập" : "Đã tắt ghi nhớ đăng nhập");
      return;
    }
    if (closest("#refreshSelect")) {
      const cur = REFRESH_OPTIONS.indexOf(Number(state.settings.refreshSec));
      const next = REFRESH_OPTIONS[(cur + 1) % REFRESH_OPTIONS.length];
      state.settings.refreshSec = next;
      applySettingsToUI();
      persistSettings();
      schedulePoll();
      toast("Tự động làm mới: " + refreshText(next));
      return;
    }
    if (closest("#btnTestServer")) { testServer(); return; }
    if (closest("#btnResetSettings")) { resetUiDefaults(); return; }
    if (closest("#btnRefreshCatalog") || closest("#btnRefreshCatalogTop")) { refreshCatalogManual(); return; }
    if (closest("#btnChangeAdminPass")) {
      state.modal = { type: "password" };
      renderPasswordModal();
      openModal();
      return;
    }
    if (closest("#btnLogoutSettings") || closest("#logoutBtn")) { doLogout(); return; }
    if (closest("#themeBtn")) { applyTheme(state.settings.theme === "dark" ? "light" : "dark"); return; }
  });

  document.addEventListener("input", (e) => {
    if (e.target.id === "searchInput") {
      state.search = e.target.value;
      if (state.page === "proxies") { state.rawSig = ""; renderRows(); }
      else if (state.page === "countries") renderCountries();
      else if (state.page === "activity") renderActivity();
      return;
    }
    if (e.target.id === "modalSearch" && state.modal && state.modal.type === "country") {
      state.modal.search = e.target.value;
      const q = state.modal.search.trim().toLowerCase();
      const sel = countryByName(state.modal.country) || state.countries[0];
      let countries = state.countries.filter((c) => !q || [c.name, c.vi, c.code].join(" ").toLowerCase().includes(q));
      if (!countries.length && sel) countries = [sel];
      const box = $("pickerList");
      if (box) {
        box.innerHTML = countries.map((c) => `<button class="picker-row" data-pick-country="${esc(c.name)}" aria-selected="${c.name === state.modal.country ? "true" : "false"}">
          ${flag(c.code, 15)}
          <span class="picker-row__txt"><span class="picker-row__t">${esc(c.vi)}</span><span class="picker-row__s">${esc(c.name)}</span></span>
          <span class="count">${c.hosts.length}</span>
        </button>`).join("");
      }
    }
  });

  document.addEventListener("change", (e) => {
    if (e.target.id === "setServer") {
      const value = e.target.value.trim();
      if (!value) return;
      state.settings.server = value;
      persistSettings();
      toast("Đã lưu địa chỉ máy chủ — áp dụng cho lần đăng nhập sau");
    }
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && state.modal) { closeModal(); return; }
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (state.loggedIn && state.page !== "settings" && $("searchInput")) {
        $("searchInput").focus();
        $("searchInput").select();
      }
    }
  });

  /* ------------------------------------------------------------------ */
  /* Đăng nhập / phiên                                                   */
  /* ------------------------------------------------------------------ */

  function revealWindow() {
    if (state.windowShown) return;
    state.windowShown = true;
    if (BR && BR.inTauri) BR.uiReady().catch(() => {});
  }

  function showLoginView(message) {
    state.loggedIn = false;
    if (state.pollTimer) clearTimeout(state.pollTimer);
    $("appView").classList.add("hidden");
    $("loginView").classList.remove("hidden");
    if ($("loginServer")) $("loginServer").value = state.settings.server || "";
    if ($("loginPass")) $("loginPass").value = "";
    if ($("loginErr")) $("loginErr").textContent = message || "";
    setSwitch("loginRememberBox", state.settings.remember);
    revealWindow();
    setTimeout(() => { if ($("loginPass")) $("loginPass").focus(); }, 80);
  }

  function showAppView() {
    state.loggedIn = true;
    $("loginView").classList.add("hidden");
    $("appView").classList.remove("hidden");
    state.rawSig = "";
    applySettingsToUI();
    renderAll();
    schedulePoll();
    revealWindow();
  }

  function sessionExpired() {
    if (!state.loggedIn) return;
    if (state.pollTimer) clearTimeout(state.pollTimer);
    state.checked.clear();
    state.pending.clear();
    state.testing.clear();
    state.activities = [];
    state.slots = [];
    state.anyUser = "";
    state.anyPass = "";
    state.awaitToast = null;
    state.catalog = null;
    state.catalogSeen = false;
    state.catalogPending = false;
    state.rawSig = "";
    showLoginView("Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.");
    toast("Phiên đăng nhập đã hết hạn", "alert");
  }

  async function doLogout() {
    closeModal();
    if (state.pollTimer) clearTimeout(state.pollTimer);
    try { await BR.logout(); } catch (e) {}
    state.checked.clear();
    state.pending.clear();
    state.testing.clear();
    state.activities = [];
    state.slots = [];
    state.anyUser = "";
    state.anyPass = "";
    state.selectedId = null;
    state.awaitToast = null;
    state.catalog = null;
    state.catalogSeen = false;
    state.catalogPending = false;
    state.page = "proxies";
    state.filter = "all";
    state.search = "";
    state.rawSig = "";
    showLoginView("");
    toast("Đã đăng xuất");
  }

  async function doLogin(e) {
    if (e) e.preventDefault();
    const serverInput = $("loginServer").value.trim();
    const pass = $("loginPass").value;
    const remember = $("loginRememberBox").getAttribute("aria-checked") === "true";
    const err = $("loginErr");
    err.textContent = "";
    if (!serverInput) { err.textContent = "Vui lòng nhập địa chỉ máy chủ."; return; }
    if (!pass) { err.textContent = "Vui lòng nhập mật khẩu quản trị."; return; }
    const btn = $("loginSubmit");
    if (!btn || btn.disabled) return;
    const original = btn.innerHTML;
    btn.disabled = true;
    btn.innerHTML = `${svg("refresh", "icon--sm")} <span>Đang đăng nhập…</span>`;
    const spin = btn.querySelector("svg");
    if (spin) spin.classList.add("spin");
    try {
      const res = await BR.login(serverInput, pass, remember, state.settings.acceptSelfSigned);
      state.settings.server = (res && res.server) || serverInput;
      state.settings.remember = remember;
      state.server = state.settings.server;
      state.activities = [];
      state.checked.clear();
      state.pending.clear();
      state.testing.clear();
      state.selectedId = null;
      state.awaitToast = null;
      state.catalog = null;
      state.catalogSeen = false;
      state.catalogPending = false;
      applyServerState(res.state);
      await loadActivity();
      $("loginPass").value = "";
      state.page = "proxies";
      state.filter = "all";
      showAppView();
      toast("Đăng nhập thành công");
      persistSettings();
    } catch (ex) {
      err.textContent = String(ex && ex.message ? ex.message : ex);
    } finally {
      btn.disabled = false;
      btn.innerHTML = original;
    }
  }

  function initWindowChrome() {
    if (BR && BR.inTauri) document.documentElement.classList.add("tauri");
    const min = $("winMin");
    const max = $("winMax");
    const close = $("winClose");
    if (min) min.addEventListener("click", (e) => { e.stopPropagation(); if (BR.inTauri) BR.winMinimize().catch(() => {}); });
    if (max) max.addEventListener("click", (e) => { e.stopPropagation(); if (BR.inTauri) BR.winToggleMaximize().then(updateMaxIcon).catch(() => {}); });
    if (close) close.addEventListener("click", (e) => { e.stopPropagation(); if (BR.inTauri) BR.winClose().catch(() => {}); });

    document.querySelectorAll(".drag-region").forEach((el) => {
      el.addEventListener("mousedown", (e) => {
        if (e.button !== 0 || !BR.inTauri) return;
        if (e.target.closest("button, input, textarea, select, a, label, .search, .caption")) return;
        e.preventDefault();
        if (e.detail === 2) {
          BR.winToggleMaximize().then(updateMaxIcon).catch(() => {});
        } else {
          BR.winStartDrag().catch(() => {});
        }
      });
    });
    if (BR && BR.inTauri) {
      setInterval(() => { BR.winIsMaximized().then(updateMaxIcon).catch(() => {}); }, 900);
    }
  }

  function updateMaxIcon(maximized) {
    const btn = $("winMax");
    if (!btn) return;
    const use = btn.querySelector("use");
    if (use) use.setAttribute("href", maximized ? "#i-restore" : "#i-max");
    btn.title = maximized ? "Khôi phục" : "Phóng to";
    btn.setAttribute("aria-label", btn.title);
  }

  /* ------------------------------------------------------------------ */
  /* Khởi động                                                           */
  /* ------------------------------------------------------------------ */

  async function boot() {
    initWindowChrome();
    try {
      if (localStorage.getItem("zp.sidebarCollapsed") === "1") {
        $("appView").classList.add("sidebar-collapsed");
        if ($("brandToggle")) $("brandToggle").title = "Mở rộng thanh bên";
      }
    } catch (e) {}
    document.documentElement.setAttribute("data-theme", "dark");
    let loaded = {};
    try { loaded = (await BR.loadSettings()) || {}; } catch (e) { loaded = {}; }
    state.settings = Object.assign({}, DEFAULT_SETTINGS, loaded, { pinned: Array.isArray(loaded.pinned) ? loaded.pinned : [] });
    if (!matchesRefresh(state.settings.refreshSec)) state.settings.refreshSec = 3;
    state.server = state.settings.server || DEFAULT_SETTINGS.server;
    applySettingsToUI();
    renderStatus();

    try {
      const info = await BR.getAppInfo();
      if (info && info.version) state.version = info.version;
    } catch (e) {}

    let res = null;
    try { res = await BR.restoreSession(); } catch (e) { res = { authenticated: false, error: String(e && e.message ? e.message : e) }; }
    if (res && res.authenticated && res.state) {
      state.server = res.server || state.settings.server;
      state.settings.server = state.server;
      state.activities = [];
      state.catalog = null;
      state.catalogSeen = false;
      state.catalogPending = false;
      applyServerState(res.state);
      await loadActivity();
      state.page = "proxies";
      state.filter = "all";
      showAppView();
    } else {
      showLoginView("");
      if (res && res.error) {
        const el = $("loginErr");
        if (el) el.textContent = res.error;
      }
    }

    setInterval(() => {
      if (!state.loggedIn) return;
      const el = $("sbSync");
      if (el) el.textContent = FMT.syncAgeLabel(state.lastSyncAt);
      tickRelativeTimes();
    }, 1000);
  }

  function matchesRefresh(v) {
    return [0, 3, 5, 10].includes(Number(v));
  }

  // Login events
  $("loginForm").addEventListener("submit", doLogin);
  $("loginEye").addEventListener("click", () => {
    const inp = $("loginPass");
    const show = inp.type === "password";
    inp.type = show ? "text" : "password";
    $("loginEye").querySelector("use").setAttribute("href", show ? "#i-eye-off" : "#i-eye");
  });
  $("loginRemember").addEventListener("click", () => {
    const box = $("loginRememberBox");
    const on = box.getAttribute("aria-checked") !== "true";
    box.setAttribute("aria-checked", on ? "true" : "false");
  });
  $("modalBackdrop").addEventListener("mousedown", (e) => { if (e.target === $("modalBackdrop")) closeModal(); });

  window.addEventListener("resize", () => {
    const toastEl = $("toast");
    if (toastEl && toastEl.classList.contains("show")) positionToast();
  });
  if (window.ResizeObserver) {
    const ro = new ResizeObserver(() => {
      const toastEl = $("toast");
      if (toastEl && toastEl.classList.contains("show")) positionToast();
    });
    [".sheet", ".workarea", ".tablearea"].forEach((sel) => {
      const el = document.querySelector(sel);
      if (el) ro.observe(el);
    });
  }
  const sheetEl = document.querySelector(".sheet");
  if (sheetEl) sheetEl.addEventListener("transitionend", () => {
    const toastEl = $("toast");
    if (toastEl && toastEl.classList.contains("show")) positionToast();
  });

  boot();
})();
