alter table public.cross_chain_bridge_routes
    drop constraint if exists cross_chain_bridge_routes_asset_check;
alter table public.cross_chain_bridge_routes
    add constraint cross_chain_bridge_routes_asset_check
    check (asset in ('USDT', 'YTUSDT'));

alter table public.cross_chain_bridge_routes
    drop constraint if exists cross_chain_bridge_routes_status_check;
alter table public.cross_chain_bridge_routes
    add constraint cross_chain_bridge_routes_status_check
    check (status in ('PENDING', 'ACTIVE', 'SUSPENDED'));

alter table public.cross_chain_bridge_routes
    add column if not exists protocol text not null default 'LEGACY_CUSTODIAL',
    add column if not exists source_endpoint_id integer,
    add column if not exists destination_endpoint_id integer;

alter table public.cross_chain_bridge_routes
    drop constraint if exists cross_chain_bridge_routes_protocol_check;
alter table public.cross_chain_bridge_routes
    add constraint cross_chain_bridge_routes_protocol_check
    check (protocol in ('LEGACY_CUSTODIAL', 'LAYERZERO_V2_OFT'));

create table if not exists public.bridge_protocol_deployments (
    deployment_id bigserial primary key,
    protocol text not null check (protocol = 'LAYERZERO_V2_OFT'),
    asset text not null check (asset = 'YTUSDT'),
    chain text not null,
    network text not null,
    endpoint_id integer not null,
    contract_address text,
    program_id text,
    token_mint text,
    oft_store text,
    explorer_base_url text not null,
    status text not null default 'PENDING'
        check (status in ('PENDING', 'DEPLOYED', 'WIRED', 'ACTIVE', 'SUSPENDED')),
    deployed_tx_hash text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    unique(protocol, asset, chain, network),
    unique(protocol, endpoint_id)
);

alter table public.bridge_protocol_deployments enable row level security;
revoke all on table public.bridge_protocol_deployments from anon, authenticated;
revoke all on sequence public.bridge_protocol_deployments_deployment_id_seq from anon, authenticated;

comment on table public.bridge_protocol_deployments is
    'Authoritative LayerZero V2 OFT deployment registry. ACTIVE means bytecode/program, peer wiring, and route probes were verified.';

insert into public.bridge_protocol_deployments(
    protocol,
    asset,
    chain,
    network,
    endpoint_id,
    explorer_base_url,
    status
)
values
    ('LAYERZERO_V2_OFT', 'YTUSDT', 'EVM', 'SEPOLIA', 40161, 'https://sepolia.etherscan.io', 'PENDING'),
    ('LAYERZERO_V2_OFT', 'YTUSDT', 'EVM', 'BASE_SEPOLIA', 40245, 'https://sepolia.basescan.org', 'PENDING'),
    ('LAYERZERO_V2_OFT', 'YTUSDT', 'SOLANA', 'DEVNET', 40168, 'https://solscan.io', 'PENDING'),
    ('LAYERZERO_V2_OFT', 'YTUSDT', 'TRON', 'SHASTA', 40420, 'https://shasta.tronscan.org', 'PENDING')
on conflict(protocol, asset, chain, network) do update set
    endpoint_id = excluded.endpoint_id,
    explorer_base_url = excluded.explorer_base_url,
    updated_at = now();

update public.cross_chain_bridge_routes
set status = 'SUSPENDED',
    updated_at = now()
where protocol = 'LEGACY_CUSTODIAL'
   or asset = 'USDT';

with supported_networks(chain, network, endpoint_id, estimated_seconds) as (
    values
        ('EVM', 'SEPOLIA', 40161, 180),
        ('EVM', 'BASE_SEPOLIA', 40245, 120),
        ('SOLANA', 'DEVNET', 40168, 120),
        ('TRON', 'SHASTA', 40420, 240)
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
    status,
    protocol,
    source_endpoint_id,
    destination_endpoint_id
)
select
    'YTUSDT',
    source.chain,
    source.network,
    destination.chain,
    destination.network,
    0.1,
    1000,
    0,
    0,
    greatest(source.estimated_seconds, destination.estimated_seconds),
    'PENDING',
    'LAYERZERO_V2_OFT',
    source.endpoint_id,
    destination.endpoint_id
from supported_networks source
cross join supported_networks destination
where source.endpoint_id <> destination.endpoint_id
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
    protocol = excluded.protocol,
    source_endpoint_id = excluded.source_endpoint_id,
    destination_endpoint_id = excluded.destination_endpoint_id,
    updated_at = now();

alter table public.cross_chain_bridge_transfers
    drop constraint if exists cross_chain_bridge_transfers_asset_check;
alter table public.cross_chain_bridge_transfers
    add constraint cross_chain_bridge_transfers_asset_check
    check (asset in ('USDT', 'YTUSDT'));

alter table public.cross_chain_bridge_transfers
    drop constraint if exists cross_chain_bridge_transfers_status_check;
alter table public.cross_chain_bridge_transfers
    add constraint cross_chain_bridge_transfers_status_check
    check (
        status in (
            'PROCESSING',
            'COMPLETED',
            'FAILED',
            'CREATED',
            'SOURCE_SUBMITTED',
            'SOURCE_CONFIRMED',
            'DVN_VERIFIED',
            'DELIVERED',
            'BLOCKED'
        )
    );

alter table public.cross_chain_bridge_transfers
    add column if not exists protocol text not null default 'LEGACY_CUSTODIAL',
    add column if not exists source_endpoint_id integer,
    add column if not exists destination_endpoint_id integer,
    add column if not exists source_contract_address text,
    add column if not exists destination_contract_address text,
    add column if not exists source_wallet_address text,
    add column if not exists destination_wallet_address text,
    add column if not exists source_tx_hash text,
    add column if not exists message_guid text,
    add column if not exists destination_tx_hash text,
    add column if not exists protocol_status text,
    add column if not exists protocol_fee_native numeric(78, 0),
    add column if not exists source_confirmed_at timestamptz,
    add column if not exists delivered_at timestamptz,
    add column if not exists last_status_check_at timestamptz;

alter table public.cross_chain_bridge_transfers
    drop constraint if exists cross_chain_bridge_transfers_protocol_check;
alter table public.cross_chain_bridge_transfers
    add constraint cross_chain_bridge_transfers_protocol_check
    check (protocol in ('LEGACY_CUSTODIAL', 'LAYERZERO_V2_OFT'));

create unique index if not exists uq_bridge_transfers_source_tx_hash
    on public.cross_chain_bridge_transfers(source_tx_hash)
    where source_tx_hash is not null;

create unique index if not exists uq_bridge_transfers_message_guid
    on public.cross_chain_bridge_transfers(message_guid)
    where message_guid is not null;

create index if not exists idx_bridge_transfers_onchain_poll
    on public.cross_chain_bridge_transfers(status, last_status_check_at)
    where protocol = 'LAYERZERO_V2_OFT'
      and status in ('SOURCE_SUBMITTED', 'SOURCE_CONFIRMED', 'DVN_VERIFIED');

comment on table public.cross_chain_bridge_transfers is
    'Cross-chain transfer state. LAYERZERO_V2_OFT rows represent source-chain debit, DVN verification, and destination-chain delivery; they must never be completed by an internal balance-only update.';
