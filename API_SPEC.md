# API_SPEC.md — COLABORA Target REST Contract

This document describes the target API after the workflow-node refactor. Runtime OpenAPI under `docs/` continues to describe implemented code and must not claim this target is available early.

The API is not coupled to hifi form filenames. Detailed production forms may replace the prototype while retaining these workflow-node identities and dependencies.

## Authentication and account verification

`GET /api/auth/roles` is restricted to account managers and returns the ordered list
of all valid account roles for role-selection forms.

`POST /api/auth/register` uses `multipart/form-data` and requires `name`, `email`,
`password`, and `document`; `telp_number` is optional. The document is stored as a
private `documents` row and linked to the new user through `account_documents` with
type `account_verification`. The user is created with `is_verified = false`, so the
endpoint returns the user profile without access tokens.

`POST /api/auth/verify/:user_id` is restricted to account managers and accepts a
valid account role in the `role` field. It requires the target user to have a
non-infected, non-superseded account-verification document, validates the selected
role against the target user's existing unit, stores the role, and sets
`is_verified = true` atomically. The unit is not changed by this endpoint. Login
returns 403 and no token while `is_verified` is false.

Email verification endpoints are currently disabled and are not part of the runtime
route or OpenAPI contract.

## Read endpoints

| Method | Path | Purpose |
|---|---|---|
| `GET` | `/api/vendor` | Authenticated vendor account list, optionally filtered by vendor role |
| `GET` | `/api/permohonan` | Paginated dashboard list and `scope=mine` filtering |
| `GET` | `/api/permohonan/laporan-harian` | Ringkasan eksekutif harian (bulan berjalan) dalam read scope caller, opsional `ulp` |
| `GET` | `/api/permohonan/:id` | Aggregate detail, workflow nodes, and caller-specific available actions; vendors receive their issued WO plus nodes owned by their role for the connection type |
| `GET` | `/api/permohonan/:id/activities` | Workflow-node timeline; vendors receive their issued WO plus nodes owned by their role for the connection type |
| `GET` | `/api/permohonan/:id/activities/:workflow_node` | Detail payload input dan evidence dokumen untuk satu workflow node |
| `GET` | `/api/permohonan/:id/activities/:workflow_node/export` | Unduh jawaban payload satu workflow node dalam PDF; memakai batas akses yang sama dengan detail activity dan tidak menyertakan evidence |
| `GET` | `/api/permohonan/:id/documents` | Attached evidence, optionally filtered by `workflow_node` |
| `GET` | `/api/permohonan/:id/logs` | Audit history; vendors receive only logs authored by their account |

List filters remain `ulp`, `jenis_sambungan`, `stage`, aggregate `status`, derived `sla`, `search`, and `scope=mine|all`. `scope=mine` returns requests where the caller owns at least one available node.

### Laporan harian

`GET /api/permohonan/laporan-harian?ulp=` menghitung ringkasan saat permintaan dibuat (WIB)
untuk periode tanggal 1 bulan berjalan sampai hari ini. Semua angka memakai read scope
`GET /api/permohonan`; draft hanya dihitung jumlah dan umurnya. Hanya untuk karyawan:
akun vendor (`vendor-tiang`, `vendor-konstruksi`, `vendor-sr-app`) mendapat 403. Daya dalam VA
(`daya_baru − daya_lama`), uang dalam rupiah utuh, durasi dalam hari kerja.

| Field | Isi |
|---|---|
| `summary` | aktif, aktif per tanggal 1, VA menunggu, selesai (PB/PD), VA tersambung bulan ini dan rentang tanggal sama bulan lalu, pembayaran diterima, lewat SLA, persentase tepat SLA |
| `attention` | ULP dengan keterlambatan terbanyak, bagian dengan kegiatan lewat SLA terbanyak (plus nama vendor), jumlah dan umur draft, jumlah nyala sementara |
| `stages` | tahap 1–7 permohonan aktif menurut status SLA agregat |
| `phases` | rata-rata hari kerja perencanaan (tahap 1–3), konstruksi (4–5), penutupan (6–7) untuk permohonan selesai bulan ini, per ULP dan per jenis sambungan beserta SLA kegiatan #17 |
| `overdue` | lima permohonan paling lama lewat SLA (node, bagian, hari terlambat) |
| `ulp_rows`, `ulp_total` | aktif, masuk (`request_date`), selesai, VA tersambung, pembayaran, lewat SLA, tepat SLA per ULP |
| `weeks` | masuk, selesai, dikembalikan NPS per minggu (Senin–Minggu) |
| `roles` | kegiatan `node_completed` pada hari kerja kemarin per peran pelaku, rata-rata lima hari kerja sebelumnya, node terbuka dan lewat SLA per pemilik |
| `profile` | umur sejak bayar, jenis sambungan, prioritas High, butuh tiang, perlu PDKB, total pembayaran aktif |

