create table if not exists public.chain_scan_address_cursors (
    chain text not null,
    network text not null,
    address text not null,
    last_signature text,
    last_slot numeric(78, 0),
    updated_at timestamptz not null default now(),
    primary key(chain, network,address)
);

comment on table public.chain_scan_address_cursors is
    'Per-address scanner progress for account-based chains such as Solana and Tron. Backend scanners use this table to avoid repeatedly parsing old transactions.';
comment on column public.chain_scan_address_cursors.last_signature is
    'Latest processed transaction signature/hash for this chain address. Solana uses this as the stop cursor for getSignaturesForAddress.';
comment on column public.chain_scan_address_cursors.last_slot is
    'Latest processed slot/block height for teaching visibility and future catch-up strategies.';

alter table public.chain_scan_address_cursors enable row level security;
revoke all on table public.chain_scan_address_cursors from anon, authenticated;
