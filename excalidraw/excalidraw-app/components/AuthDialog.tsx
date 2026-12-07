import React, { useState } from "react";

import { Dialog } from "@excalidraw/excalidraw/components/Dialog";
import { FilledButton } from "@excalidraw/excalidraw/components/FilledButton";

import { useAtom, useSetAtom, authDialogAtom, storageConfigAtom } from "../app-jotai";
import { getSupabaseClient } from "../data/supabaseClient";

export const AuthDialog: React.FC = () => {
  const [dialogState, setDialogState] = useAtom(authDialogAtom);
  const setStorageConfig = useSetAtom(storageConfigAtom);

  const [mode, setMode] = useState<"signin" | "signup">(
    dialogState.mode || "signin",
  );
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [fullName, setFullName] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [infoMessage, setInfoMessage] = useState<string | null>(null);

  if (!dialogState.isOpen) {
    return null;
  }

  const handleClose = () => {
    setError(null);
    setInfoMessage(null);
    setDialogState({ isOpen: false });
  };

  const submitAuth = async () => {
    setError(null);
    setInfoMessage(null);

    if (!email.trim() || !password) {
      setError("Please enter both email and password.");
      return;
    }

    setLoading(true);
    try {
      const supabase = await getSupabaseClient();
      if (!supabase) {
        setError(
          "Supabase is not configured. Please set SUPABASE_URL and SUPABASE_ANON_KEY.",
        );
        return;
      }

      if (mode === "signin") {
        const { data, error: signInError } =
          await supabase.auth.signInWithPassword({
            email: email.trim(),
            password,
          });
        if (signInError) {
          setError(signInError.message);
          return;
        }
        if (data.session) {
          setStorageConfig({ type: "default" });
          handleClose();
        }
      } else {
        const { data, error: signUpError } = await supabase.auth.signUp({
          email: email.trim(),
          password,
          options: {
            data: fullName.trim() ? { full_name: fullName.trim() } : undefined,
            emailRedirectTo: window.location.origin,
          },
        });
        if (signUpError) {
          setError(signUpError.message);
          return;
        }
        if (data.session) {
          setStorageConfig({ type: "default" });
          handleClose();
        } else {
          setInfoMessage(
            "Account created! Check your email inbox to confirm your address, then sign in.",
          );
          setMode("signin");
        }
      }
    } catch (err: any) {
      setError(err?.message || "Authentication failed.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog
      size="small"
      onCloseRequest={handleClose}
      title={mode === "signin" ? "Sign In" : "Create Account"}
    >
      <form
        onSubmit={(e) => {
          e.preventDefault();
          submitAuth();
        }}
        style={{ display: "flex", flexDirection: "column", gap: "0.875rem" }}
      >
        <button type="submit" style={{ display: "none" }} />
        {mode === "signup" && (
          <div className="ExcTextField ExcTextField--fullWidth">
            <div className="ExcTextField__label">Name (optional)</div>
            <div className="ExcTextField__input">
              <input
                type="text"
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                placeholder="Your name"
                autoComplete="name"
              />
            </div>
          </div>
        )}

        <div className="ExcTextField ExcTextField--fullWidth">
          <div className="ExcTextField__label">Email</div>
          <div className="ExcTextField__input">
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
              autoComplete="email"
              required
            />
          </div>
        </div>

        <div className="ExcTextField ExcTextField--fullWidth">
          <div className="ExcTextField__label">Password</div>
          <div className="ExcTextField__input">
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
              autoComplete={
                mode === "signin" ? "current-password" : "new-password"
              }
              required
              minLength={6}
            />
          </div>
        </div>

        {error && (
          <div
            style={{
              color: "var(--color-danger, #db3b3b)",
              fontSize: "0.875rem",
            }}
          >
            {error}
          </div>
        )}

        {infoMessage && (
          <div
            style={{
              color: "var(--color-primary, #6965db)",
              fontSize: "0.875rem",
            }}
          >
            {infoMessage}
          </div>
        )}

        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            gap: "0.5rem",
            marginTop: "0.25rem",
          }}
        >
          <button
            type="button"
            onClick={() => {
              setError(null);
              setInfoMessage(null);
              setMode(mode === "signin" ? "signup" : "signin");
            }}
            style={{
              background: "none",
              border: "none",
              color: "var(--color-primary)",
              cursor: "pointer",
              padding: 0,
              fontSize: "0.875rem",
            }}
          >
            {mode === "signin"
              ? "Need an account? Sign up"
              : "Already have an account? Sign in"}
          </button>

          <FilledButton
            color="primary"
            label={
              loading
                ? "Please wait..."
                : mode === "signin"
                ? "Sign In"
                : "Sign Up"
            }
            onClick={submitAuth}
          />
        </div>
      </form>
    </Dialog>
  );
};
