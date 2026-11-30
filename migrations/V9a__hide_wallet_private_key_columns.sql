revoke select on table public.hot_wallet_addresses from authenticated;

grant select (
    asset,
    chain,
    network,
    address,
    assigned_user_id,
    assigned_at,
    created_at,
    wallet_scheme
) on table public.hot_wallet_addresses to authenticated;

comment on table public.hot_wallet_addresses is
    'Deposit address assignments. Browser-facing roles can select only public address metadata; encrypted private key columns are backend-only.';
