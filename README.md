# AuditLens | Procurement Fraud Scanner

Review purchase orders for possible duplicate invoices, split purchases and unusual spending. The Go service embeds the browser UI, icons and font. No external API, database or frontend build is needed.

![AuditLens dashboard](preview.png)

## Run locally

Use Go 1.27.5 or later on a 64-bit machine.

```sh
go test ./...
go run .
```

Open http://127.0.0.1:8787. On Windows with the bundled portable toolchain you can also use `.\.sdk\go\bin\go.exe run .` or launch `.\auditlens.exe` after building. Stop with Ctrl+C.

Docker alternative

```sh
docker build -t auditlens .
docker run --rm -p 127.0.0.1:8787:8787 auditlens
```

## Demo walkthrough

1. The deterministic 1,000-order dataset produces 101 flagged orders, 40 high-risk orders and 103 rule matches.
2. Select Split purchase and open a row to inspect the vendor window and total.
3. Change the approval limit in Detection rules and rescan.
4. Use New scan to download the example, edit it and upload it. Export report includes all flagged orders regardless of table filters.

## Input contract

First worksheet of an unencrypted .xlsx file, 9 MB maximum in the UI and 10,000 rows. Replace the example rows. Each row must represent one unique PO with one material and one invoice. Use text for identifiers, consistent units within each material and whole IDR amounts without separators.

| PO Number | Date | Vendor | Material | Qty | Unit Price | Invoice |
|---|---|---|---|---:|---:|---|
| PO-001 | 2026-01-05 | PT Alpha | Bearing | 10 | 500000 | INV-001 |

Use Excel dates or YYYY-MM-DD. Quantities and prices must be positive integers. Each order is limited to Rp 900 billion.

## How flags work

| Severity | Signal | Default condition |
|---|---|---|
| High | Duplicate invoice | Same vendor and invoice across orders, ignoring case and repeated whitespace |
| High | Split purchase | Sub-limit orders for one vendor total at least Rp 50 million within seven consecutive calendar days |
| Medium | Price anomaly | Unit price strictly above 130% of the uploaded material median with at least three observations |
| Low | Weekend transaction | Saturday or Sunday |
| Low | Round amount | Exact multiple of Rp 10 million |

A PO receives its highest matched severity. Sums count each PO once. The median includes the tested order. The scanner has no requester, contract, currency conversion or holiday context. Legitimate orders may trigger flags. Review supporting records before drawing conclusions.

## HTTP

GET /sample.xlsx returns sample data. POST /api/scan returns JSON and POST /api/report returns Excel. Both accept multipart fields file (or demo=true) and config containing JSON such as `{"Limit":50000000,"Days":7,"Deviation":30,"Weekend":true}`.

Local portfolio demo without authentication or persistent scan history. Refresh restores the sample. Use synthetic data and keep the service on loopback. The SDK directory is local only and excluded from version control.

Built with Go, Excelize, vanilla JavaScript, SVG, Lucide icons and Inter. Font and icon licenses are in web/.

On Windows, double-click AuditLens.exe to open the dashboard in your default browser. If a server is already running, it opens the same dashboard. Keep the original console open while using it. Set AUDIT_NO_BROWSER=1 for headless mode.
## Procurement controls

![Process analysis](process-preview.png)

Overview and Findings retain the original transaction rules. Each additional tab is a separate control population. Counts can overlap. Select a row for evidence. Export report includes the original findings, four control sheets and observed transitions when events are available.

Use New scan → Download sample workbook. Replace ALL demo records or remove unused sheets. Missing inputs disable the corresponding control. The first sheet remains the original order format with one material, one currency (IDR) and one invoice reference per PO.

| Additional sheet | Columns in order | Interpretation |
|---|---|---|
| Receipts | PO Number, Receipt ID, Received Qty | Unique receipt per PO, multiple positive whole deliveries allowed |
| Invoices | PO Number, Invoice, Billed Qty, Unit Price | One positive invoice per PO, compare with the reference on sheet one |
| Vendors | Vendor, Bank Code, Account, Tax ID | One row per vendor name. Store IDs as text to preserve leading zeros |
| Events | PO Number, Activity, Timestamp, User | Up to 100 events per PO, Excel datetime or YYYY-MM-DD HH:MM:SS in one time zone |

Three-way matching uses zero quantity tolerance and configurable price tolerance (default 0%). Exposure adds unsupported units at invoice price to supported units times excess price when the tolerance is breached. It is an estimate, not a confirmed loss. No returns, credit notes or multi-line POs. Assume the sheets represent a complete snapshot.

Process mining sorts each PO by timestamp, preserving sheet order for ties. The reference path is Create PO → Approve PO → Receive goods → Enter invoice → Release payment. Use those exact activity names. The diagram counts directly consecutive events and their mean elapsed hours. Elapsed per case is first to last recorded event. Rework, skipped approvals and unusual sequences require human review.

Detective SoD compares user IDs within each PO across creation/approval, receipt/invoice entry, invoice entry/payment and creation/payment. It does not evaluate access rights. Vendor checks compare bank code plus account, and tax ID after normalizing case, spaces, periods, hyphens and slashes. Use synthetic data only.

Use POST /api/scan?controls=1 to get rows and modules. Optional multipart tolerance is an integer from 0 to 100. The legacy endpoint still returns the original array.

## Benford and machine learning

Both tabs use only first-sheet order data. Their results appear in separate Excel sheets. They never override the transaction rules.

![Benford analysis](benford-preview.png)

Benford compares the first significant digit of each positive PO amount against log10(1 + 1/d). The displayed mean absolute deviation averages absolute gaps in proportions over all nine digits. Select a digit to page through matching orders. Sample size under 500 and range below 100× trigger illustrative caution messages. Check suitability even when neither warning appears. Price lists, limits and artificial demo data can create deviations without misconduct.

![Isolation Forest](ml-preview.png)

Isolation Forest trains locally on every scan using 128 trees, a fixed seed and samples of up to 256 orders. Each random split uses a variable feature. The depth cap is ceil(log2(sample size)). Scores use 2 raised to the negative mean adjusted path length divided by the expected search length. See [Liu, Ting and Zhou, Isolation Forest](https://cs.nju.edu.cn/zhouzh/zhouzh.files/publication/icdm08b.pdf).

Inputs are amount, quantity, unit price, ratio to the within-material median and order count for the same normalized vendor name. At least 32 rows are required in this demo. Scores rounded to four decimals at or above 0.60 trigger Review and at or above 0.70 trigger High. These uncalibrated portfolio thresholds prioritize review. Scores are relative to the uploaded population. No labels or external services are used. Evaluate on adjudicated historical cases before any operational use.
