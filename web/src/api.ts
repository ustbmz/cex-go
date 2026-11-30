export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function api<T>(path: string, options?: { method?: string; body?: unknown; token?: string | null }): Promise<T> {
  const headers: Record<string, string> = {};
  if (options?.body !== undefined) headers["Content-Type"] = "application/json";
  if (options?.token) headers.Authorization = `Bearer ${options.token}`;
  const response = await fetch(path, {
    method: options?.method ?? "GET",
    headers,
    body: options?.body !== undefined ? JSON.stringify(options.body) : undefined,
  });
  const text = await response.text();
  const payload = text ? JSON.parse(text) : null;
  if (!response.ok) {
    throw new ApiError(response.status, payload?.code ?? "HTTP_ERROR", payload?.message ?? response.statusText);
  }
  return payload as T;
}

export const SYMBOLS = ["BTC-USDT", "ETH-USDT", "SOL-USDT", "TRX-USDT", "LINK-USDT", "USDC-USDT"];

export const COIN_NAME: Record<string, string> = {
  BTC: "比特币",
  ETH: "以太坊",
  SOL: "索拉纳",
  TRX: "波场",
  LINK: "链环",
  USDC: "美元币",
  USDT: "泰达币",
};

export type Level = { price: string; quantity: string };
export type Book = { symbol: string; bids: Level[]; asks: Level[] };
export type Trade = { tradeId: number; symbol: string; side: string; price: string; quantity: string; tradedAt: string };
export type Ticker = {
  symbol: string;
  lastPrice: number;
  changePercent: number;
  high24h: number;
  low24h: number;
  volumeBase?: number;
  source: string;
};
export type SpotOrder = {
  orderId: number;
  clientOrderId: string;
  symbol: string;
  side: string;
  type: string;
  price: string | null;
  quantity: string;
  filledQuantity: string;
  remainingQuantity: string;
  status: string;
};
export type ChainWallet = { chain: string; address: string };
export type WalletAsset = {
  asset: string;
  chain?: string;
  network?: string;
  available: string;
  frozen: string;
  address?: string;
  label?: string;
};
export type WalletOverview = { assets?: WalletAsset[]; balances?: WalletAsset[]; chainWallets: ChainWallet[] };
export type PerpContract = { symbol: string; markPrice?: string; maxLeverage?: number; status?: string; error?: string };
export type PerpPosition = {
  symbol: string;
  side: string;
  quantity: string;
  unrealizedPnl: string;
  averageEntryPrice?: string;
  markPrice?: string;
  leverage?: string;
  liquidationPrice?: string;
};
export type PerpAccount = { availableBalance: string; equity: string; positions?: PerpPosition[] };
export type BridgeRoute = { sourceChain: string; destinationChain: string; asset: string };
