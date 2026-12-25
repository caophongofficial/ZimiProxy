(function () {
  "use strict";

  function hostShort(host) {
    return String(host || "").replace(".jumptoserver.com", "");
  }

  function serverParts(url) {
    let s = String(url || "").replace(/^https?:\/\//, "");
    const slash = s.indexOf("/");
    if (slash >= 0) s = s.slice(0, slash);
    const idx = s.lastIndexOf(":");
    if (idx > 0 && s.indexOf("]") < idx) {
      return { host: s.slice(0, idx), port: s.slice(idx + 1) };
    }
    return { host: s, port: "" };
  }

  function credUrl(user, pass, proto, host, mode) {
    const scheme = proto === "socks5" ? "socks5" : "http";
    const u = encodeURIComponent(user);
    const p = encodeURIComponent(pass);
    if (mode === "userat") return `${u}:${p}@${host}`;
    if (mode === "ipfirst") return `${host}:${u}:${p}`;
    return `${scheme}://${u}:${p}@${host}`;
  }

  function mergeCountries(catalog, aliases, serverCountries) {
    const byName = new Map(catalog.map((c) => [c.name, c]));
    const list = (serverCountries || []).map((sc) => {
      const name = sc.country || "";
      const meta = byName.get(name) || aliases[name] || { vi: name, code: "", tint: "#6b7280" };
      return {
        name,
        vi: meta.vi || name,
        code: meta.code || "",
        tint: meta.tint || "#6b7280",
        hosts: sc.hosts || [],
      };
    });
    list.sort((a, b) => a.vi.localeCompare(b.vi, "vi"));
    return list;
  }

  function idFromName(name, idx) {
    const m = String(name || "").match(/(\d+)\s*$/);
    return m ? Number(m[1]) : idx + 1;
  }

  function formatRelative(unixSec) {
    if (!unixSec) return "vừa xong";
    const diff = Math.max(0, Math.floor(Date.now() / 1000) - Number(unixSec));
    if (diff < 5) return "vừa xong";
    if (diff < 60) return `${diff} giây trước`;
    const min = Math.floor(diff / 60);
    if (min < 60) return `${min} phút trước`;
    const hours = Math.floor(min / 60);
    if (hours < 24) return `${hours} giờ trước`;
    const days = Math.floor(hours / 24);
    return days === 1 ? "hôm qua" : `${days} ngày trước`;
  }

  function formatClock(unixSec) {
    const d = new Date(Number(unixSec || 0) * 1000);
    if (isNaN(d.getTime())) return "";
    const hh = String(d.getHours()).padStart(2, "0");
    const mm = String(d.getMinutes()).padStart(2, "0");
    const now = new Date();
    if (d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate()) {
      return `${hh}:${mm}`;
    }
    return `${String(d.getDate()).padStart(2, "0")}/${String(d.getMonth() + 1).padStart(2, "0")} ${hh}:${mm}`;
  }

  function relativeUpdateLabel(ts) {
    return ts ? formatRelative(ts) : "—";
  }

  function syncAgeLabel(lastSyncAt) {
    if (!lastSyncAt) return "chưa đồng bộ";
    const diff = Math.max(0, Math.floor((Date.now() - lastSyncAt) / 1000));
    if (diff < 4) return "vừa xong";
    if (diff < 60) return `${diff} giây trước`;
    return `${Math.floor(diff / 60)} phút trước`;
  }

  function fallbackCopy(text) {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.cssText = "position:fixed;top:-1000px;left:-1000px;opacity:0";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    let ok = false;
    try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
    document.body.removeChild(ta);
    return ok;
  }

  function refreshText(sec) {
    const n = Number(sec);
    return n === 0 ? "Tắt" : `Mỗi ${n} giây`;
  }

  function refreshShort(sec) {
    const n = Number(sec);
    return n === 0 ? "Tắt" : `${n} giây`;
  }

  function flag(code, size) {
    const height = size || 15;
    const width = Math.round((height * 4) / 3);
    const cc = String(code || "").toLowerCase();
    if (!/^[a-z]{2}$/.test(cc)) return "";
    return `<span class="country-flag" style="width:${width}px;height:${height}px;background-image:url('assets/flags/${cc}.svg')" aria-hidden="true"></span>`;
  }

  function starSvg(pinned) {
    if (!pinned) return "";
    return `<svg class="pin-star"><use href="#i-star-fill"></use></svg>`;
  }

  window.ZIMI_FORMAT = {
    hostShort, serverParts, credUrl, mergeCountries, idFromName,
    formatRelative, formatClock, relativeUpdateLabel, syncAgeLabel,
    fallbackCopy, refreshText, refreshShort, flag, starSvg,
  };
})();
