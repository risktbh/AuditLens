const $ = (s) => document.querySelector(s);
const icon = (name) =>
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
  icons[name]
    .map(
      ([tag, a]) =>
        "<" +
        tag +
        " " +
        Object.entries(a)
          .map(([k, v]) => k + '="' + v + '"')
          .join(" ") +
        "/>",
    )
    .join("") +
  "</svg>";
document
  .querySelectorAll("[data-i]")
  .forEach((el) => (el.outerHTML = icon(el.dataset.i)));
const labels = [
  "Duplicate invoice",
  "Split purchase",
  "Price anomaly",
  "Weekend transaction",
  "Round amount",
];
const colors = ["#5976e5", "#8b65d3", "#009e88", "#ed9940", "#d76587"];
const advice = [
  "Compare invoice copies and payment references before approving another payment.",
  "Check whether these orders share a purchase request or require combined approval.",
  "Compare specifications, units, quotes and contract prices.",
  "Confirm the work schedule and approval timestamp.",
  "Reconcile the order value with itemized supporting documents.",
];
labels.forEach((x) => $("#rule").add(new Option(x, x)));
let rows = [],
  flags = [],
  file = null,
  page = 0,
  config = {
    Tolerance: 0,
    Limit: 50000000,
    Days: 7,
    Deviation: 30,
    Weekend: true,
  },
  busy = false;
const esc = (s) =>
  String(s)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
const num = (n) => n.toLocaleString("en-US");
const rp = (n) => "Rp " + n.toLocaleString("id-ID");
const short = (n) =>
  new Intl.NumberFormat("en", {
    notation: "compact",
    maximumFractionDigits: 2,
  }).format(n);
