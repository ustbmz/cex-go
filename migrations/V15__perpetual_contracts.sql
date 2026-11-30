create table if not exists public.perpetual_contracts (
    symbol text primary key,
    underlying_asset text not null,
    quote_asset text not null default 'USDT',
    okx_instrument_id text not null unique,
    price_scale integer not null check (price_scale between 0 and 18),
    quantity_scale integer not null check (quantity_scale between 0 and 18),
    max_leverage integer not null check (max_leverage between 1 and 125),
    maintenance_margin_rate numeric(18, 10) not null check (
        maintenance_margin_rate > 0 and maintenance_margin_rate < 1
    ),
    taker_fee_rate numeric(18, 10) not null check (taker_fee_rate >= 0 and taker_fee_rate < 1),
    funding_rate numeric(18, 10) not null default 0,
    status text not null default 'ACTIVE' check (status in ('ACTIVE', 'SUSPENDED')),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists public.perpetual_accounts (
    user_id bigint primary key references public.users(user_id),
    asset text not null default 'USDT' check (asset = 'USDT'),
    wallet_balance numeric(38, 18) not null check (wallet_balance >= 0),
    available_balance numeric(38, 18) not null check (available_balance >= 0),
    locked_margin numeric(38, 18) not null default 0 check (locked_margin >= 0),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    check (wallet_balance >= available_balance + locked_margin)
);

create table if not exists public.perpetual_positions (
    position_id bigserial primary key,
    user_id bigint not null references public.users(user_id),
    symbol text not null references public.perpetual_contracts(symbol),
    side text not null check (side in ('LONG', 'SHORT')),
    quantity numeric(38, 18) not null check (quantity >= 0),
    frozen_quantity numeric(38, 18) not null default 0 check (
        frozen_quantity >= 0 and frozen_quantity <= quantity
    ),
    average_entry_price numeric(38, 18) not null check (average_entry_price > 0),
    isolated_margin numeric(38, 18) not null check (isolated_margin >= 0),
    leverage numeric(18, 8) not null check (leverage >= 1),
    realized_pnl numeric(38, 18) not null default 0,
    closed_quantity numeric(38, 18) not null default 0 check (closed_quantity >= 0),
    average_exit_price numeric(38, 18),
    last_funding_at timestamptz not null default now(),
    status text not null default 'OPEN' check (status in ('OPEN', 'CLOSED', 'LIQUIDATED')),
    opened_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    closed_at timestamptz
);

create unique index if not exists uq_perpetual_open_position
    on public.perpetual_positions(user_id, symbol, side)
    where status = 'OPEN';

create index if not exists idx_perpetual_positions_user_status
    on public.perpetual_positions(user_id, status, updated_at desc);

create table if not exists public.perpetual_orders (
    order_id bigserial primary key,
    client_order_id text not null,
    user_id bigint not null references public.users(user_id),
    symbol text not null references public.perpetual_contracts(symbol),
    side text not null check (side in ('BUY', 'SELL')),
    position_action text not null check (position_action in ('OPEN', 'CLOSE')),
    position_side text not null check (position_side in ('LONG', 'SHORT')),
    order_type text not null check (order_type in ('LIMIT', 'MARKET')),
    time_in_force text not null check (time_in_force in ('GTC', 'IOC')),
    price numeric(38, 18),
    quantity numeric(38, 18) not null check (quantity > 0),
    filled_quantity numeric(38, 18) not null default 0 check (
        filled_quantity >= 0 and filled_quantity <= quantity
    ),
    average_fill_price numeric(38, 18),
    leverage integer not null check (leverage between 1 and 125),
    reserved_margin numeric(38, 18) not null default 0 check (reserved_margin >= 0),
    reserved_fee numeric(38, 18) not null default 0 check (reserved_fee >= 0),
    source text not null default 'USER' check (source in ('USER', 'LIQUIDATION')),
    status text not null check (status in ('OPEN', 'FILLED', 'CANCELED', 'REJECTED')),
    reject_reason text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    filled_at timestamptz,
    canceled_at timestamptz,
    unique (user_id, client_order_id),
    check (
        (order_type = 'MARKET' and price is null)
        or (order_type = 'LIMIT' and price is not null and price > 0)
    )
);

create index if not exists idx_perpetual_orders_user_status
    on public.perpetual_orders(user_id, status, created_at desc);
create index if not exists idx_perpetual_orders_symbol_open
    on public.perpetual_orders(symbol, created_at)
    where status = 'OPEN';

create table if not exists public.perpetual_fills (
    fill_id bigserial primary key,
    order_id bigint not null references public.perpetual_orders(order_id),
    user_id bigint not null references public.users(user_id),
    symbol text not null references public.perpetual_contracts(symbol),
    position_side text not null check (position_side in ('LONG', 'SHORT')),
    execution_price numeric(38, 18) not null check (execution_price > 0),
    quantity numeric(38, 18) not null check (quantity > 0),
    fee numeric(38, 18) not null check (fee >= 0),
    realized_pnl numeric(38, 18) not null default 0,
    liquidity_role text not null default 'TAKER' check (liquidity_role in ('MAKER', 'TAKER')),
    created_at timestamptz not null default now(),
    unique (order_id)
);

create index if not exists idx_perpetual_fills_user_created
    on public.perpetual_fills(user_id, created_at desc);

create table if not exists public.perpetual_ledger_entries (
    entry_id bigserial primary key,
    user_id bigint not null references public.users(user_id),
    asset text not null default 'USDT' check (asset = 'USDT'),
    entry_type text not null check (entry_type in (
        'DEMO_CREDIT', 'TRADING_FEE', 'TRADE_SETTLEMENT', 'FUNDING_FEE', 'LIQUIDATION'
    )),
    amount numeric(38, 18) not null check (amount <> 0),
    wallet_balance_after numeric(38, 18) not null check (wallet_balance_after >= 0),
    reference_type text not null,
    reference_id text not null,
    created_at timestamptz not null default now()
);

create index if not exists idx_perpetual_ledger_user_created
    on public.perpetual_ledger_entries(user_id, created_at desc);

insert into public.perpetual_contracts(
    symbol, underlying_asset, okx_instrument_id, price_scale, quantity_scale,
    max_leverage, maintenance_margin_rate, taker_fee_rate, funding_rate
)
values
    ('BTC-USDT-SWAP', 'BTC', 'BTC-USDT-SWAP', 1, 4, 100, 0.005, 0.0005, 0.0001),
    ('ETH-USDT-SWAP', 'ETH', 'ETH-USDT-SWAP', 2, 3, 100, 0.005, 0.0005, 0.0001),
    ('SOL-USDT-SWAP', 'SOL', 'SOL-USDT-SWAP', 3, 2, 50, 0.01, 0.0005, 0.0001),
    ('TRX-USDT-SWAP', 'TRX', 'TRX-USDT-SWAP', 5, 0, 25, 0.02, 0.0005, 0.0001),
    ('LINK-USDT-SWAP', 'LINK', 'LINK-USDT-SWAP', 3, 1, 50, 0.01, 0.0005, 0.0001)
on conflict(symbol) do update set
    underlying_asset = excluded.underlying_asset,
    okx_instrument_id = excluded.okx_instrument_id,
    price_scale = excluded.price_scale,
    quantity_scale = excluded.quantity_scale,
    max_leverage = excluded.max_leverage,
    maintenance_margin_rate = excluded.maintenance_margin_rate,
    taker_fee_rate = excluded.taker_fee_rate,
    funding_rate = excluded.funding_rate,
    updated_at = now();

alter table public.perpetual_contracts enable row level security;
alter table public.perpetual_accounts enable row level security;
alter table public.perpetual_positions enable row level security;
alter table public.perpetual_orders enable row level security;
alter table public.perpetual_fills enable row level security;
alter table public.perpetual_ledger_entries enable row level security;

revoke all on table public.perpetual_contracts from anon, authenticated;
revoke all on table public.perpetual_accounts from anon, authenticated;
revoke all on table public.perpetual_positions from anon, authenticated;
revoke all on table public.perpetual_orders from anon, authenticated;
revoke all on table public.perpetual_fills from anon, authenticated;
revoke all on table public.perpetual_ledger_entries from anon, authenticated;
revoke all on sequence public.perpetual_positions_position_id_seq from anon, authenticated;
revoke all on sequence public.perpetual_orders_order_id_seq from anon, authenticated;
revoke all on sequence public.perpetual_fills_fill_id_seq from anon, authenticated;
revoke all on sequence public.perpetual_ledger_entries_entry_id_seq from anon, authenticated;
