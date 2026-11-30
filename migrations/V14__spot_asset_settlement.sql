create table if not exists public.spot_order_reservations (
    id bigserial primary key,
    user_id bigint not null references public.users(user_id),
    client_order_id text not null,
    symbol text not null,
    side text not null check (side in ('BUY', 'SELL')),
    base_asset text not null,
    quote_asset text not null,
    locked_asset text not null,
    locked_chain text not null,
    locked_network text not null,
    reserved_amount numeric(38, 18) not null check (reserved_amount > 0),
    remaining_amount numeric(38, 18) not null check (
        remaining_amount >= 0 and remaining_amount <= reserved_amount
    ),
    status text not null default 'OPEN' check (status in ('OPEN', 'RELEASED')),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    released_at timestamptz,
    unique (user_id, client_order_id)
);

create index if not exists idx_spot_order_reservations_user_status
    on public.spot_order_reservations(user_id, status, created_at desc);

create table if not exists public.spot_asset_settlements (
    settlement_key text primary key,
    reservation_id bigint references public.spot_order_reservations(id),
    user_id bigint not null references public.users(user_id),
    client_order_id text not null,
    symbol text not null,
    side text not null check (side in ('BUY', 'SELL')),
    liquidity_role text not null check (liquidity_role in ('MAKER', 'TAKER')),
    trade_price numeric(38, 18) not null check (trade_price > 0),
    trade_quantity numeric(38, 18) not null check (trade_quantity > 0),
    base_delta numeric(38, 18) not null check (base_delta <> 0),
    quote_delta numeric(38, 18) not null check (quote_delta <> 0),
    created_at timestamptz not null default now()
);

create index if not exists idx_spot_asset_settlements_user_created
    on public.spot_asset_settlements(user_id, created_at desc);

alter table public.spot_order_reservations enable row level security;
alter table public.spot_asset_settlements enable row level security;

revoke all on table public.spot_order_reservations from anon, authenticated;
revoke all on table public.spot_asset_settlements from anon, authenticated;
revoke all on sequence public.spot_order_reservations_id_seq from anon, authenticated;
