import { createClient, type SupabaseClient } from "@supabase/supabase-js";
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api } from "./api";

const TOKEN_KEY = "cex.token";

type AuthConfig = { supabaseUrl: string; publishableKey: string };

type AuthValue = {
  token: string | null;
  config: AuthConfig | null;
  userLabel: string;
  setToken: (token: string) => void;
  logout: () => void;
  loginWithGitHub: () => Promise<void>;
};

const AuthContext = createContext<AuthValue | null>(null);

function readToken() {
  const token = sessionStorage.getItem(TOKEN_KEY);
  if (!token || token.split(".").length < 3) {
    sessionStorage.removeItem(TOKEN_KEY);
    sessionStorage.removeItem("cex.address");
    return null;
  }
  return token;
}

function labelFromToken(token: string | null) {
  if (!token) return "";
  try {
    const part = token.split(".")[1]?.replace(/-/g, "+").replace(/_/g, "/");
    if (!part) return "已登录";
    const json = JSON.parse(atob(part.padEnd(Math.ceil(part.length / 4) * 4, "="))) as { sub?: string; email?: string };
    return json.email || (json.sub ? json.sub.slice(0, 8) : "已登录");
  } catch {
    return "已登录";
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [token, setTokenState] = useState<string | null>(readToken);
  const [config, setConfig] = useState<AuthConfig | null>(null);

  useEffect(() => {
    api<AuthConfig>("/api/auth/config")
      .then((value) => {
        if (value.supabaseUrl && value.publishableKey) setConfig(value);
      })
      .catch(() => setConfig(null));
  }, []);

  useEffect(() => {
    const code = new URLSearchParams(window.location.search).get("code");
    if (!code || !config) return;
    const client = createClient(config.supabaseUrl, config.publishableKey);
    client.auth.exchangeCodeForSession(code).then(({ data, error }) => {
      if (!error && data.session?.access_token) {
        sessionStorage.setItem(TOKEN_KEY, data.session.access_token);
        setTokenState(data.session.access_token);
        window.history.replaceState({}, "", "/trade");
      }
    });
  }, [config]);

  const value = useMemo<AuthValue>(() => {
    const setToken = (next: string) => {
      const trimmed = next.trim();
      sessionStorage.setItem(TOKEN_KEY, trimmed);
      setTokenState(trimmed);
    };
    const logout = () => {
      sessionStorage.removeItem(TOKEN_KEY);
      setTokenState(null);
    };
    const loginWithGitHub = async () => {
      if (!config) throw new Error("未配置 Supabase");
      const client: SupabaseClient = createClient(config.supabaseUrl, config.publishableKey, {
        auth: { flowType: "pkce", detectSessionInUrl: false },
      });
      const { error } = await client.auth.signInWithOAuth({
        provider: "github",
        options: { redirectTo: `${window.location.origin}/auth/callback` },
      });
      if (error) throw error;
    };
    return { token, config, userLabel: labelFromToken(token), setToken, logout, loginWithGitHub };
  }, [token, config]);

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const value = useContext(AuthContext);
  if (!value) throw new Error("AuthProvider missing");
  return value;
}
