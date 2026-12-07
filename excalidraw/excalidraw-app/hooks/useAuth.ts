import { useEffect } from "react";
import { jwtDecode } from "jwt-decode";

import { getSupabaseClient } from "../data/supabaseClient";

import type { Session } from "@supabase/supabase-js";
import type { User } from "../app-jotai";

const mapSupabaseSessionToUser = (session: Session | null): User | null => {
  if (!session?.user) {
    return null;
  }
  const supaUser = session.user;
  const meta = supaUser.user_metadata || {};
  return {
    id: supaUser.id,
    subject: supaUser.id,
    login: supaUser.email || supaUser.id,
    email: supaUser.email,
    name: meta.full_name || meta.name || supaUser.email || "User",
    avatarUrl: meta.avatar_url || "",
  };
};

export const useAuth = (setUser: (user: User | null) => void) => {
  useEffect(() => {
    let isMounted = true;
    let unsubscribe: (() => void) | undefined;

    const init = async () => {
      const supabase = await getSupabaseClient();
      if (supabase) {
        const { data } = await supabase.auth.getSession();
        if (isMounted) {
          setUser(mapSupabaseSessionToUser(data.session));
        }
        const { data: listener } = supabase.auth.onAuthStateChange(
          (_event, session) => {
            if (isMounted) {
              setUser(mapSupabaseSessionToUser(session));
            }
          },
        );
        unsubscribe = () => listener.subscription.unsubscribe();
        return;
      }

      // Fallback for legacy token flow when Supabase is not configured
      const searchParams = new URLSearchParams(window.location.search);
      const token = searchParams.get("token");
      if (token) {
        localStorage.setItem("token", token);
        window.history.replaceState(
          {},
          document.title,
          window.location.pathname,
        );
      }

      const storedToken = localStorage.getItem("token");
      if (storedToken && isMounted) {
        try {
          const decodedToken: any = jwtDecode(storedToken);
          if (decodedToken.exp * 1000 > Date.now()) {
            setUser({
              id: decodedToken.sub,
              subject: decodedToken.sub,
              login: decodedToken.login,
              email: decodedToken.email,
              avatarUrl: decodedToken.avatarUrl,
              name: decodedToken.name,
            });
          } else {
            localStorage.removeItem("token");
            setUser(null);
          }
        } catch (error) {
          console.error("Invalid token:", error);
          localStorage.removeItem("token");
          setUser(null);
        }
      }
    };

    init();

    return () => {
      isMounted = false;
      unsubscribe?.();
    };
  }, [setUser]);
};