Detail/list items replace the legacy single `can_act` decision with:

```json
{
  "current_stage": 4,
  "status": "in_progress",
  "available_actions": [
    {
      "workflow_node": "wo_konstruksi",
      "activity_number": 7,
      "stage_number": 4,
      "method": "POST",
      "path": "/api/permohonan/{id}/wo-vendor/konstruksi"
    }
  ]
}
```

Only actions owned by the authenticated caller appear in `available_actions`. The full activity endpoint can still show locked/available nodes without granting permission; vendor callers receive their issued WO plus nodes owned by their role for the connection type.

The single-node activity read uses the canonical `workflow_node` code (for example,
`survei`, `rab_kko_kkf`, or `wo_konstruksi`), not the display activity number. It
returns the node's persisted dynamic `payload` and documents attached to that exact
node. Decision/support nodes may have a null `activity_number`.

## Create contract

### Import EIS AP2T

`POST /api/permohonan/import-eis` menerima `multipart/form-data` dengan field `file` (.xls atau .xlsx, maksimal 30 MB, 5000 baris). Setiap baris sheet pertama menjadi `permohonan` berstatus `draft` dan mendapat nomor permohonan; impor satu file atomik. Hanya `pelayanan-pelanggan` dan `nps` dapat mengimpor. `NAMAUP` dicocokkan dengan ULP akun tanpa membedakan huruf besar/kecil dan disimpan memakai ejaan unit akun. Kesalahan baris atau duplikat menolak seluruh file. `GET /api/permohonan?status=draft` dan `GET /api/permohonan/:id` menampilkan draft milik pembuat tanpa workflow atau SLA aktif.

Pemetaan kolom EIS terbatas pada `NAMA`, `NOTELP_PEMOHON`, `TGLBAYAR`, `TOTALBIAYA`, `JENIS_TRANSAKSI`, `NAMAUP`, `ALAMAT`, `TARIF_LAMA`, `DAYA_LAMA`, `TARIF`, `DAYA`, dan `PAKET_SAR` (`jenis_pembayaran`). `NOTELP_HP_PEMOHON` hanya dipakai sebagai cadangan nomor telepon jika `NOTELP_PEMOHON` kosong. `PAKET_SAR` dicocokkan dengan kata kunci tanpa membedakan huruf besar/kecil (`prabayar`/`prepaid` atau `pascabayar`/`postpaid`, misalnya "Prabayar (Prepaid) Satu Arah"); label yang memuat keduanya atau tidak memuat keduanya ditolak. Kode `TARIF`/`TARIF_LAMA` EIS dinormalkan ke golongan katalog: akhiran `M` (Mampu, non-subsidi) dan `T` (Token/prabayar) dibuang serta tanda hubung dihapus, misalnya `R1MT` menjadi `R1` dan `B2T` menjadi `B2`. Baris dengan `TARIF` berakhiran `T` tetapi `PAKET_SAR` pascabayar ditolak; `TARIF_LAMA` tidak dicek karena perubahan daya boleh berpindah dari token ke pascabayar. Kode di luar pola tersebut disimpan apa adanya untuk dikoreksi operator di draft. `NOAGENDA` (opsional) disimpan di `permohonan.eis_no_agenda` dan menjadi kunci duplikat: baris yang `NOAGENDA`-nya sudah pernah di-import dilewati dan dilaporkan di `meta.skipped` (nomor baris file, `NOAGENDA`, No. Permohonan yang sudah ada, alasan), sementara baris lain tetap di-import. Baris tanpa `NOAGENDA`, dan draft lama yang belum menyimpan `NOAGENDA`, dicocokkan dari data pelanggan, pembayaran, tarif, dan daya. Kolom lain diabaikan. `PUT /api/permohonan/:id/draft` menyimpan seluruh field permohonan yang dapat diedit. `POST /api/permohonan/:id/draft/continue` menerima `evidence_files` melalui multipart, memvalidasi permohonan lengkap, lalu secara atomik menyelesaikan Activity #1 dan mengubah status menjadi `in_progress`. Hanya pembuat draft dengan role pemilik Activity #1 yang dapat melanjutkan. Pemanggilan ulang ditolak.

