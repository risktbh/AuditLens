let modules = [],
  current = -1;
const moduleLabels = [
  "Three-way matching",
  "Segregation of duties",
  "Vendor risk",
  "Process mining",
  "Benford's Law",
  "Machine learning",
];
const guidance = [
  "Compare billed quantities against the PO and cumulative receipts. Exposure includes unsupported units and price overages above tolerance.",
  "Review users who created and approved a PO, received and entered an invoice, or released payment after creating the PO or entering the invoice.",
  "Compare normalized bank and account pairs, plus tax IDs. Verify shared details with the vendor master team before drawing conclusions.",
  "Follow each PO from creation to payment. Transitions count consecutive events in timestamp order. Repeated steps and missing approvals warrant review.",
  "",
  "Sorted by descending score. Inputs are order amount, quantity, unit price, price relative to the material median and vendor order count. The comparison shown is context, not a causal explanation.",
];
const verify = [
  "Check delivery notes, invoice quantities and agreed prices before authorizing payment.",
  "Verify user identities, delegated authority and any independent review.",
  "Confirm legal ownership and approved bank details independently. Shared identifiers may be legitimate.",
  "Compare timestamps against the approved workflow and verify missing steps in the source system.",
  "",
  "Review the order, unit price, quantity, material comparison and vendor frequency. Validate unusual patterns with supporting records.",
];
function tabs() {
  $("#controlTabs").innerHTML = moduleLabels
    .map(
      (label, i) =>
        '<button class="' +
        (current === i ? "chosen" : "") +
        '" data-mod="' +
        i +
        '">' +
        icon(
          [
            "Files",
            "ShieldCheck",
            "Layers",
            "Activity",
            "ChartColumn",
            "ScanLine",
          ][i],
        ) +
        label +
        "</button>",
    )
    .join("");
  document
    .querySelectorAll("[data-mod]")
    .forEach((b) => (b.onclick = () => showModule(+b.dataset.mod)));
}
function backToOrders() {
  current = -1;
  $("#controls").hidden = true;
  $(".table").hidden = false;
  tabs();
}
function flowChart(m) {
  if (!m.Edges) return "";
  const steps = [
    "Create PO",
    "Approve PO",
    "Receive goods",
    "Enter invoice",
    "Release payment",
  ];
  const main = steps
    .map((step, i) => {
      const edge = m.Edges.find((e) => e[0] === step && e[1] === steps[i + 1]);
      return (
        "<div>" +
        step +
        "</div>" +
        (i === 4
          ? ""
          : "<span>" +
            (edge ? num(+edge[2]) : "0") +
            " →<small>" +
            (edge ? edge[3] + " h" : "—") +
            "</small></span>")
      );
    })
    .join("");
  const other = m.Edges.filter(
    ([a, b]) => steps.indexOf(b) !== steps.indexOf(a) + 1,
  );
  return (
    '<article class="process"><h2>Direct transitions</h2><p>Expected route · observed frequency and mean time between steps</p><div class="flow">' +
    main +
    "</div><details><summary>Other observed transitions (" +
    other.length +
    ")</summary>" +
    other
      .map(
        ([a, b, n, h]) =>
          "<p>" +
          esc(a) +
          " → " +
          esc(b) +
          " · " +
          num(+n) +
          " events · " +
          h +
          " h average</p>",
      )
      .join("") +
    "</details></article>"
  );
}
function showModule(i) {
  if (!modules[i]) return;
  current = i;
  tabs();
  $("#home").classList.remove("active");
  $("#find").classList.remove("active");
  $("#heading").textContent = moduleLabels[i];
  $("#overview").hidden = true;
  $(".table").hidden = true;
  $("#controls").hidden = false;
  const m = modules[i],
    checks = m.Checks || [],
    high = checks.filter((c) => c.Status === "High").length;
  const stats = [
    [i === 2 ? "Vendors" : "Orders", num(checks.length)],
    ["High priority", num(high)],
    ["Review", num(checks.filter((c) => c.Status === "Review").length)],
    ["Incomplete", num(checks.filter((c) => c.Status === "Incomplete").length)],
  ];
  if (i === 4 && !m.Missing) return renderBenford(m);
  if (i === 5 && checks.length)
    stats[3] = [
      "Typical",
      num(checks.filter((c) => c.Status === "Typical").length),
    ];
  if (i === 0)
    stats.push([
      "Potential exposure",
      rp(checks.reduce((s, c) => s + (+c.Values[3] || 0), 0)),
    ]);
  if (m.Missing) {
    $("#controls").innerHTML =
      "<article><h2>More data required</h2><p>" +
      esc(m.Missing) +
      '</p><a href="/sample.xlsx" download>Download sample workbook</a></article>';
    return;
  }
  $("#controls").innerHTML =
    '<section class="ctrlStats">' +
    stats
      .map(([k, v]) => "<article>" + k + "<h3>" + v + "</h3></article>")
      .join("") +
    "</section>" +
    (i === 5 ? forestChart(m) : flowChart(m)) +
    '<article class="results"><div class="flex filters"><h2>' +
    (i === 2 ? "Vendor checks" : "Order checks") +
    '</h2><label class="search">' +
    icon("Search") +
    '<input type="search" id="cq" placeholder="Search all evidence…" aria-label="Search control results"></label><select id="cs" aria-label="Status"><option value="">All statuses</option><option>High</option><option>Review</option><option>Incomplete</option><option>Clear</option></select></div><p>' +
    guidance[i] +
    (i === 0 ? " Price tolerance " + (config.Tolerance || 0) + "%." : "") +
    '</p><div class="scroll"><table><thead><tr>' +
    [...(i === 2 ? [] : ["PO"]), "Vendor", ...m.Columns, "Status", "Result", ""]
      .map((x) => "<th>" + x + "</th>")
      .join("") +
    '</tr></thead><tbody></tbody></table></div><div class="flex foot"><span></span><button id="cp" aria-label="Previous page">' +
    icon("ChevronLeft") +
    '</button><button id="cn" aria-label="Next page">' +
    icon("ChevronRight") +
    "</button></div></article>";
  if (i === 5) {
    $("#cs").options.length = 3;
    $("#cs").add(new Option("Typical", "Typical"));
  }
  const val = (v) => (/^\d+$/.test(v) ? num(+v) : esc(v));
  function draw(p = 0) {
    const q = $("#cq").value.toLowerCase().trim(),
      status = $("#cs").value;
    const matches = checks.filter(
      (c) =>
        (!status || c.Status === status) &&
        (!q ||
          [c.ID, c.Subject, c.Reason, ...(c.Detail || [])]
            .join(" ")
            .toLowerCase()
            .includes(q)),
    );
    const start = p * 10,
      list = matches.slice(start, start + 10);
    $(".results tbody").innerHTML =
      list
        .map(
          (c, j) =>
            '<tr tabindex="0" data-id="' +
            j +
            '">' +
            (i === 2 ? "" : "<td>" + esc(c.ID) + "</td>") +
            "<td>" +
            esc(c.Subject) +
            "</td>" +
            c.Values.map((v) => "<td>" + val(v) + "</td>").join("") +
            '<td><span class="badge ' +
            c.Status +
            '">' +
            c.Status +
            '</span></td><td class="reason">' +
            esc(c.Reason) +
            "</td><td>" +
            icon("ChevronRight") +
            "</td></tr>",
        )
        .join("") || '<tr><td colspan="10">No matching records</td></tr>';
    document.querySelectorAll(".results tr[data-id]").forEach((tr) => {
      const c = list[+tr.dataset.id];
      tr.onclick = () =>
        open(
          "<h2>" +
            esc(i === 2 ? c.Subject : c.ID) +
            "</h2><p>" +
            esc(c.Subject) +
            " · " +
            esc(c.Status) +
            "</p><h3>" +
            esc(c.Reason) +
            "</h3><article>" +
            m.Columns.map(
              (k, j) => "<p>" + k + " · " + val(c.Values[j]) + "</p>",
            ).join("") +
            "</article>" +
            (c.Detail || []).map((x) => "<p>" + esc(x) + "</p>").join("") +
            "<hr><p>" +
            verify[i] +
            "</p>",
        );
      tr.onkeydown = (e) => {
        if (e.key === "Enter") tr.click();
      };
    });
    $(".results .foot span").textContent =
      (list.length ? start + 1 : 0) +
      "–" +
      (start + list.length) +
      " of " +
      matches.length;
    $("#cp").disabled = !p;
    $("#cn").disabled = start + 10 >= matches.length;
    $("#cp").onclick = () => draw(p - 1);
    $("#cn").onclick = () => draw(p + 1);
  }
  $("#cq").oninput = $("#cs").onchange = () => draw();
  draw();
  window.scrollTo(0, 0);
}
