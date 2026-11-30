alter table public.hot_wallet_addresses
    add column if not exists encrypted_private_key text,
    add column if not exists encryption_iv text,
    add column if not exists encryption_key_version text,
    add column if not exists wallet_scheme text not null default 'LEGACY_POOL';

comment on column public.hot_wallet_addresses.encrypted_private_key is
    'AES-256-GCM encrypted private key for the custodial deposit address. Never return this column to the browser.';
comment on column public.hot_wallet_addresses.encryption_iv is
    'Base64 encoded AES-GCM nonce used to encrypt encrypted_private_key.';
comment on column public.hot_wallet_addresses.encryption_key_version is
    'Logical key id so a production system can rotate WALLET_AES_KEY_BASE64 without losing old wallets.';
comment on column public.hot_wallet_addresses.wallet_scheme is
    'LEGACY_POOL for seeded/demo addresses, GENERATED_CUSTODIAL for backend-generated managed wallets.';

create index if not exists idx_hot_wallet_addresses_user_asset_network
    on public.hot_wallet_addresses(assigned_user_id, asset, chain, network);

create table if not exists public.chain_scan_cursors (
    chain text not null,
    network text not null,
    last_scanned_block numeric(78, 0) not null default 0,
    updated_at timestamptz not null default now(),
    primary key(chain, network)
);

comment on table public.chain_scan_cursors is
    'Scanner progress per chain/network. The scanner advances this only after a block range has been processed.';
comment on column public.chain_scan_cursors.last_scanned_block is
    'Last fully scanned block height. Stored as numeric so large EVM block numbers are safe.';

alter table public.chain_scan_cursors enable row level security;
revoke all on table public.chain_scan_cursors from anon, authenticated;