`DELETE /api/permohonan/:id/draft` menghapus permanen satu draft hasil impor EIS milik pembuatnya, selama status masih `draft` dan belum ada node workflow, dokumen terkait, atau riwayat aktivitas. Respons sukses 200 memakai envelope standar. Draft yang tidak ada atau bukan milik pemanggil menghasilkan 404; draft yang sudah dilanjutkan atau memiliki data terkait menghasilkan 409. Nomor permohonan yang terhapus tidak digunakan ulang; baris EIS yang sama dapat diimpor kembali jika tidak ada permohonan lain yang dianggap duplikat.

`POST /api/permohonan` accepts customer/request fields plus `jenis_sambungan`.
It also requires `tanggal_pembayaran` (YYYY-MM-DD) and `nominal_pembayaran` (positive whole rupiah). Both are returned in list and detail responses; historical requests may have null values. SLA remains based on `request_date` and calendar days.
New clients may use `multipart/form-data` with one or more `evidence_files`; the
files are scanned, stored, and attached to Activity #1 in the same database
transaction. The legacy JSON shape remains accepted during the nullable-field
rollout, but cannot attach files.

`jenis_pembayaran` wajib untuk permohonan baru (`pascabayar` atau `prabayar`) dan dikembalikan pada daftar/detail; data lama dapat bernilai null. Pilihan ini tidak mengubah aturan pembayaran atau tarif.

Optional typed fields are `tarif`, `daya_lama`, and `daya_baru`; power values are
expressed in VA. Supplied values are checked against the active tariff/connection
catalogue.

- For JTR/JTM, caller must be `pelayanan-pelanggan`; request must omit `ulp_unit`, which is derived from the caller.
- For either PLG TM variant, caller must be `nps`; `ulp_unit` is required and must match a configured ULP.
- Other role/type combinations return 403. Invalid or missing PLG TM target ULP returns 400.
- Successful creation completes node `permohonan`, initializes all workflow nodes, and makes `survei` available to the correct role.

`GET /api/tariffs` returns the active tariff, PLN group, and power bands. The
optional `jenis_sambungan` query parameter filters the result, for example
`GET /api/tariffs?jenis_sambungan=JTR`. This is a reusable master-data endpoint;
the Permohonan form consumes it for the Activity #1 dropdown.

Representative request bodies use valid current enum values and UUID-shaped
synthetic identifiers. They are examples only; document IDs and user IDs must
refer to records that exist in the caller's environment.

`POST /api/permohonan/{id}/wo-vendor/konstruksi`:

```json
{
  "estimasi_tanggal_selesai": "2026-09-30",
  "perlu_pdkb": false,
  "notes": "WO konstruksi diterbitkan untuk pekerjaan jaringan pelanggan.",
  "document_ids": ["550e8400-e29b-41d4-a716-446655440005"],
  "location_coordinates": {
    "latitude": -6.2,
    "longitude": 106.816666
  }
}
```

`POST /api/permohonan/{id}/pelaksanaan-konstruksi`:

```json
{
  "workflow_node": "pelaksanaan_konstruksi",
  "notes": "Pelaksanaan konstruksi jaringan telah selesai.",
  "document_ids": ["550e8400-e29b-41d4-a716-446655440010"],
  "location_coordinates": {
    "latitude": -6.2,
    "longitude": 106.816666
  }
}
```

## Write endpoints

`POST /api/permohonan/:id/vendor-assignments` records a vendor account assignment
using `{"vendor_id":"<UUID>","vendor_role":"vendor-tiang|vendor-konstruksi|vendor-sr-app"}`.
It returns the aggregate with HTTP 200; an occupied role slot returns 409.
Assignment ownership, applicability and read scope are specified in `RBAC.md`.
No automatic vendor grants are created for existing requests.

All request-resource HTTP endpoints enforce the same read policy: matching ULP
for ULP roles, explicit assignment for vendors, cross-ULP operational access for
the listed UP3 roles, and read-only monitoring for super-user. Inaccessible IDs
return 404. List totals and pages include only visible requests, even with
`scope=all`.