const total = (a) => a.reduce((v, r) => v + r.Amount, 0);
const date = (d) =>
  new Date(d + "T00:00:00Z").toLocaleDateString("en-GB", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
const modal = $("#modal");
function open(body) {
  $("#content").innerHTML = body + '<p id="error" role="alert"></p>';
  modal.showModal();
}
$("#close").onclick = () => modal.close();
async function run(f, c, report = false) {
  if (busy) return;
  busy = true;
  const form = new FormData();
  if (f) form.append("file", f);
  else form.append("demo", "true");
  form.append("config", JSON.stringify(c));
  form.append("tolerance", c.Tolerance || 0);
  const status = $("#status");
  status.hidden = false;
  status.textContent = report ? "Preparing report…" : "Scanning transactions…";
  try {
    const res = await fetch("/api/" + (report ? "report" : "scan?controls=1"), {
      method: "POST",
      body: form,
    });
    if (!res.ok) throw Error(await res.text());
    if (report) {
      const a = document.createElement("a");
      a.href = URL.createObjectURL(await res.blob());
      a.download = "AuditLens-findings.xlsx";
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 5000);
    } else {
      const result = await res.json();
      const keep = c !== config ? current : -1;
      rows = result.rows;
      modules = result.modules;
      file = f;
      config = c;
      const rank = { High: 0, Medium: 1, Low: 2 };
      flags = rows
        .filter((r) => r.Risk)
        .reverse()
        .sort((a, b) => rank[a.Risk] - rank[b.Risk]);
      modal.close();
      summary();
      if (keep >= 0) showModule(keep);
      else view(false);
    }
    status.hidden = true;
  } catch (e) {
    if (modal.open) {
      $("#error").textContent = e.message;
      status.hidden = true;
    } else status.textContent = e.message;
  } finally {
    busy = false;
  }
}
$("#report").onclick = () => run(file, config, true);
$("#upload").onclick = () => {
  open(
    '<h2>New scan</h2><p>Use one row per PO on the first sheet. Include Receipts, Invoices, Vendors and Events for the four additional controls. Missing sheets disable their checks. Enter whole rupiah amounts and Excel dates or YYYY-MM-DD.</p><a href="/sample.xlsx" download>Download sample workbook</a><label id="drop" tabindex="0">' +
      icon("CloudUpload") +
      'Drop Excel here or browse<input hidden type="file" accept=".xlsx"><small>.xlsx · up to 9 MB · 10,000 rows</small></label><p>Scanning replaces the current results. Refreshing restores demo data.</p><button class="primary" id="demo">Try demo data</button>',
  );
  const drop = $("#drop"),
    input = $("#drop input");
  function choose(f) {
    if (!f) return;
    if (!/\.xlsx$/i.test(f.name) || f.size > 9 * 1024 ** 2) {
      $("#error").textContent = "Choose a .xlsx file up to 9 MB.";
      return;
    }
    run(f, config);
  }
  drop.ondragover = (e) => e.preventDefault();
  drop.ondrop = (e) => {
    e.preventDefault();
    choose(e.dataTransfer.files[0]);
  };
  input.onchange = () => choose(input.files[0]);
  drop.onkeydown = (e) => {
    if (e.key === "Enter") input.click();
  };
  $("#demo").onclick = () => run(null, config);
};
$("#rules").onclick = () => {
  open(
    "<h2>Detection rules</h2><form><p>Split purchases group orders below the limit from the same vendor within a rolling window.</p>" +
      [
        ["Tolerance", "Three-way unit price tolerance (%)", 0, 100],
        ["Limit", "Approval limit (IDR)", 1, 900000000000],
        ["Days", "Window (calendar days)", 1, 365],
        ["Deviation", "Price above material median (%)", 0, 1000],
      ]
        .map(
          ([k, l, min, max]) =>
            "<label>" +
            l +
            '<input required type="number" name="' +
            k +
            '" min="' +
            min +
            '" max="' +
            max +
            '" value="' +
            config[k] +
            '"></label>',
        )
        .join("") +
      '<label><input name="Weekend" type="checkbox" ' +
      (config.Weekend ? "checked" : "") +
      '> Flag Saturday and Sunday orders</label><p>Prices need at least three observations. Duplicate invoices per vendor and multiples of Rp 10 million are always checked.</p><button class="primary">Apply & rescan</button></form>',
  );
  $("form").onsubmit = (e) => {
    e.preventDefault();
    const v = e.target.elements;
    run(file, {
      Tolerance: +v.Tolerance.value,
      Limit: +v.Limit.value,
      Days: +v.Days.value,
      Deviation: +v.Deviation.value,
      Weekend: v.Weekend.checked,
    });
  };
};
function summary() {
  $("#source").textContent = file ? file.name : "Demo dataset";
  $("#dates").innerHTML =
    icon("CalendarDays") + date(rows[0].Date) + " – " + date(rows.at(-1).Date);
  const spend = total(rows),
    amount = total(flags),
    high = flags.filter((r) => r.Risk === "High");
  $("#metrics").innerHTML = [
    [
      "Files",
      "Orders scanned",
      num(rows.length),
      new Set(rows.map((r) => r.Vendor)).size + " vendors",
      "#eaf0ff",
      "#446cda",
    ],
    [
      "Wallet",
      "Total spend",
      "Rp " + short(spend),
      "Across all orders",
      "#dcf7ef",
      "#008673",
      spend,
    ],
    [
      "Flag",
      "Flagged orders",
      num(flags.length),
      ((100 * flags.length) / rows.length).toFixed(1) + "% of orders",
      "#fff3dc",
      "#cf7908",
    ],
    [
      "CircleAlert",
      "High risk",
      num(high.length),
      "Rp " + short(total(high)) + " under review",
      "#ffe8ea",
      "#db4052",
      total(high),
    ],
  ]
    .map(
      ([i, l, v, s, bg, fg, t]) =>
        '<article class="metric" style="--bg:' +
        bg +
        ";--fg:" +
        fg +
        '" title="' +
        (t ? rp(t) : "") +
        '"><div class="flex">' +
        icon(i) +
        l +
        "</div><h3>" +
        v +
        "</h3><small>" +
        s +
        "</small></article>",
    )
    .join("");
  const counts = labels
    .map((l, i) => ({
      i,
      l,
      n: flags.filter((r) => r.Flags.some((f) => f.Rule === l)).length,
    }))
    .sort((a, b) => b.n - a.n);
  $("#hits").textContent = counts.reduce((a, x) => a + x.n, 0) + " flags";
  $("#bars").innerHTML = counts
    .map(
      ({ l, n, i }) =>
        '<button data-rule="' +
        l +
        '">' +
        l +
        "<em>" +
        n +
        '</em><span><b style="width:' +
        (100 * n) / (counts[0].n || 1) +
        "%;background:" +
        colors[i] +
        '"></b></span></button>',
    )
    .join("");
  $("#bars")
    .querySelectorAll("button")
    .forEach((b) => (b.onclick = () => view(true, b.dataset.rule)));
  $("#interval").value = "Weekly";
}
function view(full, rule = "") {
  backToOrders();
  $("#overview").hidden = full;
  $("#home").classList.toggle("active", !full);
  $("#find").classList.toggle("active", full);
  $("#heading").textContent = full ? "Audit findings" : "Procurement overview";
  $("#search").value = $("#level").value = "";
  $("#rule").value = rule;
  table();
  chart();
  window.scrollTo(0, 0);
}
$("#home").onclick = () => view(false);
$("#find").onclick = () => view(true);
function chart() {
  const el = $("#plot"),
    w = el.clientWidth;
  if (!w || !rows.length) return;
  const mode = $("#interval").value,
    g = new Map();
  for (const r of rows) {
    const d = new Date(r.Date);
    if (mode === "Weekly")
      d.setUTCDate(d.getUTCDate() - ((d.getUTCDay() + 6) % 7));
    const k =
      mode === "Monthly"
        ? r.Date.slice(0, 7) + "-01"
        : d.toISOString().slice(0, 10);
    if (!g.has(k)) g.set(k, [k, 0, 0]);
    const a = g.get(k);
    a[1] += r.Amount;
    if (r.Risk) a[2] += r.Amount;
  }
  const data = [...g.values()],
    n = data.length,
    top = Math.max(...data.map((a) => a[1])),
    step = 10 ** Math.floor(Math.log10(top / 4)),
    max = Math.ceil(top / 4 / step) * step * 4;
  const x = (i) => (n === 1 ? w / 2 : 52 + (i * (w - 64)) / (n - 1)),
    y = (v) => 160 - (148 * v) / max;
  let svg =
    '<defs><linearGradient id="fill" x2="0" y2="1"><stop stop-color="#00b493" stop-opacity=".21"/><stop offset="1" stop-color="#00b493" stop-opacity=".01"/></linearGradient></defs>';
  for (let i = 0; i <= 4; i++) {
    const v = (max * i) / 4;
    svg +=
      '<path stroke="#dce4ea" stroke-dasharray="4 4" d="M52 ' +
      y(v) +
      " H" +
      (w - 10) +
      '"/><text x="0" y="' +
      (y(v) + 4) +
      '">' +
      short(v) +
      "</text>";
  }
  for (let j = 1; j <= 2; j++) {
    const line = data.map((a, i) => x(i) + "," + y(a[j])).join(" "),
      color = j === 1 ? "#009579" : "#ff964f";
    if (j === 1)
      svg +=
        '<polygon points="' +
        x(0) +
        ",160 " +
        line +
        " " +
        x(n - 1) +
        ',160" fill="url(#fill)"/>';
    svg +=
      '<polyline points="' +
      line +
      '" fill="none" stroke="' +
      color +
      '" stroke-width="2.5" stroke-linejoin="round"/>';
    if (n < 12)
      svg += data
        .map(
          (a, i) =>
            '<circle cx="' +
            x(i) +
            '" cy="' +
            y(a[j]) +
            '" r="3" fill="' +
            color +
            '"/>',
        )
        .join("");
  }
  const ticks = Math.min(n, Math.max(2, Math.floor((w - 52) / 78)));
  for (let i = 0; i < ticks; i++) {
    let j = Math.round((i * (n - 1)) / (ticks - 1 || 1));
    svg +=
      '<text x="' +
      x(j) +
      '" y="183" text-anchor="' +
      (i === ticks - 1 ? "end" : "middle") +
      '">' +
      (mode === "Monthly"
        ? date(data[j][0]).slice(3)
        : date(data[j][0]).slice(0, 6)) +
      "</text>";
  }
  el.innerHTML =
    '<svg role="img" aria-label="Spend in rupiah for periods with orders">' +
    svg +
    '</svg><div id="tip" hidden></div>';
  el.onpointermove = (e) => {
    const px = e.clientX - el.getBoundingClientRect().left,
      i = Math.max(
        0,
        Math.min(n - 1, Math.round(((px - 52) / (w - 64)) * (n - 1))),
      ),
      a = data[i],
      t = $("#tip");
    t.hidden = false;
    t.style.left = Math.max(0, Math.min(w - 190, px + 8)) + "px";
    t.innerHTML =
      (mode === "Weekly" ? "Week of " : "") +
      date(a[0]) +
      "<br>Total " +
      rp(a[1]) +
      "<br>Flagged " +
      rp(a[2]);
  };
  el.onpointerleave = () => ($("#tip").hidden = true);
}
window.onresize = chart;
$("#interval").onchange = chart;
const badge = (r) => '<span class="badge ' + r.Risk + '">' + r.Risk + "</span>";
function table(p = 0) {
  const q = $("#search").value.trim().toLowerCase(),
    risk = $("#level").value,
    rule = $("#rule").value;
  const list = flags.filter(
    (r) =>
      (!risk || r.Risk === risk) &&
      (!rule || r.Flags.some((f) => f.Rule === rule)) &&
      [r.Vendor, r.PO, r.Invoice, r.Material]
        .join(" ")
        .toLowerCase()
        .includes(q),
  );
  page = p;
  const start = p * 10;
  $("#count").textContent = list.length;
  $("tbody").innerHTML =
    list
      .slice(start, start + 10)
      .map((r, i) => {
        const l = rule || r.Flags[0].Rule;
        return (
          '<tr data-id="' +
          i +
          '" tabindex="0"><td>' +
          esc(r.PO) +
          "</td><td>" +
          date(r.Date) +
          "</td><td>" +
          esc(r.Vendor) +
          '</td><td><b style="background:' +
          colors[labels.indexOf(l)] +
          '"></b>' +
          l +
          (r.Flags.length > 1 ? " +" + (r.Flags.length - 1) : "") +
          "</td><td>" +
          badge(r) +
          "</td><td>" +
          num(r.Amount) +
          "</td><td>" +
          icon("ChevronRight") +
          "</td></tr>"
        );
      })
      .join("") ||
    '<tr><td colspan="7">No findings match this selection.</td></tr>';
  document.querySelectorAll("tr[data-id]").forEach((tr) => {
    tr.onclick = () => {
      const r = list[start + Number(tr.dataset.id)];
      open(
        "<h2>" +
          esc(r.PO) +
          " " +
          badge(r) +
          "</h2><p>" +
          esc(r.Vendor) +
          " · " +
          date(r.Date) +
          "<br>" +
          esc(r.Invoice) +
          " · " +
          esc(r.Material) +
          "</p><h3>" +
          num(r.Qty) +
          " × " +
          rp(r.Price) +
          " = " +
          rp(r.Amount) +
          "</h3>" +
          r.Flags.map(
            (f) =>
              '<article><strong style="font-size:15px;letter-spacing:0">' +
              f.Rule +
              "</strong><p>" +
              esc(f.Reason) +
              "</p>" +
              advice[labels.indexOf(f.Rule)] +
              "</article>",
          ).join(""),
      );
    };
    tr.onkeydown = (e) => {
      if (e.key === "Enter") tr.click();
    };
  });
  $("#prev").disabled = !page;
  $("#next").disabled = start + 10 >= list.length;
  $("#page").textContent =
    (list.length ? start + 1 : 0) +
    "–" +
    Math.min(start + 10, list.length) +
    " of " +
    list.length +
    " flagged orders";
}
$("#prev").onclick = () => table(page - 1);
$("#next").onclick = () => table(page + 1);
for (const id of ["#search", "#level", "#rule"]) $(id).oninput = () => table();
run(null, config);
