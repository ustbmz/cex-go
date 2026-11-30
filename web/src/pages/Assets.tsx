import { useEffect, useState } from "react";
import { ApiError, api, COIN_NAME, type WalletOverview } from "../api";
import { useAuth } from "../auth";

const CHAIN_LABEL: Record<string, string> = {
  EVM: "以太坊",
  ETHEREUM: "以太坊",
  SOLANA: "Solana",
  TRON: "波场",
};

export function AssetsPage({ chain }: { chain: string }) {
  const auth = useAuth();
  const [overview, setOverview] = useState<WalletOverview | null>(null);
  const [asset, setAsset] = useState(chain === "SOLANA" ? "SOL" : chain === "TRON" ? "TRX" : "USDT");
  const [amount, setAmount] = useState("100");
  const [message, setMessage] = useState("");
  const [copied, setCopied] = useState("");
  const [busy, setBusy] = useState<"boot" | "sim" | null>(null);

  const load = () => {
    if (!auth.token) return;
    api<WalletOverview>("/api/assets/wallets", { token: auth.token })
      .then(setOverview)
      .catch((error: unknown) => {
        setOverview(null);
        setMessage(error instanceof ApiError ? error.message : "资产加载失败");
      });
  };

  useEffect(load, [auth.token]);

  const title = chain === "SOLANA" ? "Solana" : chain === "TRON" ? "Tron" : "资产";
  const network = chain === "SOLANA" ? "DEVNET" : chain === "TRON" ? "NILE" : "SEPOLIA";
  const depositChain = chain === "SOLANA" ? "SOLANA" : chain === "TRON" ? "TRON" : "EVM";

  if (!auth.token) {
    return (
      <main className="assets">
        <header className="assets-head">
          <div>
            <h1>{title}</h1>
            <p className="muted">登录后查看充值地址和余额。</p>
          </div>
        </header>
      </main>
    );
  }

  const balances = overview?.assets ?? overview?.balances ?? [];
  const wallets = overview?.chainWallets ?? [];

  const bootstrap = async () => {
    setMessage("");
    setBusy("boot");
    try {
      await api("/api/assets/wallets/bootstrap", { method: "POST", token: auth.token });
      load();
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "生成地址失败");
    } finally {
      setBusy(null);
    }
  };

  const simulate = async () => {
    setMessage("");
    setBusy("sim");
    try {
      await api("/api/assets/deposits/simulate", {
        method: "POST",
        token: auth.token,
        body: { asset, chain: depositChain, network, amount, txHash: `sim-${Date.now()}`, confirmations: 12 },
      });
      setMessage("已记入账本");
      load();
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "充值失败");
    } finally {
      setBusy(null);
    }
  };

  const copy = (address: string) => {
    const mark = () => {
      setMessage("");
      setCopied(address);
      window.setTimeout(() => setCopied((current) => (current === address ? "" : current)), 1200);
    };
    const area = document.createElement("textarea");
    area.value = address;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.left = "-9999px";
    document.body.appendChild(area);
    area.select();
    const legacy = document.execCommand("copy");
    area.remove();
    const writer = navigator.clipboard?.writeText(address);
    if (writer) {
      writer.then(mark).catch(() => (legacy ? mark() : setMessage("复制失败")));
      return;
    }
    if (legacy) mark();
    else setMessage("复制失败");
  };

  return (
    <main className="assets">
      <header className="assets-head">
        <div>
          <h1>{title}</h1>
          <p className="muted">站内账本。模拟充值记到 {depositChain} · {network}，不发送链上交易。</p>
        </div>
        <button type="button" className="ghost" disabled={busy === "boot"} onClick={() => void bootstrap()}>
          {busy === "boot" ? "生成中" : "生成充值地址"}
        </button>
      </header>
      <div className="assets-board">
        <section className="balances">
          <h2>余额</h2>
          {balances.length > 0 && (
            <div className="bal-head">
              <span>资产</span>
              <span>可用</span>
              <span>冻结</span>
            </div>
          )}
          {balances.map((item) => (
            <div key={`${item.asset}-${item.chain ?? ""}-${item.network ?? ""}`} className="bal-row">
              <div className="coin">
                <b>{item.asset}</b>
                <span>{[COIN_NAME[item.asset] ?? item.asset, item.label].filter(Boolean).join(" · ")}</span>
              </div>
              <span className="bal-num">{item.available}</span>
              <span className="bal-num dim">{item.frozen}</span>
            </div>
          ))}
          {balances.length === 0 && <p className="muted empty">还没有余额。</p>}
        </section>
        <section className="addresses">
          <h2>充值地址</h2>
          {wallets.map((item) => (
            <div key={item.chain} className="addr-row">
              <span className="chain-tag">{CHAIN_LABEL[item.chain] ?? item.chain}</span>
              <code title={item.address}>{item.address}</code>
              <button type="button" className="copy" onClick={() => void copy(item.address)}>
                {copied === item.address ? "已复制" : "复制"}
              </button>
            </div>
          ))}
          {wallets.length === 0 && <p className="muted empty">还没有地址。点右上角生成。</p>}
        </section>
        <form
          className="deposit"
          onSubmit={(event) => {
            event.preventDefault();
            void simulate();
          }}
        >
          <h2>模拟充值</h2>
          <p className="muted">直接改站内账本，不发送链上交易。</p>
          <label>
            资产
            <input value={asset} onChange={(event) => setAsset(event.target.value)} />
          </label>
          <label>
            数量
            <input value={amount} onChange={(event) => setAmount(event.target.value)} />
          </label>
          <button type="submit" className="submit" disabled={busy === "sim"}>
            {busy === "sim" ? "记账中" : "记入账本"}
          </button>
          {message && <p className={message === "已记入账本" ? "ok" : "error"}>{message}</p>}
        </form>
      </div>
    </main>
  );
}
