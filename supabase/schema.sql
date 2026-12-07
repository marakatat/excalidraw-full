-- =============================================================================
-- Excalidraw Full - Supabase Postgres & Storage Schema
-- Run this script directly in the Supabase SQL Editor.
-- =============================================================================

-- Enable pgcrypto / uuid helpers if not already enabled
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- -----------------------------------------------------------------------------
-- 1. Folders / Workspaces Table
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.folders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    parent_id UUID REFERENCES public.folders(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_folders_user_id ON public.folders(user_id);

-- -----------------------------------------------------------------------------
-- 2. Drawings / Scenes Table
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.drawings (
    id TEXT PRIMARY KEY DEFAULT gen_random_uuid()::text,
    user_id UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    folder_id UUID REFERENCES public.folders(id) ON DELETE SET NULL,
    title TEXT NOT NULL DEFAULT 'Untitled',
    thumbnail TEXT,
    -- Scene payload (elements, appState, lightweight file references)
    data JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Optional Supabase Storage path if scene/assets are offloaded
    storage_path TEXT,
    is_public BOOLEAN NOT NULL DEFAULT FALSE,
    share_id TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_drawings_user_id ON public.drawings(user_id);
CREATE INDEX IF NOT EXISTS idx_drawings_folder_id ON public.drawings(folder_id);
CREATE INDEX IF NOT EXISTS idx_drawings_share_id ON public.drawings(share_id) WHERE share_id IS NOT NULL;

-- -----------------------------------------------------------------------------
-- 3. Drawing Assets Metadata Table (embedded images/files in drawings-assets)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.drawing_assets (
    id TEXT NOT NULL,
    drawing_id TEXT NOT NULL REFERENCES public.drawings(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    storage_path TEXT NOT NULL,
    mime_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (drawing_id, id)
);

CREATE INDEX IF NOT EXISTS idx_drawing_assets_user_id ON public.drawing_assets(user_id);

-- -----------------------------------------------------------------------------
-- 4. Encrypted Share Snapshots & Live Collaboration Scenes
--    (Replaces local disk/in-memory stores so Render restarts preserve links)
-- -----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS public.shared_documents (
    id TEXT PRIMARY KEY,
    storage_path TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS public.collab_scenes (
    room_key TEXT PRIMARY KEY,
    fields JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- -----------------------------------------------------------------------------
-- 5. Automatic updated_at Trigger
-- -----------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION public.set_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_folders_updated_at ON public.folders;
CREATE TRIGGER trg_folders_updated_at
    BEFORE UPDATE ON public.folders
    FOR EACH ROW
    EXECUTE FUNCTION public.set_updated_at();

DROP TRIGGER IF EXISTS trg_drawings_updated_at ON public.drawings;
CREATE TRIGGER trg_drawings_updated_at
    BEFORE UPDATE ON public.drawings
    FOR EACH ROW
    EXECUTE FUNCTION public.set_updated_at();

DROP TRIGGER IF EXISTS trg_collab_scenes_updated_at ON public.collab_scenes;
CREATE TRIGGER trg_collab_scenes_updated_at
    BEFORE UPDATE ON public.collab_scenes
    FOR EACH ROW
    EXECUTE FUNCTION public.set_updated_at();

-- -----------------------------------------------------------------------------
-- 6. Row Level Security (RLS) Policies
-- -----------------------------------------------------------------------------
ALTER TABLE public.folders ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.drawings ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.drawing_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.shared_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.collab_scenes ENABLE ROW LEVEL SECURITY;

-- Folders: users can only manage their own folders
DROP POLICY IF EXISTS "folders_select_own" ON public.folders;
CREATE POLICY "folders_select_own"
    ON public.folders FOR SELECT
    TO authenticated
    USING (auth.uid() = user_id);

DROP POLICY IF EXISTS "folders_insert_own" ON public.folders;
CREATE POLICY "folders_insert_own"
    ON public.folders FOR INSERT
    TO authenticated
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "folders_update_own" ON public.folders;
CREATE POLICY "folders_update_own"
    ON public.folders FOR UPDATE
    TO authenticated
    USING (auth.uid() = user_id)
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "folders_delete_own" ON public.folders;
CREATE POLICY "folders_delete_own"
    ON public.folders FOR DELETE
    TO authenticated
    USING (auth.uid() = user_id);

-- Drawings: owners can CRUD their own rows; anyone can read explicitly shared public drawings
DROP POLICY IF EXISTS "drawings_select_own_or_public" ON public.drawings;
CREATE POLICY "drawings_select_own_or_public"
    ON public.drawings FOR SELECT
    USING (
        (auth.uid() = user_id)
        OR (is_public = TRUE AND share_id IS NOT NULL)
    );

DROP POLICY IF EXISTS "drawings_insert_own" ON public.drawings;
CREATE POLICY "drawings_insert_own"
    ON public.drawings FOR INSERT
    TO authenticated
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "drawings_update_own" ON public.drawings;
CREATE POLICY "drawings_update_own"
    ON public.drawings FOR UPDATE
    TO authenticated
    USING (auth.uid() = user_id)
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "drawings_delete_own" ON public.drawings;
CREATE POLICY "drawings_delete_own"
    ON public.drawings FOR DELETE
    TO authenticated
    USING (auth.uid() = user_id);

-- Drawing Assets: owners can CRUD; public drawings' assets are readable
DROP POLICY IF EXISTS "drawing_assets_select_own_or_public" ON public.drawing_assets;
CREATE POLICY "drawing_assets_select_own_or_public"
    ON public.drawing_assets FOR SELECT
    USING (
        (auth.uid() = user_id)
        OR EXISTS (
            SELECT 1 FROM public.drawings d
            WHERE d.id = drawing_assets.drawing_id
              AND d.is_public = TRUE
              AND d.share_id IS NOT NULL
        )
    );

DROP POLICY IF EXISTS "drawing_assets_insert_own" ON public.drawing_assets;
CREATE POLICY "drawing_assets_insert_own"
    ON public.drawing_assets FOR INSERT
    TO authenticated
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "drawing_assets_update_own" ON public.drawing_assets;
CREATE POLICY "drawing_assets_update_own"
    ON public.drawing_assets FOR UPDATE
    TO authenticated
    USING (auth.uid() = user_id)
    WITH CHECK (auth.uid() = user_id);

DROP POLICY IF EXISTS "drawing_assets_delete_own" ON public.drawing_assets;
CREATE POLICY "drawing_assets_delete_own"
    ON public.drawing_assets FOR DELETE
    TO authenticated
    USING (auth.uid() = user_id);

-- Note: shared_documents and collab_scenes have RLS enabled with no public
-- anon policies; they are accessed exclusively by the Go backend using
-- SUPABASE_SERVICE_ROLE_KEY (which bypasses RLS).

-- -----------------------------------------------------------------------------
-- 7. Supabase Storage Bucket (`drawings-assets`) & RLS Policies
-- -----------------------------------------------------------------------------
INSERT INTO storage.buckets (id, name, public, file_size_limit)
VALUES ('drawings-assets', 'drawings-assets', FALSE, 52428800)
ON CONFLICT (id) DO NOTHING;

-- Authenticated users can read/write/delete objects inside their own `<user_id>/...` folder
DROP POLICY IF EXISTS "drawings_assets_owner_select" ON storage.objects;
CREATE POLICY "drawings_assets_owner_select"
    ON storage.objects FOR SELECT
    TO authenticated
    USING (
        bucket_id = 'drawings-assets'
        AND (storage.foldername(name))[1] = auth.uid()::text
    );

DROP POLICY IF EXISTS "drawings_assets_owner_insert" ON storage.objects;
CREATE POLICY "drawings_assets_owner_insert"
    ON storage.objects FOR INSERT
    TO authenticated
    WITH CHECK (
        bucket_id = 'drawings-assets'
        AND (storage.foldername(name))[1] = auth.uid()::text
    );

DROP POLICY IF EXISTS "drawings_assets_owner_update" ON storage.objects;
CREATE POLICY "drawings_assets_owner_update"
    ON storage.objects FOR UPDATE
    TO authenticated
    USING (
        bucket_id = 'drawings-assets'
        AND (storage.foldername(name))[1] = auth.uid()::text
    )
    WITH CHECK (
        bucket_id = 'drawings-assets'
        AND (storage.foldername(name))[1] = auth.uid()::text
    );

DROP POLICY IF EXISTS "drawings_assets_owner_delete" ON storage.objects;
CREATE POLICY "drawings_assets_owner_delete"
    ON storage.objects FOR DELETE
    TO authenticated
    USING (
        bucket_id = 'drawings-assets'
        AND (storage.foldername(name))[1] = auth.uid()::text
    );

-- Public read access ONLY for assets linked to a public drawing
DROP POLICY IF EXISTS "drawings_assets_public_share_select" ON storage.objects;
CREATE POLICY "drawings_assets_public_share_select"
    ON storage.objects FOR SELECT
    USING (
        bucket_id = 'drawings-assets'
        AND EXISTS (
            SELECT 1
            FROM public.drawing_assets da
            JOIN public.drawings d ON d.id = da.drawing_id
            WHERE da.storage_path = storage.objects.name
              AND d.is_public = TRUE
              AND d.share_id IS NOT NULL
        )
    );
