create table if not exists chain_deposits (
    id bigserial primary key,
    tx_hash text not null unique,
    user_id bigint not null references users(user_id),
    asset text not null,
    chain text not null,
    network text not null,
    deposit_address text not null references hot_wallet_addresses(address),
    amount numeric(38, 18) not null,
    confirmations integer not null default 0,
    required_confirmations integer not null default 3,
    status text not null default 'PENDING',
    detected_at timestamptz not null default now(),
    confirmed_at timestamptz,
    credited_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    check (amount > 0),
    check (confirmations >= 0),
    check (required_confirmations > 0),
    check (status in ('PENDING', 'CONFIRMING', 'CONFIRMED', 'CREDITED', 'IGNORED'))
);

comment on table chain_deposits is
    'Detected on-chain deposit records. In the teaching project these can be simulated from the UI; a real chain listener can write the same table later.';
comment on column chain_deposits.tx_hash is
    'Unique chain transaction hash. Used as the idempotency key so retries never credit the same deposit twice.';
comment on column chain_deposits.deposit_address is
    'Hot wallet deposit address assigned to the user for this asset and testnet.';
comment on column chain_deposits.confirmations is
    'Observed chain confirmations. The record is credited only after reaching required_confirmations.';
comment on column chain_deposits.credited_at is
    'Set exactly once when the deposit amount has been added to user_asset_accounts.available.';

create index if not exists idx_chain_deposits_user_created
    on chain_deposits(user_id, created_at desc);

create index if not exists idx_chain_deposits_address
    on chain_deposits(deposit_address, created_at desc);

create index if not exists idx_chain_deposits_status
    on chain_deposits(status, updated_at);

alter table public.chain_deposits enable row level security;
revoke all on table public.chain_deposits from anon, authenticated;
grant select on table public.chain_deposits to authenticated;

drop policy if exists chain_deposits_select_own on public.chain_deposits;
create policy chain_deposits_select_own
on public.chain_deposits
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.user_id = chain_deposits.user_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);
