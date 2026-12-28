(() => {
  "use strict";

  const token = document.querySelector('meta[name="taildesk-token"]')?.content || "";
  const $ = (id) => document.getElementById(id);
  const state = { status: null, devices: [], filter: "" };
  let busy = false;

  function escapeHtml(value) {
    return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
    }[ch]));
  }

  async function api(path, options = {}) {
    const res = await fetch(path, {
      ...options,
      headers: {
        Authorization: `Bearer ${token}`,
        "Content-Type": "application/json",
        ...(options.headers || {}),
      },
    });
    let data = null;
    try { data = await res.json(); } catch { /* ignore */ }
    const ok = res.ok && data?.ok !== false;
    let payload = data;
    if (payload && typeof payload === "object" && payload.ok !== false && Object.prototype.hasOwnProperty.call(payload, "data")) {
      payload = payload.data;
    }
    return { ok, status: res.status, data: payload };
  }

  function toast(message, isError = false) {
    const el = $("toast");
    el.textContent = message;
    el.className = `toast show${isError ? " error" : ""}`;
    clearTimeout(toast._timer);
    toast._timer = setTimeout(() => { el.className = "toast"; }, 4500);
  }

  function setPill(el, text, kind) {
    el.textContent = text;
    el.className = `pill ${kind}`;
  }

  function renderStatus(status) {
    if (!status) return;
    const ts = status.tailscale || {};
    const rd = status.rustdesk || {};
    const cfg = status.config || {};

    $("ts-state").textContent = ts.running ? (ts.logged_in ? "已运行 / 已登录" : "未登录") : "未运行";
    $("ts-count").textContent = `${ts.online ?? 0} / ${(ts.online ?? 0) + (ts.offline ?? 0)}`;
    $("ts-version").textContent = ts.version || "—";
    $("ts-self").textContent = ts.self ? `${ts.self}${ts.self_ip ? ` · ${ts.self_ip}` : ""}` : "—";

    $("rd-state").textContent = rd.installed ? "已安装" : "未安装";
    $("rd-version").textContent = rd.version || "未知";
    $("rd-password").textContent = cfg.password_set ? "已设置" : "未设置";

    $("auto-target").textContent = cfg.default_target || "未设置";
    $("auto-state").textContent = cfg.auto_connect ? "已开启" : "已关闭";
    $("auto-toggle").checked = !!cfg.auto_connect;
    $("default-target").value = cfg.default_target || "";

    if (!ts.running) {
      setPill($("conn-state"), "Tailscale 未运行", "pill pill-fail");
      $("hero-badge").textContent = "Tailscale 未连接";
    } else if (!cfg.password_set) {
      setPill($("conn-state"), "待设置 RustDesk 密码", "pill pill-warn");
      $("hero-badge").textContent = "需要设置密码";
    } else if ((ts.online ?? 0) === 0) {
      setPill($("conn-state"), "已就绪 / 无在线设备", "pill pill-warn");
      $("hero-badge").textContent = "无在线设备";
    } else {
      setPill($("conn-state"), "连接就绪", "pill pill-ok");
      $("hero-badge").textContent = "Tailscale 已连接";
    }
  }

  function renderDevices(devices) {
    const list = $("device-list");
    const select = $("default-target");
    const current = state.status?.config?.default_target || "";

    list.innerHTML = "";
    const options = ['<option value="">选择默认目标</option>'];
    for (const d of devices || []) {
      options.push(`<option value="${escapeHtml(d.ip)}">${escapeHtml(d.host_name)} · ${escapeHtml(d.ip)}</option>`);
    }
    select.innerHTML = options.join("");
    select.value = current && [...select.options].some((o) => o.value === current) ? current : "";

    const all = Array.isArray(devices) ? devices : [];
    const needle = state.filter.trim().toLowerCase();
    const visible = needle
      ? all.filter((d) => `${d.host_name} ${d.ip} ${d.os}`.toLowerCase().includes(needle))
      : all;

    if (all.length === 0) {
      list.innerHTML = '<div class="empty">未发现 Tailscale 设备。确认 Tailscale 已登录，并检查设备是否在线。</div>';
      return;
    }
    if (visible.length === 0) {
      list.innerHTML = '<div class="empty">没有匹配“' + escapeHtml(state.filter) + '”的设备。</div>';
      return;
    }

    for (const d of visible) {
      const card = document.createElement("div");
      card.className = "device" + (d.online ? "" : " offline");

      const head = document.createElement("div");
      head.className = "device-head";
      const nameWrap = document.createElement("div");
      const name = document.createElement("div");
      name.className = "device-name";
      name.textContent = d.host_name;
      const meta = document.createElement("div");
      meta.className = "device-meta";
      meta.textContent = `${d.ip} · ${d.os || "unknown"}`;
      nameWrap.append(name, meta);

      const pill = document.createElement("span");
      pill.className = "pill " + (d.online ? "pill-ok" : "pill-neutral");
      pill.textContent = d.online ? "在线" : "离线";

      head.append(nameWrap, pill);

      const tags = document.createElement("div");
      tags.className = "device-tags";
      const portTag = document.createElement("span");
      if (!d.online) {
        portTag.className = "tag";
        portTag.textContent = "离线";
      } else if (d.port_open) {
        portTag.className = "tag";
        portTag.textContent = "21118 可达";
      } else {
        portTag.className = "tag warn";
        portTag.textContent = "21118 不可达";
      }
      tags.append(portTag);

      const actions = document.createElement("div");
      actions.className = "device-actions";

      const connect = document.createElement("button");
      connect.type = "button";
      const canConnect = d.online && d.port_open;
      connect.className = "btn btn-primary btn-sm";
      connect.textContent = !state.status?.config?.password_set
        ? "设置密码后连接"
        : (canConnect ? "连接" : (d.online ? "端口不可达" : "离线"));
      connect.disabled = !canConnect && !!state.status?.config?.password_set;
      if (!state.status?.config?.password_set) connect.disabled = false;
      connect.addEventListener("click", () => {
        if (!state.status?.config?.password_set) {
          openPassword();
          return;
        }
        connect(d);
      });

      const setDefault = document.createElement("button");
      setDefault.type = "button";
      setDefault.className = "btn btn-ghost btn-sm";
      setDefault.textContent = current === d.ip ? "默认目标" : "设为默认";
      setDefault.addEventListener("click", () => setDefaultTarget(d.ip));

      actions.append(connect, setDefault);
      card.append(head, tags, actions);
      list.append(card);
    }
  }

  function renderDoctor(checks) {
    const box = $("doctor");
    box.innerHTML = "";
    if (!checks || checks.length === 0) {
      box.innerHTML = '<div class="empty">没有诊断结果。</div>';
      return;
    }
    for (const c of checks) {
      const row = document.createElement("div");
      row.className = `check ${c.status}`;
      const dot = document.createElement("span");
      dot.className = "dot";
      const main = document.createElement("div");
      main.className = "check-main";
      const name = document.createElement("div");
      name.className = "check-name";
      name.textContent = c.name;
      const msg = document.createElement("div");
      msg.className = "check-msg";
      msg.textContent = c.message;
      main.append(name, msg);
      row.append(dot, main);
      box.append(row);
    }
  }

  function renderUpdates(infos) {
    const box = $("updates");
    box.innerHTML = "";
    if (!infos || infos.length === 0) {
      box.innerHTML = '<div class="empty">暂无更新信息。</div>';
      return;
    }
    for (const u of infos) {
      const row = document.createElement("div");
      row.className = "update";
      const left = document.createElement("div");
      left.className = "update-left";
      const name = document.createElement("span");
      name.className = "update-name";
      name.textContent = u.name;
      const versions = document.createElement("span");
      versions.className = "update-versions";
      versions.textContent = `当前 ${u.current || "—"} / 最新 ${u.latest || "—"}`;
      left.append(name, versions);

      const right = document.createElement("div");
      right.className = "update-status";
      let text = "未知";
      let kind = "err";
      if (u.update) {
        text = "有新版本";
        kind = "new";
      } else if (u.latest) {
        text = "已是最新";
        kind = "ok";
      }
      if (u.message && /无法|失败|错误|连接 GitHub/.test(u.message)) {
        text = u.message;
        kind = "err";
      }
      right.textContent = text;
      if (u.url) {
        const a = document.createElement("a");
        a.href = u.url;
        a.target = "_blank";
        a.rel = "noopener noreferrer";
        a.textContent = " 发布页";
        right.append(a);
      }
      row.className = `update ${kind === "err" ? "warn" : ""}`;
      row.append(left, right);
      box.append(row);
    }
  }

  async function refreshAll() {
    if (busy) return;
    busy = true;
    try {
      const stRes = await api("/api/status");
      if (stRes.ok) {
        state.status = stRes.data;
        renderStatus(stRes.data);
      } else {
        toast(stRes.data?.error || "获取状态失败", true);
      }

      const devRes = await api("/api/devices");
      if (devRes.ok) {
        state.devices = Array.isArray(devRes.data) ? devRes.data : [];
        renderDevices(state.devices);
      } else {
        toast(devRes.data?.error || "获取设备失败", true);
      }
    } catch (err) {
      toast("无法连接本地 TailDesk 服务", true);
    } finally {
      busy = false;
    }
  }

  async function refreshDoctor() {
    const res = await api("/api/doctor");
    if (res.ok) renderDoctor(res.data);
    else toast(res.data?.error || "诊断失败", true);
  }

  function renderActivity(actions) {
    const box = $("activity");
    if (!box) return;
    box.innerHTML = "";
    if (!actions || actions.length === 0) {
      box.innerHTML = '<div class="empty">暂无活动。连接、保存密码或自动连接后会出现在这里。</div>';
      return;
    }
    for (const a of actions.slice().reverse()) {
      const row = document.createElement("div");
      row.className = "activity-item" + (a.ok ? "" : " error");
      const dot = document.createElement("span");
      dot.className = "dot";
      const main = document.createElement("div");
      main.className = "activity-main";
      const text = document.createElement("div");
      text.className = "activity-text";
      text.textContent = a.message || (a.ok ? "已完成" : "失败");
      const time = document.createElement("div");
      time.className = "activity-time";
      time.textContent = a.at ? new Date(a.at).toLocaleString("zh-CN") : "";
      main.append(text, time);
      row.append(dot, main);
      box.append(row);
    }
  }

  async function refreshActivity() {
    const res = await api("/api/activity");
    if (res.ok) renderActivity(res.data);
  }

  async function refreshUpdates(force = false) {
    const res = await api("/api/updates" + (force ? "?refresh=true" : ""));
    if (res.ok) renderUpdates(res.data);
    else toast(res.data?.error || "更新检查失败", true);
  }

  async function setDefaultTarget(ip) {
    const auto = $("auto-toggle").checked;
    const res = await api("/api/settings", {
      method: "POST",
      body: JSON.stringify({ default_target: ip, auto_connect: auto }),
    });
    if (res.ok) {
      toast("默认目标已更新");
      await refreshAll();
    } else {
      toast(res.data?.error || "保存失败", true);
    }
  }

  async function saveSettings(autoConnect) {
    const target = $("default-target").value;
    if (autoConnect && !target) {
      toast("请先选择默认目标", true);
      $("auto-toggle").checked = false;
      return;
    }
    const res = await api("/api/settings", {
      method: "POST",
      body: JSON.stringify({ default_target: target, auto_connect: autoConnect }),
    });
    if (res.ok) {
      toast(autoConnect ? "已开启自动连接" : "自动连接已关闭");
      await refreshAll();
    } else {
      toast(res.data?.error || "保存失败", true);
      $("auto-toggle").checked = false;
    }
  }

  async function connect(device) {
    if (!state.status?.config?.password_set) {
      openPassword();
      return;
    }
    if (!device.online) {
      toast("设备离线", true);
      return;
    }
    if (!device.port_open && !window.confirm(`${device.host_name} 的 21118 端口不可达。仍尝试连接？`)) {
      return;
    }
    toast(`正在连接 ${device.host_name}…`);
    const res = await api("/api/connect", {
      method: "POST",
      body: JSON.stringify({ target: device.ip }),
    });
    if (res.ok) {
      toast(res.data?.message || "已启动 RustDesk 连接");
    } else {
      toast(res.data?.error || "连接失败", true);
    }
    await refreshAll();
  }

  function openPassword() {
    $("password-modal").hidden = false;
    $("password-input").value = "";
    $("password-input").focus();
  }

  function closePassword() {
    $("password-modal").hidden = true;
  }

  function bind() {
    $("refresh-devices").addEventListener("click", refreshAll);
    $("refresh-doctor").addEventListener("click", refreshDoctor);
    $("refresh-updates").addEventListener("click", () => refreshUpdates(true));
    $("open-password").addEventListener("click", openPassword);
    $("device-filter").addEventListener("input", (event) => {
      state.filter = event.target.value;
      renderDevices(state.devices);
    });

    $("default-target").addEventListener("change", () => {
      const ip = $("default-target").value;
      if (ip) setDefaultTarget(ip);
    });

    $("auto-toggle").addEventListener("change", () => {
      saveSettings($("auto-toggle").checked);
    });

    $("password-form").addEventListener("submit", async (event) => {
      event.preventDefault();
      const password = $("password-input").value;
      if (!password) return;
      const res = await api("/api/password", { method: "POST", body: JSON.stringify({ password }) });
      if (res.ok) {
        toast("密码已保存");
        closePassword();
        await refreshAll();
      } else {
        toast(res.data?.error || "保存失败", true);
      }
    });

    $("password-clear").addEventListener("click", async () => {
      if (!window.confirm("确认清除 RustDesk 密码吗？自动连接将失败。")) return;
      const res = await api("/api/password", { method: "DELETE" });
      if (res.ok) {
        toast("密码已清除");
        closePassword();
        await refreshAll();
      } else {
        toast(res.data?.error || "清除失败", true);
      }
    });

    $("password-cancel").addEventListener("click", closePassword);
    $("password-modal").addEventListener("click", (event) => {
      if (event.target === $("password-modal")) closePassword();
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !$("password-modal").hidden) closePassword();
    });
  }

  async function init() {
    bind();
    await refreshAll();
    await refreshDoctor();
    await refreshActivity();
    await refreshUpdates(false);
    setInterval(() => { refreshAll(); refreshActivity(); }, 5000);
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden) refreshAll();
    });
  }

  init();
})();