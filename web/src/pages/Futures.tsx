import { useEffect, useState } from "react";
import { ApiError, api, COIN_NAME, type PerpAccount, type PerpContract, type PerpPosition } from "../api";
import { useAuth } from "../auth";

const STATUS_LABEL: Record<string, string> = { ACTIVE: "交易中" };

export function FuturesPage() {
  const auth = useAuth();
  const [contracts, setContracts] = useState<PerpContract[]>([]);
  const [account, setAccount] = useState<PerpAccount | null>(null);
  const [symbol, setSymbol] = useState("BTC-USDT-SWAP");
  const [quantity, setQuantity] = useState("0.01");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api<PerpContract[]>("/api/perpetual/contracts").then(setContracts).catch(() => setContracts([]));
  }, []);

  useEffect(() => {
    if (!auth.token) return;
    api<PerpAccount>("/api/perpetual/account", { token: auth.token }).then(setAccount).catch(() => setAccount(null));
  }, [auth.token]);

  const selected = contracts.find((item) => item.symbol === symbol);
  const positions = account?.positions ?? [];

  const open = async (side: "BUY" | "SELL") => {
    setMessage("");
    setBusy(true);
    try {
      await api("/api/perpetual/orders", {
        method: "POST",
        token: auth.token,
        body: { symbol, side, positionAction: "OPEN", type: "MARKET", timeInForce: "IOC", quantity: Number(quantity), leverage: 5 },
      });
      setMessage("委托已提交");
      const next = await api<PerpAccount>("/api/perpetual/account", { token: auth.token });
      setAccount(next);
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "下单失败");
    } finally {
      setBusy(false);
    }
  };

  const close = async (position: PerpPosition) => {
    const side = position.side === "LONG" || position.side === "BUY" ? "SELL" : "BUY";
    setMessage("");
    setBusy(true);
    try {
      await api("/api/perpetual/orders", {
        method: "POST",
        token: auth.token,
        body: {
          symbol: position.symbol,
          side,
          positionAction: "CLOSE",
          type: "MARKET",
          timeInForce: "IOC",
          quantity: Number(position.quantity),
          leverage: Number(position.leverage) || 5,
        },
      });
      setMessage("已平仓");
      const next = await api<PerpAccount>("/api/perpetual/account", { token: auth.token });
      setAccount(next);
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "平仓失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="perp">
      <header className="perp-head">
        <div>
          <h1>永续</h1>
          <p className="muted">模拟账户。市价开仓，杠杆 5 倍，不扣现货余额。</p>
        </div>
        {account && (
          <dl className="perp-stats">
            <div><dt>可用</dt><dd>{account.availableBalance}</dd></div>
            <div><dt>权益</dt><dd>{account.equity}</dd></div>
          </dl>
        )}
      </header>
      <div className="perp-board">
        <section className="contracts">
          <h2>合约</h2>
          <div className="perp-cols dim"><span></span><span>标记价</span><span>最大杠杆</span><span>状态</span></div>
          {contracts.map((item) => (
            <button
              key={item.symbol}
              type="button"
              className={item.symbol === symbol ? "perp-row on" : "perp-row"}
              onClick={() => setSymbol(item.symbol)}
            >
              <span className="coin">
                <b>{item.symbol.replace("-SWAP", "")}</b>
                <span>{COIN_NAME[item.symbol.split("-")[0]] ?? item.symbol}</span>
              </span>
              <span className="perp-num">{item.markPrice ?? item.error ?? "—"}</span>
              <span className="perp-num dim">{item.maxLeverage ?? "—"}</span>
              <span className={item.status === "ACTIVE" ? "up" : "dim"}>{item.status ? STATUS_LABEL[item.status] ?? item.status : "—"}</span>
            </button>
          ))}
          {contracts.length === 0 && <p className="muted empty">还没有合约。</p>}
        </section>
        <form
          className="perp-ticket"
          onSubmit={(event) => {
            event.preventDefault();
          }}
        >
          <h2>开仓</h2>
          <p className="perp-pick">{selected ? `${COIN_NAME[symbol.split("-")[0]] ?? symbol} · ${selected.markPrice ?? "—"}` : symbol}</p>
          <label>
            数量
            <input value={quantity} onChange={(event) => setQuantity(event.target.value)} />
          </label>
          <div className="perp-actions">
            <button type="button" className="open-long" disabled={!auth.token || busy} onClick={() => void open("BUY")}>
              {auth.token ? "开多" : "登录后开仓"}
            </button>
            <button type="button" className="open-short" disabled={!auth.token || busy} onClick={() => void open("SELL")}>
              {auth.token ? "开空" : "登录后开仓"}
            </button>
          </div>
          {message && <p className={message === "委托已提交" ? "ok" : "error"}>{message}</p>}
        </form>
      </div>
      <section className="positions">
        <h2>持仓{positions.length > 0 ? ` · ${positions.length}` : ""}</h2>
        {positions.length > 0 && (
          <div className="pos-cols dim"><span>合约</span><span>方向</span><span>数量</span><span>开仓价</span><span>未实现盈亏</span><span></span></div>
        )}
        {positions.map((position) => (
          <Position key={`${position.symbol}-${position.side}`} position={position} busy={busy} onClose={() => void close(position)} />
        ))}
        {positions.length === 0 && <p className="muted empty">还没有持仓。</p>}
        {message && <p className={message === "委托已提交" || message === "已平仓" ? "ok" : "error"}>{message}</p>}
      </section>
    </main>
  );
}

function Position({ position, busy, onClose }: { position: PerpPosition; busy: boolean; onClose: () => void }) {
  const pnl = Number(position.unrealizedPnl);
  const pnlClass = Number.isFinite(pnl) ? (pnl > 0 ? "up" : pnl < 0 ? "down" : "") : "";
  const side = position.side === "LONG" || position.side === "BUY" ? "多" : position.side === "SHORT" || position.side === "SELL" ? "空" : position.side;
  return (
    <div className="pos-row">
      <span className="coin">
        <b>{position.symbol.replace("-SWAP", "")}</b>
        <span>{COIN_NAME[position.symbol.split("-")[0]] ?? ""}</span>
      </span>
      <span className={side === "多" ? "side-pill long" : side === "空" ? "side-pill short" : "side-pill"}>{side}</span>
      <span className="perp-num">{position.quantity}</span>
      <span className="perp-num dim">{position.averageEntryPrice ?? "—"}</span>
      <span className={`perp-num ${pnlClass}`}>{position.unrealizedPnl}</span>
      <button type="button" className="close-pos" disabled={busy} onClick={onClose}>平仓</button>
    </div>
  );
}
