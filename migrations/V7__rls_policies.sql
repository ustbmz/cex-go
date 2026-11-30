alter table public.schema_migrations enable row level security;
alter table public.matching_order_events enable row level security;
alter table public.users enable row level security;
alter table public.user_asset_accounts enable row level security;
alter table public.hot_wallet_addresses enable row level security;
alter table public.spot_orders enable row level security;
alter table public.spot_trades enable row level security;
alter table public.spot_order_events enable row level security;
alter table public.outbox_events enable row level security;
alter table public.market_maker_config enable row level security;
alter table public.market_maker_quotes enable row level security;
alter table public.external_orders enable row level security;
alter table public.external_trades enable row level security;
alter table public.market_maker_audit_logs enable row level security;

revoke all on table public.schema_migrations from anon, authenticated;
revoke all on table public.matching_order_events from anon, authenticated;
revoke all on table public.users from anon, authenticated;
revoke all on table public.user_asset_accounts from anon, authenticated;
revoke all on table public.hot_wallet_addresses from anon, authenticated;
revoke all on table public.spot_orders from anon, authenticated;
revoke all on table public.spot_trades from anon, authenticated;
revoke all on table public.spot_order_events from anon, authenticated;
revoke all on table public.outbox_events from anon, authenticated;
revoke all on table public.market_maker_config from anon, authenticated;
revoke all on table public.market_maker_quotes from anon, authenticated;
revoke all on table public.external_orders from anon, authenticated;
revoke all on table public.external_trades from anon, authenticated;
revoke all on table public.market_maker_audit_logs from anon, authenticated;

grant select on table public.users to authenticated;
grant select on table public.user_asset_accounts to authenticated;
grant select on table public.hot_wallet_addresses to authenticated;
grant select on table public.spot_orders to authenticated;
grant select on table public.spot_trades to authenticated;
grant select on table public.spot_order_events to authenticated;
grant select on table public.external_orders to authenticated;
grant select on table public.external_trades to authenticated;
grant select on table public.market_maker_config to anon, authenticated;
grant select on table public.market_maker_quotes to anon, authenticated;

drop policy if exists users_select_own on public.users;
create policy users_select_own
on public.users
for select
to authenticated
using (
    provider = 'supabase'
    and provider_user_id = (select auth.uid())::text
);

drop policy if exists user_asset_accounts_select_own on public.user_asset_accounts;
create policy user_asset_accounts_select_own
on public.user_asset_accounts
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.user_id = user_asset_accounts.user_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);

drop policy if exists hot_wallet_addresses_select_own on public.hot_wallet_addresses;
create policy hot_wallet_addresses_select_own
on public.hot_wallet_addresses
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.user_id = hot_wallet_addresses.assigned_user_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);

drop policy if exists spot_orders_select_own on public.spot_orders;
create policy spot_orders_select_own
on public.spot_orders
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.user_id = spot_orders.user_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);

drop policy if exists spot_trades_select_own on public.spot_trades;
create policy spot_trades_select_own
on public.spot_trades
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
          and owner.user_id in (spot_trades.taker_user_id, spot_trades.maker_user_id)
    )
);

drop policy if exists spot_order_events_select_own on public.spot_order_events;
create policy spot_order_events_select_own
on public.spot_order_events
for select
to authenticated
using (
    exists (
        select 1
        from public.users owner
        where owner.user_id = spot_order_events.user_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);

drop policy if exists external_orders_select_own on public.external_orders;
create policy external_orders_select_own
on public.external_orders
for select
to authenticated
using (
    user_id = (select auth.uid())::text
);

drop policy if exists external_trades_select_own on public.external_trades;
create policy external_trades_select_own
on public.external_trades
for select
to authenticated
using (
    exists (
        select 1
        from public.spot_orders own_order
        join public.users owner on owner.user_id = own_order.user_id
        where own_order.order_id = external_trades.order_id
          and owner.provider = 'supabase'
          and owner.provider_user_id = (select auth.uid())::text
    )
);

drop policy if exists market_maker_config_select_public on public.market_maker_config;
create policy market_maker_config_select_public
on public.market_maker_config
for select
to anon, authenticated
using (true);

drop policy if exists market_maker_quotes_select_public on public.market_maker_quotes;
create policy market_maker_quotes_select_public
on public.market_maker_quotes
for select
to anon, authenticated
using (true);
