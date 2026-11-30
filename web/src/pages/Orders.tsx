import { useEffect, useState } from "react";
import { ApiError, api, type SpotOrder } from "../api";
import { useAuth } from "../auth";

export function OrdersPage() {
  const auth = useAuth();
  const [orders, setOrders] = useState<SpotOrder[]>([]);
  const [message, setMessage] = useState("");

  const load = () => {
    if (!auth.token) return;
    api<SpotOrder[]>("/api/orders?state=ALL", { token: auth.token }).then(setOrders).catch(() => setOrders([]));
  };

  useEffect(load, [auth.token]);

  if (!auth.token) return <main className="page"><p>登录后查看订单。</p></main>;

  const cancel = async (order: SpotOrder) => {
    setMessage("");
    try {
      await api(`/api/orders/${order.orderId}/cancel?symbol=${order.symbol}`, { method: "POST", token: auth.token });
      setMessage("已撤单");
      load();
    } catch (error) {
      setMessage(error instanceof ApiError ? error.message : "撤单失败");
    }
  };

  return (
    <main className="page">
      <h1>订单</h1>
      <table>
        <thead><tr><th>交易对</th><th>方向</th><th>类型</th><th>价格</th><th>数量</th><th>已成交</th><th>状态</th><th></th></tr></thead>
        <tbody>
          {orders.map((order) => (
            <tr key={order.orderId}>
              <td>{order.symbol}</td>
              <td className={order.side === "BUY" ? "up" : "down"}>{order.side}</td>
              <td>{order.type}</td>
              <td>{order.price ?? "市价"}</td>
              <td>{order.quantity}</td>
              <td>{order.filledQuantity}</td>
              <td>{order.status}</td>
              <td>
                {(order.status === "NEW" || order.status === "PARTIALLY_FILLED") && (
                  <button type="button" onClick={() => cancel(order)}>撤单</button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {orders.length === 0 && <p className="muted">还没有订单。</p>}
      {message && <p className={message === "已撤单" ? "ok" : "error"}>{message}</p>}
    </main>
  );
}
