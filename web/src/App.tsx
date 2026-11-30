import { NavLink, Route, Routes } from "react-router-dom";
import { useState } from "react";
import { useAuth } from "./auth";
import { AssetsPage } from "./pages/Assets";
import { BridgePage } from "./pages/Bridge";
import { FuturesPage } from "./pages/Futures";
import { OrdersPage } from "./pages/Orders";
import { TradePage } from "./pages/Trade";

export function App() {
  return (
    <div className="app">
      <header className="top">
        <NavLink to="/trade" className="brand">CEX</NavLink>
        <nav>
          <NavLink to="/trade">现货</NavLink>
          <NavLink to="/orders">订单</NavLink>
          <NavLink to="/assets">资产</NavLink>
          <NavLink to="/futures">永续</NavLink>
          <NavLink to="/bridge">跨链</NavLink>
        </nav>
        <Login />
      </header>
      <Routes>
        <Route path="/" element={<TradePage />} />
        <Route path="/trade" element={<TradePage />} />
        <Route path="/orders" element={<OrdersPage />} />
        <Route path="/assets" element={<AssetsPage chain="" />} />
        <Route path="/solana" element={<AssetsPage chain="SOLANA" />} />
        <Route path="/tron" element={<AssetsPage chain="TRON" />} />
        <Route path="/futures" element={<FuturesPage />} />
        <Route path="/bridge" element={<BridgePage />} />
        <Route path="/auth/callback" element={<TradePage />} />
      </Routes>
    </div>
  );
}

function Login() {
  const auth = useAuth();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState("");

  if (auth.token) {
    return (
      <div className="login">
        <span className="who">{auth.userLabel}</span>
        <button type="button" onClick={auth.logout}>退出</button>
      </div>
    );
  }

  return (
    <div className="login">
      <button type="button" onClick={() => setOpen((value) => !value)}>登录</button>
      {open && (
        <form
          className="login-panel"
          onSubmit={(event) => {
            event.preventDefault();
            setError("");
            if (!draft.trim()) return;
            auth.setToken(draft);
            setOpen(false);
          }}
        >
          <p>令牌由 Supabase 签发。可粘贴 JWT，或用 GitHub 登录。</p>
          <textarea value={draft} onChange={(event) => setDraft(event.target.value)} placeholder="Bearer 令牌" rows={4} />
          <div className="row">
            <button type="submit">使用令牌</button>
            <button
              type="button"
              disabled={!auth.config}
              onClick={() => {
                setError("");
                auth.loginWithGitHub().catch((reason: Error) => setError(reason.message));
              }}
            >
              GitHub
            </button>
          </div>
          {!auth.config && <p className="muted">未配置 Supabase，GitHub 登录不可用。</p>}
          {error && <p className="error">{error}</p>}
        </form>
      )}
    </div>
  );
}
