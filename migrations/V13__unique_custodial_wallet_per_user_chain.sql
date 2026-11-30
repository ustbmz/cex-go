create unique index if not exists uq_hot_wallet_addresses_user_chain_custodial
    on public.hot_wallet_addresses(assigned_user_id, chain)
    where assigned_user_id is not null
      and encrypted_private_key is not null;

comment on index public.uq_hot_wallet_addresses_user_chain_custodial is
    'A Supabase user receives one encrypted custodial wallet per supported chain. EVM networks and tokens reuse the same EVM key/address.';
