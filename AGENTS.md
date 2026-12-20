# AGENTS.md

## Aturan kerja
- Komunikasi: bahasa Indonesia.
- Sebelum menulis/mengedit/mereview kode, muat skill `agent-memory-gardener`; jaga `AGENTS.md` ringkas dan catat lokasi kode penting di `book.txt`.
- Detail arsitektur/scraper ada di `CODEBASE.md` — perbarui di sana saat berubah, jangan duplikasi ke sini.
- File dummy/eksperimen hanya di `temp/` (gitignored). Jangan commit secret atau file >5MB.
- Kecuali diminta: jangan jalankan `npm run dev/build/start`, `git commit`, `git push`.
- **Encoding file (penting, jangan diulangi)**: **jangan pernah menulis/edit file dari PowerShell** (termasuk `Set-Content`, `Out-File`, here-string, pipeline `>`, redirect, atau `git show ... > file`) untuk file berisi Unicode (emoji, box drawing `╭│├╰`, huruf small-caps, dsb.) — di Windows PowerShell 5.1 ini merusak encoding (BOM/UTF-16/byte multibyte) dan menyebabkan mojibake (`â•­`, `ã€•`, `\n` literal, `ðŸ“¸`, `�?`). Selalu simpan sebagai **UTF-8 tanpa BOM** menggunakan Node `fs.writeFileSync(path, content, "utf8")` atau tool `write`/`edit`, atau script ASCII-safe (escape `\uXXXX`) yang ditulis via tool/Node lalu dijalankan dengan `node`.

## Perintah & verifikasi
- Lint: `npm run lint` (ESLint `next/core-web-vitals`).
- Backend Go (1.26): `cd backend && go build ./... && go vet ./... && go test ./...`; dev `npm run backend:dev` (8081), Docker `npm run backend:docker` (8080).
- Uji manual: `node temp/test-<nama>.mjs` (file dummy/eksperimen hanya di `temp/`).

## Arsitektur & batasan
- Next.js 14 App Router static export (GitHub Pages) + backend Go/Fiber (`backend/internal/*`). Frontend memanggil backend **langsung**.
- MCP server: `backend/internal/mcpapi/register.go` pakai `github.com/modelcontextprotocol/go-sdk/mcp`. Endpoint: `/mcp` (meta gateway: `tools_list`, `tools_search`, `tools_execute` untuk discover/execute semua tool) dan `/mcp/<genre>` (tool genre langsung). Deskripsi/prompt tool MCP wajib English. Genre otomatis: tiap genre = file `genre_<name>.go` dengan `init()` -> `RegisterGenre("<name>", ...)`; route `/mcp/<genre>` ter-mount otomatis dari registry, jangan tambah `mux.Handle` per genre manual.
- Base URL frontend (`lib/apiBase.js`): `NEXT_PUBLIC_BACKEND_URL` → `config.json.backendUrl` → `http://localhost:8081`. Backend Koyeb: `https://na-api-nue-api-e7bfd3f4.koyeb.app`.
- `lib/` = util frontend/referensi; UI: `components/`, `app/{docs,blog,chat,...}`.
- Middleware Go: rate limit 100 req/menit/IP, CORS. Next export: `output: 'export'`, `images.unoptimized`.

## MCP & docs
- Tambah tool MCP = daftar di `backend/internal/mcpapi/register.go` via `mcp.AddTool` (deskripsi/prompt wajib English). 1 fitur = 1 tool; grup besar dipisah per endpoint (`/mcp/<group>`).
- Docs UI: `app/docs/page.jsx` (static, manual). Update halaman ini saat tool MCP berubah.

## Deploy
- Backend: push `main` yang mengubah `backend/**`, `lib/easemate-web.js`, `lib/easemate-wasm.js`, `.github/scripts/deploy-koyeb.mjs`, `.github/workflows/deploy-backend.yml` (atau `workflow_dispatch`) → deploy ke Koyeb (app `na-api`, service `backend`, region `fra`, instance `free`). Butuh secret `KOYEB_API_TOKEN`; setelah deploy samakan `backendUrl`/`NEXT_PUBLIC_BACKEND_URL` dengan URL dari job summary.
- Frontend Pages: `.github/workflows/deploy-pages.yml` build static export `out/` dengan `NEXT_PUBLIC_BASE_PATH=''` (local default bisa `/Na-api`).
- Env lokal: `.env.example` → `.env.local`. Tanpa `PURUBOY_PG_URL`, `lib/db.js` pakai pool dummy (throw saat query, import aman).

## Project Memory
- Proyek `purulocal-bot/` dan API `backend/internal/purulocal/` sudah dihapus; arah baru backend: Puru Tools MCP server via `github.com/modelcontextprotocol/go-sdk/mcp` (entry `backend/internal/mcpapi/register.go`, endpoint `/mcp/<genre>` saja).
