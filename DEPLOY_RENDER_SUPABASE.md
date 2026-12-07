# Deploying Excalidraw Full on Render + Supabase

This guide explains how to deploy **Excalidraw Full** as a single all-in-one Web Service on **Render** backed by **Supabase** (Auth, Postgres, and Storage).

---

## 1. Set Up Supabase

1. Create a new project in the [Supabase Dashboard](https://supabase.com/dashboard).
2. Open **SQL Editor** -> **New query**, paste the contents of [`supabase/schema.sql`](./supabase/schema.sql), and click **Run**.
   This creates:
   - Tables: `folders`, `drawings`, `drawing_assets`, `shared_documents`, `collab_scenes`
   - Storage bucket: `drawings-assets` (private, 50 MB file limit)
   - Row Level Security (RLS) policies on all tables and `storage.objects`
3. Verify the bucket:
   - Go to **Storage** and confirm `drawings-assets` exists.
4. Configure Authentication:
   - Go to **Authentication** -> **Providers** and ensure **Email** is enabled.
   - *(Optional)* Under **Authentication** -> **Providers** -> **Email**, disable **Confirm email** if you want instant sign-up without email verification during testing.
   - Go to **Authentication** -> **URL Configuration**:
     - Set **Site URL** to your Render app URL (e.g. `https://excalidraw-full.onrender.com`).
     - Add **Redirect URLs**:
       - `https://excalidraw-full.onrender.com/**`
       - `http://localhost:3002/**` (for local testing)
5. Copy your credentials from **Project Settings** -> **API** (and **JWT Settings**):
   - `SUPABASE_URL` (Project URL)
   - `SUPABASE_ANON_KEY` (`anon` public key)
   - `SUPABASE_SERVICE_ROLE_KEY` (`service_role` secret key — server-side only)
   - `SUPABASE_JWT_SECRET` (JWT Secret; asymmetric JWKS keys are also verified automatically via `SUPABASE_URL`)

---

## 2. Deploy to Render

### Option A: One-Click Blueprint (`render.yaml`)
1. Push this repository (including the `excalidraw/` submodule files) to GitHub/GitLab.
2. In the [Render Dashboard](https://dashboard.render.com/), click **New +** -> **Blueprint** and select your repository.
3. Render reads [`render.yaml`](./render.yaml) and prompts for the secret environment variables:
   - `SUPABASE_URL`
   - `SUPABASE_ANON_KEY`
   - `SUPABASE_SERVICE_ROLE_KEY`
   - `SUPABASE_JWT_SECRET`
   - *(Optional)* `OPENAI_API_KEY`, `OPENAI_BASE_URL`
4. Click **Apply** to build the multi-stage Docker image and start the service.

### Option B: Manual Docker Web Service
1. In Render, click **New +** -> **Web Service**.
2. Choose **Docker** as the Runtime (`Dockerfile` at repo root).
3. Set the **Health Check Path** to `/healthz`.
4. Add environment variables:
   - `STORAGE_TYPE=supabase`
   - `SUPABASE_ASSETS_BUCKET=drawings-assets`
   - `SUPABASE_URL=...`
   - `SUPABASE_ANON_KEY=...`
   - `SUPABASE_SERVICE_ROLE_KEY=...`
   - `SUPABASE_JWT_SECRET=...`
   - *(Render automatically injects `PORT`.)*

---

## 3. Architecture Overview (All-in-One Service)

A single Go binary serves everything on `$PORT`:
- **Static Frontend**: Compiled Excalidraw React/Vite app embedded in the binary (`/`), with runtime Supabase config injected cleanly (`window.__EXCALIDRAW_CONFIG__` + `/api/config`).
- **Auth**: Client signs up/in via `@supabase/supabase-js`; requests send `Authorization: Bearer <access_token>` verified by the Go middleware via `SUPABASE_JWT_SECRET` or Supabase JWKS.
- **Cloud Persistence**: User drawings, folders/workspaces, public share links (`/?share=<shareId>`), encrypted snapshots (`/api/v2/post/`), and live collab state/assets persist in Supabase Postgres & `drawings-assets` Storage (no local disk/SQLite state).
- **Real-Time Collaboration**: Built-in Socket.IO server mounted at `/socket.io/`.

---

## 4. Local Development

```bash
cp .env.example .env
# Fill in your SUPABASE_* variables in .env

# Build frontend
cd excalidraw && pnpm install && cd excalidraw-app && DISABLE_VITE_CHECKER=true pnpm build:app:docker
cd ../..
cp -r excalidraw/excalidraw-app/build/* frontend/

# Run all-in-one Go server
go run .
```

Or test the full container locally:

```bash
docker build -t excalidraw-full .
docker run -p 3002:3002 --env-file .env excalidraw-full
```
