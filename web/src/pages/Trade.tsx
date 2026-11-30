import { useEffect, useMemo, useState } from "react";
import { ApiError, api, COIN_NAME, SYMBOLS, type Book, type Level, type Ticker, type Trade } from "../api";
import { useAuth } from "../auth";

export function TradePage() {
  const auth = useAuth();
  const [symbol, setSymbol] = useState("ETH-USDT");
  const [book, setBook] = useState<Book | null>(null);
  const [trades, setTrades] = useState<Trade[]>([]);
  const [ticker, setTicker] = useState<Ticker | null>(null);
  const [side, setSide] = useState<"BUY" | "SELL">("BUY");
  const [type, setType] = useState<"LIMIT" | "MARKET">("LIMIT");
  const [price, setPrice] = useState("");
  const [quantity, setQuantity] = useState("0.01");
  const [message, setMessage] = useState("");

  useEffect(() => {
    let stop = false;
    const load = () => {
      api<Book>(`/api/market/snapshot?symbol=${symbol}&depth=12`).then((value) => { if (!stop) setBook(value); }).catch(() => {});
      api<Trade[]>(`/api/market/trades?symbol=${symbol}&limit=16`).then((value) => { if (!stop) setTrades(value); }).catch(() => {});
      api<Ticker[]>(`/api/market/tickers?symbols=${symbol}`).then((value) => { if (!stop) setTicker(value[0] ?? null); }).catch(() => {});
    };
    load();
    const timer = window.setInterval(load, 2000);
    return () => { stop = true; window.clearInterval(timer); };
  }, [symbol]);

  const [base, quote] = symbol.split("-");
  const asks = useMemo(() => withTotal([...(book?.asks ?? [])].reverse()), [book]);
  const bids = useMemo(() => withTotal(book?.bids ?? []), [book]);
  const maxQty = Math.max(1, ...asks.map((level) => Number(level.quantity)), ...bids.map((level) => Number(level.quantity)));
  const up = (ticker?.changePercent ?? 0) >= 0;
  const mark = ticker?.lastPrice ?? Number(book?.bids[0]?.price ?? book?.asks[0]?.price);

  const submit = async () => {
    setMessage("");
    try {
      const limitPrice = plain(price);
      if (type === "LIMIT" && !limitPrice) {
        setMessage("价格是空的。点一档盘口，或把数字打进价格框。");
        return;
      }
      const body: Record<string, string> = { symbol, side, type, quantity: plain(quantity) };
      if (type === "LIMIT") body.price = limitPrice;
      await api("/api/orders", { method: "POST", token: auth.token, body });
      setMessage("委托已提交");
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "下单失败");
    }
  };

  return (
    <main className="desk">
      <section className="quote">
        <div className="pairs">
          {SYMBOLS.map((item) => (
            <button key={item} type="button" className={item === symbol ? "pair on" : "pair"} onClick={() => setSymbol(item)}>
              <span>{item.replace("-", "/")}</span>
              <small>{COIN_NAME[item.split("-")[0]]}</small>
            </button>
          ))}
        </div>
        <div className="quote-main">
          <div>
            <div className="pair-name">{base}<span>/{quote}</span></div>
            <div className="pair-src">{COIN_NAME[base]} / {COIN_NAME[quote]} · {ticker ? "OKX 现货" : "本机订单簿"}</div>
          </div>
          <div className={ticker ? (up ? "px up" : "px down") : "px"}>{Number.isFinite(mark) ? formatNum(mark) : "—"}</div>
          <div className={ticker ? (up ? "chg up" : "chg down") : "chg"}>{ticker ? `${up ? "+" : ""}${ticker.changePercent.toFixed(2)}%` : ""}</div>
          <dl className="stats">
            <div><dt>24h 高</dt><dd>{ticker ? formatNum(ticker.high24h) : "—"}</dd></div>
            <div><dt>24h 低</dt><dd>{ticker ? formatNum(ticker.low24h) : "—"}</dd></div>
            <div><dt>24h 量</dt><dd>{ticker?.volumeBase != null ? formatNum(ticker.volumeBase) : "—"}</dd></div>
          </dl>
        </div>
      </section>
      <section className="book">
        <h2 className="pane-title">盘口</h2>
        <header className="cols dim"><span>价格</span><span>数量</span><span>累计</span></header>
        <div className="ladder">
          <div className="asks">
            {asks.map((level) => <Row key={`a-${level.price}`} level={level} side="ask" max={maxQty} onPick={setPrice} />)}
          </div>
          <div className="mid">
            <strong className={ticker ? (up ? "up" : "down") : ""}>{Number.isFinite(mark) ? formatNum(mark) : "—"}</strong>
            <span>{quote}</span>
          </div>
          <div className="bids">
            {bids.map((level) => <Row key={`b-${level.price}`} level={level} side="bid" max={maxQty} onPick={setPrice} />)}
          </div>
          {book && asks.length === 0 && bids.length === 0 && <p className="muted">盘口还是空的。做市约每 15 秒挂一轮。</p>}
        </div>
      </section>
      <section className="tape">
        <h2 className="pane-title">最新成交</h2>
        <header className="cols dim"><span>价格</span><span>数量</span><span>时间</span></header>
        {trades.length === 0 && <p className="muted">还没有成交</p>}
        {trades.map((trade) => (
          <div key={trade.tradeId} className="cols">
            <span className={trade.side === "BUY" ? "up" : "down"}>{trim(trade.price)}</span>
            <span>{trim(trade.quantity)}</span>
            <span className="dim">{trade.tradedAt?.slice(11, 19)}</span>
          </div>
        ))}
      </section>
      <form className="ticket" onSubmit={(event) => { event.preventDefault(); void submit(); }}>
        <h2 className="pane-title">下单</h2>
        <div className="switch">
          <button type="button" className={side === "BUY" ? "on buy" : ""} onClick={() => setSide("BUY")}>买入</button>
          <button type="button" className={side === "SELL" ? "on sell" : ""} onClick={() => setSide("SELL")}>卖出</button>
        </div>
        <div className="types">
          <button type="button" className={type === "LIMIT" ? "on" : ""} onClick={() => setType("LIMIT")}>限价</button>
          <button type="button" className={type === "MARKET" ? "on" : ""} onClick={() => setType("MARKET")}>市价</button>
        </div>
        {type === "LIMIT" && (
          <label>价格 ({quote})
            <input value={price} onChange={(event) => setPrice(plain(event.target.value))} placeholder="点盘口填入" />
          </label>
        )}
        <label>数量 ({base})
          <input value={quantity} onChange={(event) => setQuantity(event.target.value)} />
        </label>
        <button type="submit" className={side === "BUY" ? "submit buy" : "submit sell"} disabled={!auth.token}>
          {auth.token ? `${side === "BUY" ? "买入" : "卖出"} ${base}` : "登录后下单"}
        </button>
        {message && <p className={message === "委托已提交" ? "ok" : "error"}>{message}</p>}
      </form>
    </main>
  );
}

function Row({ level, side, max, onPick }: { level: Level & { total: string }; side: "ask" | "bid"; max: number; onPick: (price: string) => void }) {
  const width = Math.min(100, (Number(level.quantity) / max) * 100);
  return (
    <button type="button" className={`cols depth ${side}`} style={{ ["--w" as string]: `${width}%` }} onClick={() => onPick(level.price)}>
      <span>{trim(level.price)}</span>
      <span>{trim(level.quantity)}</span>
      <span>{trim(level.total)}</span>
    </button>
  );
}

function withTotal(levels: Level[]) {
  let total = 0;
  return levels.map((level) => {
    total += Number(level.quantity);
    return { ...level, total: String(total) };
  });
}

function plain(value: string) {
  return value.replace(/,/g, "").trim();
}

function trim(value: string) {
  const number = Number(value);
  if (!Number.isFinite(number)) return value;
  return number.toLocaleString("en-US", { maximumFractionDigits: 8 });
}

function formatNum(value: number) {
  return value.toLocaleString("en-US", { maximumFractionDigits: 2 });
}
