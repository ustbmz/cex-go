create table if not exists users (
    user_id bigserial primary key,
    provider text not null,
    provider_user_id text not null,
    email text,
    display_name text,
    status text not null default 'ACTIVE',
    created_at timestamptz not null default now(),
    unique(provider, provider_user_id)
);

create table if not exists user_asset_accounts (
    user_id bigint not null references users(user_id),
    asset text not null,
    chain text not null default 'ETHEREUM',
    network text not null default 'SEPOLIA',
    available numeric(38, 18) not null default 0,
    frozen numeric(38, 18) not null default 0,
    updated_at timestamptz not null default now(),
    primary key(user_id, asset, chain, network),
    check (available >= 0),
    check (frozen >= 0)
);

create table if not exists hot_wallet_addresses (
    asset text not null,
    chain text not null,
    network text not null default 'SEPOLIA',
    address text primary key,
    assigned_user_id bigint references users(user_id),
    assigned_at timestamptz,
    created_at timestamptz not null default now()
);
