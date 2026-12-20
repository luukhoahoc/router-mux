"use strict";

const NA = "chưa biết";
const REFRESH_MS = 15000;
const QUOTA_STATE = { fresh: "mới", stale: "cũ, đang làm mới", none: "chưa có snapshot, đang lấy" };
const FRESHNESS = { fresh: "mới", stale: "cũ" };

const $ = (id) => document.getElementById(id);

// el builds nodes with textContent only. Provider and model names come from config and the ledger, so they are never
// parsed as HTML.
function el(tag, text, cls) {
  const n = document.createElement(tag);
  if (text !== undefined && text !== null && text !== "") n.textContent = String(text);
  if (cls) n.className = cls;
  return n;
}

function orNA(v, fmt) {
  if (v === null || v === undefined || v === "") return NA;
  return fmt ? fmt(v) : String(v);
}
const usd = (v) => orNA(v, (x) => "$" + Number(x).toFixed(4));
const count = (v) => orNA(v, (x) => Number(x).toLocaleString("vi-VN"));
const yesNo = (v) => orNA(v, (x) => (x ? "có" : "không"));
const when = (v) => orNA(v, (x) => new Date(x).toLocaleString("vi-VN"));

function table(headers, rows) {
  const t = el("table");
  const head = el("tr");
  headers.forEach((h) => head.appendChild(el("th", h)));
  t.appendChild(el("thead")).appendChild(head);
  const body = t.appendChild(el("tbody"));
  rows.forEach((cells) => {
    const tr = body.appendChild(el("tr"));
    cells.forEach((c) => tr.appendChild(el("td", c)));
  });
  return t;
}

function renderUsage(d) {
  const u = d.usage;
  const status = Object.entries(u.cost_status || {}).map(([k, v]) => `${k} ${v}`).join(" · ");
  $("usage").replaceChildren(
    el("p", `Request ${count(u.requests)}, có usage ${count(u.requests_with_usage)}/${count(u.requests)}. Token vào ${count(u.input_tokens)}, ra ${count(u.output_tokens)}, cache đọc ${count(u.cached_tokens)}.`),
    el("p", `Chi phí ước tính ${usd(u.cost_usd)}, chỉ cộng các request có usage và giá. Giá lấy từ [pricing] trong config trước, không có thì dùng bảng dự phòng kèm ngày kiểm tra.`),
    el("p", `Trạng thái chi phí: ${status || NA}`),
  );
  $("models").replaceChildren(table(
    ["Provider", "Model (router)", "Model gửi đi", "Request", "Có usage", "Token vào", "Token ra", "Cache đọc", "Chi phí"],
    d.models.map((m) => [
      orNA(m.provider), orNA(m.model), orNA(m.upstream_model), count(m.requests), count(m.requests_with_usage),
      count(m.input_tokens), count(m.output_tokens), count(m.cached_tokens), usd(m.cost_usd),
    ]),
  ));
}

function renderQuota(d) {
  const q = d.quota || {};
  const rows = (q.providers || []).map((e) => [
    orNA(e.provider), orNA(e.kind), orNA(e.status), orNA(e.plan),
    (e.windows || []).map((w) => `${w.name} ${w.used_percent}% (reset ${orNA(w.resets_at)})`).join("; ") || NA,
    when(e.read_at), orNA(e.freshness, (x) => FRESHNESS[x] || x), orNA(e.detail),
  ]);
  $("quota").replaceChildren(
    el("p", `Snapshot: ${QUOTA_STATE[q.state] || NA}${q.fetched_at ? ", lấy lúc " + when(q.fetched_at) : ""}. Nguồn là login sẵn có, không refresh token.`),
    table(["Provider", "Loại", "Trạng thái", "Gói", "Cửa sổ", "Đọc lúc", "Độ mới", "Ghi chú"], rows),
  );
}

function renderRouting(d) {
  const rows = d.routing.map((r) => [
    when(r.time), orNA(r.provider), orNA(r.model), orNA(r.upstream_model), orNA(r.client), orNA(r.endpoint),
    orNA(r.status),
    `${orNA(r.effort_requested)} -> gửi ${orNA(r.effort_sent)}${r.effort_clamped ? " (bị clamp)" : ""}`,
    `yêu cầu ${yesNo(r.fast_requested)}, gửi ${yesNo(r.fast_sent)}, upstream echo priority ${yesNo(r.fast_confirmed)}`,
    orNA(r.service_tier), yesNo(r.usage_known),
  ]);
  $("routing").replaceChildren(table(
    ["Lúc", "Provider", "Model (router)", "Model gửi đi", "Client", "Endpoint", "Status", "Effort", "Fast", "Service tier", "Có usage"],
    rows,
  ));
}

function setStatus(msg) {
  $("status").textContent = msg;
}

async function load() {
  if (location.protocol === "file:") {
    setStatus("mở qua http://127.0.0.1:<port>/dashboard (port trong [server]), không mở file trực tiếp");
    return;
  }
  const token = $("token").value.trim();
  const headers = token ? { Authorization: "Bearer " + token } : {};
  setStatus("đang tải...");
  try {
    const res = await fetch("/dashboard/data", { headers, cache: "no-store" });
    if (res.status === 401) {
      setStatus("token sai hoặc thiếu");
      return;
    }
    if (!res.ok) {
      setStatus("lỗi " + res.status);
      return;
    }
    const d = await res.json();
    renderUsage(d);
    renderQuota(d);
    renderRouting(d);
    setStatus("cập nhật " + new Date().toLocaleTimeString("vi-VN"));
  } catch (err) {
    setStatus("không kết nối được: " + err.message);
  }
}

$("auth").addEventListener("submit", (e) => {
  e.preventDefault();
  load();
});
load();
setInterval(load, REFRESH_MS);
