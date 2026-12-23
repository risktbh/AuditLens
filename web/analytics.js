function renderBenford(m) {
  const data = m.Checks;
  const biggest = data.reduce((a, b) =>
    Math.abs(+a.Values[3]) >= Math.abs(+b.Values[3]) ? a : b,
  );
  const ceiling = Math.max(35, ...data.map((c) => +c.Values[1]));
  const stats = [
    ["Orders", num(rows.length)],
    ["Mean absolute deviation", m.Note.split(" ")[3]],
    ["Largest absolute gap", "Digit " + biggest.ID],
    ["Observed − expected", biggest.Values[3] + " pp"],
  ];
  $("#controls").innerHTML =
    '<section class="ctrlStats">' +
    stats
      .map(([k, v]) => "<article>" + k + "<h3>" + v + "</h3></article>")
      .join("") +
    "</section>" +
    '<article class="process"><h2>First digit of order amounts</h2><p>Select a digit to inspect its purchase orders.</p><div class="keyDigits"><span>Observed</span><span>Expected</span></div><div class="digits">' +
    data
      .map(
        (c) =>
          '<button data-digit="' +
          c.ID +
          '" aria-label="Digit ' +
          c.ID +
          ", observed " +
          c.Values[1] +
          "%, expected " +
          c.Values[2] +
          '%"><span style="height:' +
          (+c.Values[1] * 100) / ceiling +
          '%"></span><span style="height:' +
          (+c.Values[2] * 100) / ceiling +
          '%"></span><em>' +
          c.ID +
          "</em></button>",
      )
      .join("") +
    "</div><p>" +
    esc(m.Note.slice(m.Note.indexOf("·") + 1)) +
    " A gap does not identify fraudulent orders.</p></article>" +
    '<article class="table"><div class="scroll"><table><thead><tr><th>Leading digit</th><th>Orders</th><th>Observed</th><th>Expected</th><th>Gap (percentage points)</th><th></th></tr></thead><tbody>' +
    data
      .map(
        (c) =>
          '<tr tabindex="0" data-id="' +
          c.ID +
          '" data-digit="' +
          c.ID +
          '"><td>' +
          c.ID +
          "</td><td>" +
          num(+c.Values[0]) +
          "</td><td>" +
          c.Values[1] +
          "%</td><td>" +
          c.Values[2] +
          "%</td><td>" +
          c.Values[3] +
          "</td><td>" +
          icon("ChevronRight") +
          "</td></tr>",
      )
      .join("") +
    "</tbody></table></div></article>";
  document.querySelectorAll("[data-digit]").forEach((el) => {
    el.onclick = () => {
      const d = el.dataset.digit,
        v = data[+d - 1].Values,
        orders = rows.filter((r) => String(r.Amount).startsWith(d));
      open(
        "<h2>Leading digit " +
          d +
          "</h2><p>" +
          num(orders.length) +
          " orders · " +
          v[1] +
          "% observed · " +
          v[2] +
          "% expected</p><p>Expected share = log₁₀(1 + 1 / " +
          d +
          ').</p><section id="digitRows"></section><div class="flex foot"><span></span><button id="earlier">Previous</button><button id="later">Next</button></div>',
      );
      function display(start) {
        $("#digitRows").innerHTML =
          orders
            .slice(start, start + 8)
            .map(
              (r) =>
                "<p>" +
                esc(r.PO) +
                " · " +
                esc(r.Vendor) +
                "<br>" +
                rp(r.Amount) +
                "</p>",
            )
            .join("") || "No orders";
        $("#content .foot span").textContent =
          (orders.length ? start + 1 : 0) +
          "–" +
          Math.min(start + 8, orders.length) +
          " of " +
          orders.length;
        $("#earlier").disabled = start === 0;
        $("#later").disabled = start + 8 >= orders.length;
        $("#earlier").onclick = () => display(start - 8);
        $("#later").onclick = () => display(start + 8);
      }
      display(0);
    };
    if (el.tagName === "TR")
      el.onkeydown = (e) => {
        if (e.key === "Enter") el.click();
      };
  });
  window.scrollTo(0, 0);
}
function forestChart(m) {
  const bins = Array(10).fill(0);
  m.Checks.forEach((c) => bins[Math.min(9, Math.floor(+c.Values[0] * 10))]++);
  return (
    '<article class="process"><h2>Isolation Forest · anomaly scores</h2><p>' +
    esc(m.Note) +
    '</p><div class="distribution">' +
    bins
      .map(
        (n, i) =>
          "<div><small>" +
          num(n) +
          '</small><span style="height:' +
          (n * 82) / Math.max(...bins) +
          "px;background:" +
          (i < 6 ? "#119780" : i === 6 ? "#e69a29" : "#df5260") +
          '"></span><em>' +
          (i / 10).toFixed(1) +
          "</em></div>",
      )
      .join("") +
    "</div><p>Each bar spans 0.1 from the score shown. Higher scores indicate orders that were easier to isolate.</p></article>"
  );
}