| Method | Path | Workflow node(s) | Owner |
|---|---|---|---|
| `POST` | `/api/permohonan/:id/survei` | `survei` | `teknik` JTR/JTM; `perencanaan` PLG TM |
| `POST` | `/api/permohonan/:id/rab-kko-kkf` | `rab_kko_kkf`, `kebutuhan_tiang` | `teknik` JTR/JTM; `perencanaan` PLG TM |
| `POST` | `/api/permohonan/:id/permohonan-perluasan` | `permohonan_perluasan`, `nps_delegation` | `nps` |
| `POST` | `/api/permohonan/:id/wo-vendor/tiang` | `wo_tiang` | `perencanaan` |
| `POST` | `/api/permohonan/:id/wo-vendor/konstruksi` | `wo_konstruksi`; records `estimasi_tanggal_selesai` and `perlu_pdkb` | `konstruksi` |
| `POST` | `/api/permohonan/:id/wo-vendor/app` | `wo_app` | `transaksi-energi` |
| `POST` | `/api/permohonan/:id/reservasi-material` | `reservasi_material` | `vendor-konstruksi` |
| `POST` | `/api/permohonan/:id/tera-app` | `tera_app` | `transaksi-energi` |
| `POST` | `/api/permohonan/:id/wo-pdkb` | `wo_pdkb` | `konstruksi` when PDKB required |
| `POST` | `/api/permohonan/:id/pelaksanaan-konstruksi` | `pemasangan_tiang` or `pelaksanaan_konstruksi`, selected explicitly in body | Matching vendor role |
| `POST` | `/api/permohonan/:id/pdkb-dokumentasi` | `pdkb_documentation` | `pdkb` when required |
| `POST` | `/api/permohonan/:id/energize-jaringan` | `energize_jaringan` | `teknik` JTR/JTM; `jaringan` PLG TM |
| `POST` | `/api/permohonan/:id/pemasangan-sr-app` | `pemasangan_sr_app` | `vendor-sr-app` JTR/JTM; `vendor-konstruksi` PLG TM |
| `POST` | `/api/permohonan/:id/closing` | `entri_mutasi_pdl`, `arsip_ail`, `selesai` | Matching ULP `pelayanan-pelanggan` |

Survey requires at least one existing document in `document_ids`; its category is not validated. Landowner
permission and/or village-official permission may also be attached, but are optional.
Upload them through `POST /api/documents` using `type` values `izin_pemilik_tanah`,
`izin_perangkat_desa`, or `izin_pemilik_tanah_dan_perangkat_desa` for a combined
document, then include the returned IDs in the survey's `document_ids`. The existing
attachment authorization, atomicity and document access rules apply; the type does
not verify the contents of a permission document.

The NPS request body uses `nps_delegation_status: delegated|returned`. `returned` terminally closes the workflow with aggregate status `returned`; it is not a draft/rework loop.

The WO Konstruksi request body requires `estimasi_tanggal_selesai` in `YYYY-MM-DD` format and the typed decision `perlu_pdkb: true|false`. The completion date is stored in the node payload as the source of truth; any remaining duration is derived as a calendar-day difference at read/calculation time rather than persisted separately. Sequence 2 activities without another confirmed workflow-critical field accept optional notes and require evidence. Material reservation follows completed WO Konstruksi, while APP tera follows completed WO APP; each accepts optional `notes` and requires evidence. Detailed material and relay/OCR fields remain discovery items rather than inferred production contracts. Reservation requires an explicitly assigned `vendor-konstruksi` account; tera remains owned by `transaksi-energi`.

Formal WO exports are available for `wo_tiang`, `wo_konstruksi`, and `wo_app` through `POST /api/permohonan/:id/wo-vendor/{tiang|konstruksi|app}/export`. The matching WO node must be completed, the caller must own that exact workflow node, and the corresponding vendor assignment must exist. For WO APP, the recipient assignment follows the connection-specific owner of the downstream SR/APP installation (`vendor-sr-app` for JTR/JTM and `vendor-konstruksi` for PLG TM), while the WO itself remains owned by Transaksi Energi. The request has no body and returns a PDF attachment. The backend stores the generated PDF as a private `documents` row with `source=generated`, attaches it to the WO node, and records a PII-free audit event. Repeated export returns the existing immutable PDF. V1 leaves unavailable template values and signature blocks blank, labels the PDF unsigned, does not alter WO submission payloads, and does not merge supporting evidence. Vendor delivery remains manual; digital-signature support is not included.

