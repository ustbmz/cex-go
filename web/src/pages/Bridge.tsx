import { useEffect, useState } from "react";
import { ApiError, api, type BridgeRoute } from "../api";
import { useAuth } from "../auth";

export function BridgePage() {
  const auth = useAuth();
  const [routes, setRoutes] = useState<BridgeRoute[]>([]);
  const [amount, setAmount] = useState("10");
  const [message, setMessage] = useState("");

  useEffect(() => {
    api<BridgeRoute[]>("/api/bridge/routes").then(setRoutes).catch(() => setRoutes([]));
  }, []);

  if (!auth.token) return <main className="page"><p>登录后查看跨链路径。划转只改站内 YTUSDT 余额，不发送链上交易。</p></main>;

  const quote = async (route: BridgeRoute) => {
    setMessage("");
    try {
      const result = await api<Record<string, unknown>>("/api/bridge/quote", {
        method: "POST",
        token: auth.token,
        body: { ...route, amount },
      });
      setMessage(JSON.stringify(result));
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "报价失败");
    }
  };

  return (
    <main className="page">
      <h1>跨链</h1>
      <p className="muted">这里只改站内 YTUSDT 账本，不发送 LayerZero 交易。链上合约在 contracts/layerzero-oft。</p>
      <label>数量 <input value={amount} onChange={(event) => setAmount(event.target.value)} /></label>
      {routes.map((route) => (
        <p key={`${route.sourceChain}-${route.destinationChain}`}>
          {route.sourceChain} → {route.destinationChain} {route.asset}
          <button type="button" onClick={() => quote(route)}>报价</button>
        </p>
      ))}
      {routes.length === 0 && <p className="muted">还没有路径。</p>}
      {message && <p>{message}</p>}
    </main>
  );
}
