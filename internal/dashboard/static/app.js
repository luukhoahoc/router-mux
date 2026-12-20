/* router-mux dashboard: a read-only view of /dashboard/data.
 * Nodes are built with createElement and textContent only. Provider and model names come from config and the ledger,
 * so they are never parsed as HTML. The pure helpers are exported for node --test; the DOM code runs only in a browser.
 */
(function () {
  "use strict";

  var NA = "chưa biết";
  var POLL_MS = 15000;
  var ATTENTION_PCT = 80;
  var CRITICAL_PCT = 95;
  var KEY = "router-mux.dashboard.token";
  var BAD_STATUSES = ["expired", "unauthorized", "error", "limited", "unavailable"];
  var DATE_HM = { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" };
  var TIME_HMS = { hour: "2-digit", minute: "2-digit", second: "2-digit" };

  var STATUS = {
    ok: { label: "Ổn", tone: "ok", hint: "" },
    limited: { label: "Chạm giới hạn", tone: "bad", hint: "Provider báo đã chạm giới hạn." },
    expired: {
      label: "Hết hạn",
      tone: "bad",
      hint: "Login đã hết hạn. Chạy lại client gốc để làm mới; router-mux không tự refresh token.",
    },
    unauthorized: { label: "Bị từ chối", tone: "bad", hint: "Provider từ chối login này. Đăng nhập lại ở client gốc." },
    error: { label: "Lỗi đọc", tone: "bad", hint: "Lần đọc này lỗi. Xem chi tiết kỹ thuật bên dưới." },
    unavailable: {
      label: "Không đọc được",
      tone: "warn",
      hint: "Không đọc được login hoặc endpoint quota. Xem chi tiết kỹ thuật bên dưới.",
    },
    no_quota_api: { label: "Không có API quota", tone: "muted", hint: "Provider này không có endpoint quota." },
  };

  function statusInfo(status) {
    return STATUS[status] || { label: status || NA, tone: "muted", hint: "" };
  }

  function isNull(v) {
    return v === null || v === undefined;
  }

  function orNA(v, fmt) {
    if (isNull(v) || v === "") return NA;
    return fmt ? fmt(v) : String(v);
  }

  function int(v) {
    return orNA(v, function (x) { return Number(x).toLocaleString("vi-VN"); });
  }

  function usd(v) {
    return orNA(v, function (x) { return "$" + Number(x).toFixed(4); });
  }

  function pct(v) {
    return orNA(v, function (x) {
      var n = Number(x);
      return (Number.isInteger(n) ? n : n.toFixed(1)) + "%";
    });
  }

  function barTone(v) {
    if (isNull(v) || Number.isNaN(Number(v))) return "muted";
    var n = Number(v);
    if (n >= CRITICAL_PCT) return "bad";
    if (n >= ATTENTION_PCT) return "warn";
    return "ok";
  }

  function duration(ms) {
    var m = Math.max(0, Math.round(ms / 60000));
    var d = Math.floor(m / 1440);
    var h = Math.floor((m % 1440) / 60);
    var min = m % 60;
    if (d > 0) return d + " ngày " + h + " giờ";
    if (h > 0) return h + " giờ " + min + " phút";
    return min + " phút";
  }

  function fmtMs(ms, opts) {
    return new Date(ms).toLocaleString("vi-VN", opts);
  }

  function stampOf(iso) {
    var t = Date.parse(iso);
    return iso && !Number.isNaN(t) ? fmtMs(t, DATE_HM) : NA;
  }

  function clockOf(iso) {
    var t = Date.parse(iso);
    return iso && !Number.isNaN(t) ? fmtMs(t, TIME_HMS) : NA;
  }

  function resetText(iso, nowMs) {
    var at = iso ? Date.parse(iso) : NaN;
    if (Number.isNaN(at)) return "chưa rõ lúc reset";
    if (at <= nowMs) return "đã tới lúc reset (" + stampOf(iso) + "), chờ lần đọc mới";
    return "reset sau " + duration(at - nowMs) + " (" + stampOf(iso) + ")";
  }

  function needsAttention(e) {
    if (BAD_STATUSES.indexOf(e.status) >= 0) return true;
    return (e.windows || []).some(function (w) { return Number(w.used_percent) >= ATTENTION_PCT; });
  }

  function summary(d) {
    var u = d.usage || {};
    var providers = (d.quota && d.quota.providers) || [];
    return {
      requests: u.requests || 0,
      withUsage: u.requests_with_usage || 0,
      tokensIn: u.input_tokens,
      tokensOut: u.output_tokens,
      cached: u.cached_tokens,
      cost: u.cost_usd,
      attention: providers.filter(needsAttention).length,
    };
  }

  // Rows written before usage_known existed lack every newer field, so each of them reads as unknown, not as "no".
  function legacy(r) {
    return isNull(r.usage_known);
  }

  function effortOf(r) {
    if (legacy(r)) return { text: NA, clamped: false };
    if (r.effort_clamped) return { text: r.effort_requested + " → " + r.effort_sent, clamped: true };
    if (r.effort_sent) {
      return { text: r.effort_sent + (r.effort_source ? " (" + r.effort_source + ")" : ""), clamped: false };
    }
    if (r.effort_requested) return { text: r.effort_requested + " (không gửi lên)", clamped: false };
    return { text: NA, clamped: false };
  }

  // Fast is shown as applied only when upstream echoed service_tier priority. A null flag is unknown, never "no".
  function fastOf(r) {
    if (legacy(r) || isNull(r.fast_requested)) return NA;
    if (!r.fast_requested) return "không yêu cầu";
    if (r.fast_confirmed === true) return "upstream xác nhận priority";
    if (r.fast_sent === true) return "đã gửi, upstream chưa xác nhận";
    if (r.fast_sent === false) return "yêu cầu, không gửi";
    return NA;
  }

  function usageOf(r) {
    if (legacy(r)) return NA;
    return r.usage_known ? "có" : "không có usage";
  }

  var api = {
    NA: NA, orNA: orNA, int: int, usd: usd, pct: pct, barTone: barTone, duration: duration,
    resetText: resetText, clockOf: clockOf, stampOf: stampOf, needsAttention: needsAttention, summary: summary,
    effortOf: effortOf, fastOf: fastOf, usageOf: usageOf, statusInfo: statusInfo,
  };

  if (typeof module !== "undefined" && module.exports) {
    module.exports = api;
  }
  if (typeof document === "undefined") {
    return;
  }

  // ---- DOM -------------------------------------------------------------------------------------------------------

  function h(tag, cls, kids) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    (kids || []).forEach(function (k) {
      if (k === null || k === undefined || k === false) return;
      n.appendChild(k instanceof Node ? k : document.createTextNode(String(k)));
    });
    return n;
  }

  function $(id) {
    return document.getElementById(id);
  }

  function put(id, nodes) {
    $(id).replaceChildren.apply($(id), nodes);
  }

  function emptyNote(text) {
    return h("p", "empty", [text]);
  }

  function kpi(label, value, sub, tone) {
    return h("div", "kpi" + (tone ? " tone-" + tone : ""), [
      h("p", "kpi-label", [label]),
      h("p", "kpi-value", [value]),
      h("p", "kpi-sub", [sub]),
    ]);
  }

  function renderKpis(d) {
    var s = summary(d);
    put("kpis", [
      kpi("Request, 24 giờ", int(s.requests), "có usage " + int(s.withUsage) + " / " + int(s.requests)),
      kpi("Token vào", int(s.tokensIn), "ra " + int(s.tokensOut) + " · cache đọc " + int(s.cached)),
      kpi("Chi phí ước tính", usd(s.cost), "chỉ tính request có usage và có giá"),
      s.attention
        ? kpi("Cần chú ý", String(s.attention), "hết hạn, lỗi, hoặc quota ≥ " + ATTENTION_PCT + "%", "bad")
        : kpi("Cần chú ý", "0", "không provider nào cần xử lý", "ok"),
    ]);
  }

  function bar(w) {
    var p = document.createElement("progress");
    var v = Math.min(100, Math.max(0, Number(w.used_percent) || 0));
    p.className = "bar tone-" + barTone(w.used_percent);
    p.max = 100;
    p.value = v;
    p.setAttribute("aria-label", w.name + ": đã dùng " + pct(w.used_percent));
    return p;
  }

  function quotaCard(e, nowMs) {
    var st = statusInfo(e.status);
    var kids = [
      h("header", "card-head", [
        h("div", "", [h("strong", "", [orNA(e.provider)]), h("span", "kind", [orNA(e.kind)])]),
        h("span", "badge tone-" + st.tone, [st.label]),
      ]),
    ];
    if (e.plan) kids.push(h("p", "plan", ["Gói " + e.plan]));
    if ((e.windows || []).length) {
      kids.push(h("ul", "wins", e.windows.map(function (w) {
        return h("li", "", [
          h("div", "win-head", [
            h("span", "win-name", [w.name]),
            h("span", "tone-" + barTone(w.used_percent), [pct(w.used_percent) + " đã dùng"]),
          ]),
          bar(w),
          h("p", "win-reset", [resetText(w.resets_at, nowMs)]),
        ]);
      })));
    } else if (st.hint) {
      kids.push(h("p", "hint", [st.hint]));
    }
    if (e.detail && e.status !== "ok") kids.push(h("p", "detail", ["Chi tiết kỹ thuật: " + e.detail]));
    var o = e.observed || {};
    kids.push(h("p", "obs", [
      "24 giờ: " + int(o.requests_24h) + " request, " + int(o.errors_24h) + " lỗi, " +
      int(o.limit_hits_24h) + " lần chạm giới hạn" +
      (o.last_limit_hit_at ? " (gần nhất " + clockOf(o.last_limit_hit_at) + ")" : ""),
    ]));
    kids.push(h("p", "fresh", ["Đọc lúc " + stampOf(e.read_at) + (e.freshness === "stale" ? " · số liệu cũ" : "")]));
    return h("article", "card", kids);
  }

  function renderQuota(d, nowMs) {
    var all = (d.quota && d.quota.providers) || [];
    if (!all.length) {
      put("quota", [emptyNote("Đang đọc quota lần đầu. Trang tự cập nhật sau vài giây.")]);
      put("quota-rest", []);
      return;
    }
    var withPlan = all.filter(function (e) { return e.status !== "no_quota_api"; });
    var noPlan = all.filter(function (e) { return e.status === "no_quota_api"; });
    withPlan.sort(function (a, b) {
      return Number(needsAttention(b)) - Number(needsAttention(a)) || String(a.provider).localeCompare(String(b.provider));
    });
    put("quota", withPlan.length
      ? withPlan.map(function (e) { return quotaCard(e, nowMs); })
      : [emptyNote("Không provider nào có API quota. Số liệu sử dụng nằm ở các mục bên dưới.")]);
    put("quota-rest", noPlan.length ? [
      h("p", "note", ["Không có API quota, chỉ có số liệu sử dụng từ ledger:"]),
      h("ul", "chips", noPlan.map(function (e) {
        return h("li", "chip", [orNA(e.provider) + " · " + int(e.observed && e.observed.requests_24h) + " request"]);
      })),
    ] : []);
  }

  function table(caption, heads, rows, numeric) {
    var thead = h("thead", "", [h("tr", "", heads.map(function (t, i) {
      var th = h("th", numeric.indexOf(i) >= 0 ? "num" : "", [t]);
      th.setAttribute("scope", "col");
      return th;
    }))]);
    var tbody = h("tbody", "", rows.map(function (cells) {
      return h("tr", "", cells.map(function (c, i) {
        return h("td", numeric.indexOf(i) >= 0 ? "num" : "", Array.isArray(c) ? c : [c]);
      }));
    }));
    return h("table", "", [h("caption", "sr-only", [caption]), thead, tbody]);
  }

  function renderModels(d) {
    var rows = d.models || [];
    if (!rows.length) {
      put("models", [emptyNote("Chưa có request nào trong 24 giờ qua. Gửi một request qua router-mux để thấy số liệu ở đây.")]);
      return;
    }
    put("models", [h("div", "table-wrap", [table(
      "Sử dụng theo provider và model trong 24 giờ qua",
      ["Provider", "Model (router)", "Model gửi đi", "Request", "Có usage", "Token vào", "Token ra", "Cache đọc", "Chi phí"],
      rows.map(function (m) {
        return [
          orNA(m.provider), orNA(m.model), orNA(m.upstream_model), int(m.requests), int(m.requests_with_usage),
          int(m.input_tokens), int(m.output_tokens), int(m.cached_tokens), usd(m.cost_usd),
        ];
      }),
      [3, 4, 5, 6, 7, 8]
    )])]);
  }

  function renderRouting(d) {
    var rows = d.routing || [];
    if (!rows.length) {
      put("routing", [emptyNote("Chưa có request nào trong 24 giờ qua.")]);
      return;
    }
    put("routing", [h("div", "table-wrap", [table(
      "Request gần đây, mới nhất trước",
      ["Lúc", "Provider và model", "Client · endpoint", "HTTP", "Effort", "Fast", "Usage"],
      rows.map(function (r) {
        var ef = effortOf(r);
        return [
          stampOf(r.time),
          [h("div", "", [orNA(r.provider)]), h("small", "", ["gửi: " + orNA(r.upstream_model)])],
          orNA(r.client) + " · " + orNA(r.endpoint),
          h("span", "code" + (Number(r.status) >= 400 ? " tone-bad" : ""), [orNA(r.status)]),
          [h("span", "", [ef.text]), ef.clamped ? h("span", "badge tone-warn", ["bị hạ"]) : null],
          fastOf(r),
          usageOf(r),
        ];
      }),
      [3]
    )])]);
  }

  function render(d, nowMs) {
    renderKpis(d);
    renderQuota(d, nowMs);
    renderModels(d);
    renderRouting(d);
  }

  var state = { token: "", okAt: 0, error: "", busy: false };
  var pollTimer = null;

  function showGate(msg) {
    $("gate").hidden = false;
    $("dash").hidden = true;
    $("refresh").hidden = true;
    $("forget").hidden = true;
    $("gate-msg").textContent = msg || "";
    $("sync").textContent = "";
    $("token").focus();
  }

  function showDash() {
    $("gate").hidden = true;
    $("dash").hidden = false;
    $("refresh").hidden = false;
    $("forget").hidden = false;
  }

  function syncText() {
    var last = state.okAt ? " · số liệu lúc " + clockOf(new Date(state.okAt).toISOString()) : "";
    if (state.error) return "Không cập nhật được: " + state.error + last;
    if (!state.okAt) return "Đang tải…";
    return "Cập nhật lúc " + clockOf(new Date(state.okAt).toISOString());
  }

  function forget() {
    state.token = "";
    state.okAt = 0;
    state.error = "";
    try {
      sessionStorage.removeItem(KEY);
    } catch (err) {
      // storage unavailable: nothing was stored
    }
  }

  function ensurePolling() {
    if (pollTimer !== null) return;
    pollTimer = setInterval(function () {
      if (!document.hidden) refresh();
    }, POLL_MS);
  }

  async function refresh() {
    if (!state.token) {
      showGate("");
      return;
    }
    if (state.busy) return;
    state.busy = true;
    try {
      var res = await fetch("/dashboard/data", {
        headers: { Authorization: "Bearer " + state.token },
        cache: "no-store",
      });
      if (res.status === 401) {
        forget();
        showGate("Token sai hoặc đã đổi. Nhập lại để xem dữ liệu.");
        return;
      }
      if (!res.ok) throw new Error("máy chủ trả " + res.status);
      var d = await res.json();
      state.okAt = Date.now();
      state.error = "";
      showDash();
      render(d, state.okAt);
    } catch (err) {
      state.error = err && err.message ? err.message : String(err);
      if (state.token) showDash();
    } finally {
      state.busy = false;
      $("sync").textContent = state.token ? syncText() : "";
    }
  }

  function onSubmit(ev) {
    ev.preventDefault();
    var input = $("token");
    var t = input.value.trim();
    input.value = "";
    if (!t) {
      $("gate-msg").textContent = "Nhập token trước.";
      return;
    }
    state.token = t;
    try {
      if ($("remember").checked) sessionStorage.setItem(KEY, t);
      else sessionStorage.removeItem(KEY);
    } catch (err) {
      // storage unavailable: the token stays in memory for this page only
    }
    $("gate-msg").textContent = "";
    ensurePolling();
    refresh();
  }

  function init() {
    if (location.protocol === "file:") {
      $("gate").hidden = true;
      $("dash").hidden = true;
      $("file-note").hidden = false;
      return;
    }
    $("auth").addEventListener("submit", onSubmit);
    $("refresh").addEventListener("click", function () { refresh(); });
    $("forget").addEventListener("click", function () {
      forget();
      showGate("Đã khóa. Nhập token để xem lại.");
    });
    document.addEventListener("visibilitychange", function () {
      if (!document.hidden && state.token) refresh();
    });
    try {
      state.token = sessionStorage.getItem(KEY) || "";
    } catch (err) {
      state.token = "";
    }
    $("remember").checked = Boolean(state.token);
    if (!state.token) {
      showGate("");
      return;
    }
    ensurePolling();
    refresh();
  }

  init();
})();