The construction-execution request body selects the exact node with `workflow_node: pemasangan_tiang|pelaksanaan_konstruksi`; the service then applies that node's vendor ownership and prerequisites. `pelaksanaan_konstruksi` always requires `wo_konstruksi` and completed `reservasi_material`; when `perlu_pdkb=true`, `wo_pdkb` must also be completed, while `perlu_pdkb=false` must produce an explicit skipped `wo_pdkb` node. There is no separate PK Vendor gate. PDKB documentation uses its dedicated endpoint. Sequence 3 keeps uncovered production fields minimal—required evidence plus optional notes—until the business confirms the detailed forms.

Vendor WO and execution payloads may optionally include `location_coordinates` as an object with decimal WGS84 `latitude` (`-90..90`) and `longitude` (`-180..180`). Both values are required when the object is present. The field is currently stored in the workflow-node JSONB payload for all vendor submissions and remains optional while vendor forms are temporary.

The energize request requires `operation_result` plus document evidence for the operation BA and optional notes. SR/APP installation requires evidence plus optional notes while its detailed production form remains a discovery gate. These two Sequence 4 nodes are independent: each uses its own prerequisites and Activity #15 opens only after both complete.

Closing accepts the existing evidence request (`document_ids` required, `notes` optional). One submission records the completed closing package in dependency order: `entri_mutasi_pdl` → `arsip_ail` → `selesai`. The same documents and notes are associated with each node. All three transitions, attachments and audit events commit together; any failure rolls back the entire package. Both energize and SR/APP must already be complete, and the caller must be `pelayanan-pelanggan` in the target ULP for every connection type. Success returns `status: completed` and empty `available_actions`; duplicate or terminal-return submissions return 409. Detailed fields for #15–#17 and verification of document contents remain discovery items.

Every write endpoint:

1. authenticates the caller and authorizes the exact workflow node;
2. returns 409 when prerequisites are unmet, the node is skipped/completed, or the aggregate is terminal;
3. validates and attaches required `document_ids` to the workflow node;
4. writes payload, node state, projections, skips/unlocks, and an audit event in one transaction;
5. returns the updated aggregate with caller-specific `available_actions`.

## Documents

- `POST /api/documents` uploads a private, unattached file and returns its ID plus provenance. Optional `supersedes_document_id` creates the next revision only when the prior file is a same-type, unattached upload owned by the caller.
- Activity submissions attach `document_ids` to their exact `workflow_node`.
- `GET /api/permohonan/:id/documents?workflow_node=...` filters attached evidence. Vendor callers see evidence attached to their issued WO (`wo_tiang`, `wo_konstruksi`, or `wo_app`) plus evidence uploaded by their own account on that request.
- `GET /api/documents/:id/preview` streams an authorized PDF, image, or Excel document inline.
- `GET /api/documents/:id/download` streams an authorized attached document as an attachment.

An attachment request must fail atomically if any document is missing, already attached, or the caller does not own the target node. Vendor document reads are limited to the issued WO and the authenticated vendor's own uploads; this does not change upload or workflow-node attachment authorization.
Superseded documents cannot be attached. Attached evidence cannot be revised or replaced through the current API because correction/reopen ownership remains a discovery gate. Uploads record detected MIME, measured size, SHA-256, original filename, `uploaded` source, `restricted` classification, scan status, and revision links. Configured ClamAV scanning is synchronous and fail-closed; without a configured scanner, status is explicitly `not_scanned`. Authorized document reads stream through the backend and never expose a Garage URL, bucket, object key, or S3 signature. The operational `make cleanup-orphan-documents` command removes unattached uploads older than the configured TTL.

## Error semantics

- 400: malformed input, invalid enum, or invalid/missing PLG TM target ULP.
- 401: missing or invalid authentication.
- 403: caller does not own the requested action or violates ULP scope.
- 404: aggregate/document not found under the requested resource.
- 409: valid action type but wrong workflow state, unmet prerequisites, terminal aggregate, or non-applicable branch.

## Runtime OpenAPI policy

The runtime OpenAPI contract for permohonan is split into seven self-contained
stage documents: `stage-01-permohonan.yaml` through `stage-07-penutupan.yaml`.
Together they document the implemented create/read contract and all activity
write endpoints through terminal completion. The API paths remain unchanged.
