import { createClient } from "@supabase/supabase-js";

import type { SupabaseClient } from "@supabase/supabase-js";

interface RuntimeConfig {
  supabaseUrl: string;
  supabaseAnonKey: string;
  storageType?: string;
}

let cachedClient: SupabaseClient | null = null;
let initPromise: Promise<SupabaseClient | null> | null = null;

const readInlineConfig = (): RuntimeConfig => {
  const inline = window.__EXCALIDRAW_CONFIG__;
  const supabaseUrl =
    inline?.supabaseUrl || import.meta.env.VITE_SUPABASE_URL || "";
  const supabaseAnonKey =
    inline?.supabaseAnonKey || import.meta.env.VITE_SUPABASE_ANON_KEY || "";
  return {
    supabaseUrl,
    supabaseAnonKey,
    storageType: inline?.storageType,
  };
};

export const getSupabaseClient = async (): Promise<SupabaseClient | null> => {
  if (cachedClient) {
    return cachedClient;
  }
  if (initPromise) {
    return initPromise;
  }

  initPromise = (async () => {
    let config = readInlineConfig();

    if (!config.supabaseUrl || !config.supabaseAnonKey) {
      try {
        const res = await fetch("/api/config");
        if (res.ok) {
          const remote = (await res.json()) as Partial<RuntimeConfig>;
          config = {
            supabaseUrl: remote.supabaseUrl || config.supabaseUrl,
            supabaseAnonKey: remote.supabaseAnonKey || config.supabaseAnonKey,
            storageType: remote.storageType || config.storageType,
          };
        }
      } catch (err) {
        console.warn("Could not fetch /api/config:", err);
      }
    }

    if (!config.supabaseUrl || !config.supabaseAnonKey) {
      return null;
    }

    cachedClient = createClient(config.supabaseUrl, config.supabaseAnonKey, {
      auth: {
        persistSession: true,
        autoRefreshToken: true,
        detectSessionInUrl: true,
      },
    });
    return cachedClient;
  })();

  return initPromise;
};

export const getSupabaseAccessToken = async (): Promise<string | null> => {
  const client = await getSupabaseClient();
  if (client) {
    const { data } = await client.auth.getSession();
    if (data.session?.access_token) {
      return data.session.access_token;
    }
  }
  return localStorage.getItem("token");
};
