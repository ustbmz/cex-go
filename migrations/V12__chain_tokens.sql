create table if not exists public.chain_tokens (
    asset text not null,
    chain text not null,
    network text not null,
    contract_address text,
    decimals integer not null,
    enabled boolean not null default true,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key(asset, chain, network),
    check (decimals >= 0 and decimals <= 38)
);

comment on table public.chain_tokens is
    'Token scanner configuration shared by EVM ERC20, Solana SPL and Tron TRC20 scanners. Native assets such as ETH/SOL/TRX do not need rows here.';
comment on column public.chain_tokens.contract_address is
    'Token contract or mint address. EVM and Tron use contract addresses; Solana uses SPL mint addresses.';
comment on column public.chain_tokens.decimals is
    'Smallest-unit decimal precision used when converting raw on-chain amount to business balance.';

alter table public.chain_tokens enable row level security;
revoke all on table public.chain_tokens from anon, authenticated;

insert into public.chain_tokens(asset, chain, network, contract_address, decimals, enabled)
values
    ('USDT', 'EVM', 'BASE_SEPOLIA', '0x62A4b0e3a48fD7Bb901705F39CB2eF89c3C26fC6', 6, true),
    ('USDT', 'EVM', 'SEPOLIA', null, 6, false)
on conflict(asset, chain, network) do nothing;
