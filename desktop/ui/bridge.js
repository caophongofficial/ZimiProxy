/* Cầu nối giữa giao diện và Rust (Tauri 2). */
(function () {
  "use strict";
  const tauri = window.__TAURI__;
  const hasTauri = !!(tauri && tauri.core && typeof tauri.core.invoke === "function");

  function invoke(cmd, args) {
    if (hasTauri) return tauri.core.invoke(cmd, args || {});
    if (typeof window.__ZIMI_TEST_BRIDGE__ === "function") {
      return Promise.resolve(window.__ZIMI_TEST_BRIDGE__(cmd, args || {}));
    }
    return Promise.reject(new Error("Ứng dụng chỉ chạy trong ZimiProxy Manager."));
  }

  window.ZIMI_BRIDGE = {
    inTauri: hasTauri,
    invoke: invoke,
    uiReady: () => invoke("ui_ready"),
    winMinimize: () => invoke("win_minimize"),
    winToggleMaximize: () => invoke("win_toggle_maximize"),
    winIsMaximized: () => invoke("win_is_maximized"),
    winStartDrag: () => invoke("win_start_drag"),
    winClose: () => invoke("quit_app"),
    getAppInfo: () => invoke("get_app_info"),
    copyText: (text) => invoke("copy_text", { text: text }),
    loadSettings: () => invoke("load_settings"),
    saveSettings: (settings) => invoke("save_settings", { settings: settings }),
    login: (server, password, remember, acceptSelfSigned) =>
      invoke("login", { server, password, remember, acceptSelfSigned }),
    restoreSession: () => invoke("restore_session"),
    logout: () => invoke("logout"),
    fetchState: () => invoke("fetch_state"),
    fetchActivity: () => invoke("fetch_activity"),
    changeSlots: (items) => invoke("change_slots", { items: items }),
    refreshCatalog: (full) => invoke("refresh_catalog", { full: full !== false }),
    probeSlots: (names) => invoke("probe_slots", { names: names }),
    changePassword: (current, newPassword) =>
      invoke("change_password", { current, newPassword }),
    testServer: (server, acceptSelfSigned) =>
      invoke("test_server", { server, acceptSelfSigned }),
  };
})();
