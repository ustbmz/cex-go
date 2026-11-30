create table if not exists public.cross_chain_bridge_routes (
    route_id bigserial primary key,
    asset text not null check (asset = 'USDT'),
    source_chain text not null,
    source_network text not null,
    destination_chain text not null,
    destination_network text not null,
    minimum_amount numeric(38, 18) not null check (minimum_amount > 0),
    maximum_amount numeric(38, 18) not null check (maximum_amount >= minimum_amount),
    fixed_fee numeric(38, 18) not null check (fixed_fee >= 0),
    fee_rate numeric(18, 8) not null check (fee_rate >= 0 and fee_rate < 1),
    estimated_seconds integer not null check (estimated_seconds > 0),
    status text not null default 'ACTIVE' check (status in ('ACTIVE', 'SUSPENDED')),
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    unique (
        asset,
        source_chain,
        source_network,
        destination_chain,
        destination_network
    ),
    check (
        source_chain <> destination_chain
        or source_network <> destination_network
    )
);

create table if not exists public.cross_chain_bridge_transfers (
    transfer_id text primary key,
    client_transfer_id text not null,
    user_id bigint not null references public.users(user_id),
    route_id bigint not null references public.cross_chain_bridge_routes(route_id),
    asset text not null check (asset = 'USDT'),
    source_chain text not null,
    source_network text not null,
    destination_chain text not null,
    destination_network text not null,
    amount numeric(38, 18) not null check (amount > 0),
    fee_amount numeric(38, 18) not null check (fee_amount >= 0 and fee_amount < amount),
    receive_amount numeric(38, 18) not null check (receive_amount > 0),
    source_balance_after numeric(38, 18),
    destination_balance_after numeric(38, 18),
    status text not null default 'PROCESSING' check (status in ('PROCESSING', 'COMPLETED', 'FAILED')),
    failure_reason text,
    created_at timestamptz not null default now(),
    completed_at timestamptz,
    unique(user_id, client_transfer_id)
);

create index if not exists idx_bridge_transfers_user_created
    on public.cross_chain_bridge_transfers(user_id, created_at desc);

create index if not exists idx_bridge_transfers_status_created
    on public.cross_chain_bridge_transfers(status, created_at);

comment on table public.cross_chain_bridge_routes is
    'Enabled routes for the custodial teaching bridge across supported test networks.';
comment on table public.cross_chain_bridge_transfers is
    'Atomic custodial ledger transfers. No decentralized bridge or production chain finality is implied.';

alter table public.cross_chain_bridge_routes enable row level security;
alter table public.cross_chain_bridge_transfers enable row level security;

revoke all on table public.cross_chain_bridge_routes from anon, authenticated;
revoke all on table public.cross_chain_bridge_transfers from anon, authenticated;
revoke all on sequence public.cross_chain_bridge_routes_route_id_seq from anon, authenticated;

with supported_networks(chain, network, estimated_seconds) as (
    values
        ('EVM', 'SEPOLIA', 45),
        ('EVM', 'BASE_SEPOLIA', 20),
        ('SOLANA', 'DEVNET', 15),
        ('TRON', 'NILE', 60)
)
insert into public.cross_chain_bridge_routes(
    asset,
    source_chain,
    source_network,
    destination_chain,
    destination_network,
    minimum_amount,
    maximum_amount,
    fixed_fee,
    fee_rate,
    estimated_seconds,
    status
)
select
    'USDT',
    source.chain,
    source.network,
    destination.chain,
    destination.network,
    1,
    10000,
    0.1,
    0.001,
    greatest(source.estimated_seconds, destination.estimated_seconds),
    'ACTIVE'
from supported_networks source
cross join supported_networks destination
where source.chain <> destination.chain
   or source.network <> destination.network
on conflict (
    asset,
    source_chain,
    source_network,
    destination_chain,
    destination_network
)
do update set
    minimum_amount = excluded.minimum_amount,
    maximum_amount = excluded.maximum_amount,
    fixed_fee = excluded.fixed_fee,
    fee_rate = excluded.fee_rate,
    estimated_seconds = excluded.estimated_seconds,
    status = excluded.status,
    updated_at = now();

insert into public.chain_tokens(asset, chain, network, contract_address, decimals, enabled)
values
    ('USDT', 'SOLANA', 'DEVNET', null, 6, false),
    ('USDT', 'TRON', 'NILE', null, 6, false)
on conflict(asset, chain, network)
do update set
    decimals = excluded.decimals,
    enabled = excluded.enabled,
    updated_at = now();
