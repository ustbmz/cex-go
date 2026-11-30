create table if not exists market_maker_config (
    id bigserial primary key,
    market_maker_id text not null unique,
    name text not null,
    status text not null default 'ACTIVE',
    api_type text not null default 'MOCK',
    base_url text,
    weight integer not null default 100,
    max_order_quantity numeric(38, 18),
    max_daily_notional numeric(38, 18),
    timeout_ms integer not null default 500,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    check (status in ('ACTIVE', 'DISABLED', 'UNHEALTHY')),
    check (api_type in ('MOCK', 'REST', 'WEBSOCKET', 'FIX')),
    check (weight > 0),
    check (timeout_ms > 0),
    check (max_order_quantity is null or max_order_quantity > 0),
    check (max_daily_notional is null or max_daily_notional > 0)
);

comment on table market_maker_config is
    'External market maker configuration. It controls whether a maker can receive residual order flow after internal matching.';
comment on column market_maker_config.market_maker_id is
    'Stable business id such as MM-A or mock-mm. It appears in WAL, audit logs, and RabbitMQ events.';
comment on column market_maker_config.api_type is
    'Integration style: MOCK for teaching, REST/RFQ, WEBSOCKET quote stream, or FIX in later production versions.';
comment on column market_maker_config.max_order_quantity is
    'Single-route quantity cap used by risk checks before sending an external order.';

create table if not exists market_maker_quotes (
    id bigserial primary key,
    market_maker_id text not null references market_maker_config(market_maker_id),
    symbol text not null,
    side text not null,
    price numeric(38, 18) not null,
    quantity numeric(38, 18) not null,
    quote_seq bigint not null,
    quote_time timestamptz not null,
    expire_at timestamptz not null,
    created_at timestamptz not null default now(),
    unique(market_maker_id, symbol, side, quote_seq),
    check (side in ('BUY', 'SELL')),
    check (price > 0),
    check (quantity > 0),
    check (expire_at > quote_time)
);

comment on table market_maker_quotes is
    'Market maker quote snapshots. They are kept separate from the internal order book because external quotes can expire or reject.';
comment on column market_maker_quotes.side is
    'Maker side. User BUY consumes maker SELL quotes; user SELL consumes maker BUY quotes.';
comment on column market_maker_quotes.quote_seq is
    'Maker quote sequence used to bind route decisions to a specific quote and prevent stale-price replay.';

create index if not exists idx_mm_quotes_symbol_side
    on market_maker_quotes(symbol, side, price);

create index if not exists idx_mm_quotes_expire_at
    on market_maker_quotes(expire_at);

create table if not exists external_orders (
    id bigserial primary key,
    order_id bigint not null,
    user_id text not null,
    symbol text not null,
    market_maker_id text not null references market_maker_config(market_maker_id),
    client_request_id text not null unique,
    external_order_id text,
    side text not null,
    price numeric(38, 18) not null,
    quantity numeric(38, 18) not null,
    filled_quantity numeric(38, 18) not null default 0,
    average_fill_price numeric(38, 18),
    status text not null,
    reject_code text,
    reject_reason text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    check (side in ('BUY', 'SELL')),
    check (status in ('ROUTING', 'FILLED', 'PARTIALLY_FILLED', 'REJECTED', 'TIMEOUT', 'CANCELED')),
    check (price > 0),
    check (quantity > 0),
    check (filled_quantity >= 0),
    check (filled_quantity <= quantity),
    check (average_fill_price is null or average_fill_price > 0)
);

comment on table external_orders is
    'External order state sent to market makers. client_request_id is the idempotency key used across WAL, DB, and maker APIs.';
comment on column external_orders.client_request_id is
    'Idempotency key, e.g. BTCUSDT_888_10003. Never send a different external request for the same residual fill.';
comment on column external_orders.status is
    'ROUTING means sent or about to be sent; TIMEOUT means final state is unknown and must be queried later.';

create index if not exists idx_external_orders_order_id
    on external_orders(order_id);

create index if not exists idx_external_orders_mm
    on external_orders(market_maker_id, created_at desc);

create index if not exists idx_external_orders_status
    on external_orders(status, updated_at);

create table if not exists external_trades (
    id bigserial primary key,
    trade_id bigserial unique,
    order_id bigint not null,
    external_order_id text,
    market_maker_id text not null references market_maker_config(market_maker_id),
    symbol text not null,
    side text not null,
    price numeric(38, 18) not null,
    quantity numeric(38, 18) not null,
    fee numeric(38, 18) not null default 0,
    fee_asset text,
    created_at timestamptz not null default now(),
    check (side in ('BUY', 'SELL')),
    check (price > 0),
    check (quantity > 0),
    check (fee >= 0)
);

comment on table external_trades is
    'Confirmed market maker fills. These rows should be treated like real trades for asset settlement and audit.';
comment on column external_trades.external_order_id is
    'Maker-side order id. It can be null only when the maker protocol does not return one.';

create index if not exists idx_external_trades_order_id
    on external_trades(order_id);

create index if not exists idx_external_trades_symbol
    on external_trades(symbol, created_at desc);

create table if not exists market_maker_audit_logs (
    id bigserial primary key,
    market_maker_id text,
    order_id bigint,
    client_request_id text,
    event_type text not null,
    request_payload jsonb,
    response_payload jsonb,
    error_message text,
    latency_ms bigint,
    created_at timestamptz not null default now()
);

comment on table market_maker_audit_logs is
    'Audit trail for every external route/fill/reject/timeout/health event. It is intentionally verbose for teaching and debugging.';
comment on column market_maker_audit_logs.latency_ms is
    'Observed maker latency. Router scoring can later use this for latency penalty.';

create index if not exists idx_mm_audit_order_id
    on market_maker_audit_logs(order_id);

create index if not exists idx_mm_audit_created_at
    on market_maker_audit_logs(created_at desc);
