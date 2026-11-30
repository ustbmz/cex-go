insert into users(provider, provider_user_id, email, display_name, status)
values
    ('demo', 'maker-001', 'maker@youtiao.test', '教学做市账户', 'ACTIVE'),
    ('demo', 'trader-001', 'trader@youtiao.test', '教学交易账户', 'ACTIVE')
on conflict(provider, provider_user_id)
do update set
    email = excluded.email,
    display_name = excluded.display_name,
    status = excluded.status;

insert into user_asset_accounts(user_id, asset, chain, network, available, frozen)
select user_id, 'ETH', 'EVM', 'SEPOLIA', 12.500000000000000000, 1.000000000000000000
from users
where provider = 'demo' and provider_user_id = 'trader-001'
on conflict(user_id, asset, chain, network)
do update set available = excluded.available, frozen = excluded.frozen, updated_at = now();

insert into user_asset_accounts(user_id, asset, chain, network, available, frozen)
select user_id, 'USDT', 'EVM', 'SEPOLIA', 68000.000000000000000000, 2500.000000000000000000
from users
where provider = 'demo' and provider_user_id = 'trader-001'
on conflict(user_id, asset, chain, network)
do update set available = excluded.available, frozen = excluded.frozen, updated_at = now();

insert into user_asset_accounts(user_id, asset, chain, network, available, frozen)
select user_id, asset, 'EVM', 'SEPOLIA', available, frozen
from users
cross join (
    values
        ('ETH', 500.000000000000000000::numeric, 6.250000000000000000::numeric),
        ('USDT', 1800000.000000000000000000::numeric, 42875.000000000000000000::numeric)
) as seed(asset, available, frozen)
where provider = 'demo' and provider_user_id = 'maker-001'
on conflict(user_id, asset, chain, network)
do update set available = excluded.available, frozen = excluded.frozen, updated_at = now();

insert into hot_wallet_addresses(asset, chain, network, address, assigned_user_id, assigned_at)
select 'ETH', 'EVM', 'SEPOLIA', '0xDemoTraderSepoliaEth00000000000000000001', user_id, now()
from users
where provider = 'demo' and provider_user_id = 'trader-001'
on conflict(address)
do update set assigned_user_id = excluded.assigned_user_id, assigned_at = excluded.assigned_at;

insert into hot_wallet_addresses(asset, chain, network, address, assigned_user_id, assigned_at)
select 'USDT', 'EVM', 'SEPOLIA', '0xDemoTraderSepoliaUsdt0000000000000000001', user_id, now()
from users
where provider = 'demo' and provider_user_id = 'trader-001'
on conflict(address)
do update set assigned_user_id = excluded.assigned_user_id, assigned_at = excluded.assigned_at;

insert into market_maker_config(
    market_maker_id,
    name,
    status,
    api_type,
    weight,
    max_order_quantity,
    max_daily_notional,
    timeout_ms
)
values (
    'mock-mm',
    '教学 Mock 做市商',
    'ACTIVE',
    'MOCK',
    100,
    50.000000000000000000,
    5000000.000000000000000000,
    500
)
on conflict(market_maker_id)
do update set
    name = excluded.name,
    status = excluded.status,
    api_type = excluded.api_type,
    weight = excluded.weight,
    max_order_quantity = excluded.max_order_quantity,
    max_daily_notional = excluded.max_daily_notional,
    timeout_ms = excluded.timeout_ms,
    updated_at = now();

insert into market_maker_quotes(market_maker_id, symbol, side, price, quantity, quote_seq, quote_time, expire_at)
values
    ('mock-mm', 'ETH-USDT', 'BUY', 3418.420000000000000000, 12.500000000000000000, 10001, now(), now() + interval '5 minutes'),
    ('mock-mm', 'ETH-USDT', 'SELL', 3419.100000000000000000, 10.750000000000000000, 10002, now(), now() + interval '5 minutes'),
    ('mock-mm', 'ETH-USDT', 'BUY', 3417.900000000000000000, 25.000000000000000000, 10003, now(), now() + interval '5 minutes'),
    ('mock-mm', 'ETH-USDT', 'SELL', 3420.100000000000000000, 18.000000000000000000, 10004, now(), now() + interval '5 minutes')
on conflict(market_maker_id, symbol, side, quote_seq)
do update set
    price = excluded.price,
    quantity = excluded.quantity,
    quote_time = excluded.quote_time,
    expire_at = excluded.expire_at;

insert into spot_orders(
    client_order_id,
    user_id,
    symbol,
    base_asset,
    quote_asset,
    side,
    order_type,
    time_in_force,
    status,
    sequence,
    price,
    original_quantity,
    filled_quantity,
    remaining_quantity,
    locked_asset,
    locked_amount
)
select *
from (
    select
        'demo-maker-sell-3419' as client_order_id,
        user_id,
        'ETH-USDT' as symbol,
        'ETH' as base_asset,
        'USDT' as quote_asset,
        'SELL' as side,
        'LIMIT' as order_type,
        'GTC' as time_in_force,
        'NEW' as status,
        900001::bigint as sequence,
        3419.100000000000000000::numeric as price,
        0.489300000000000000::numeric as original_quantity,
        0.000000000000000000::numeric as filled_quantity,
        0.489300000000000000::numeric as remaining_quantity,
        'ETH' as locked_asset,
        0.489300000000000000::numeric as locked_amount
    from users
    where provider = 'demo' and provider_user_id = 'maker-001'
    union all
    select
        'demo-maker-sell-3420',
        user_id,
        'ETH-USDT',
        'ETH',
        'USDT',
        'SELL',
        'LIMIT',
        'GTC',
        'NEW',
        900002::bigint,
        3420.100000000000000000::numeric,
        0.843100000000000000::numeric,
        0.000000000000000000::numeric,
        0.843100000000000000::numeric,
        'ETH',
        0.843100000000000000::numeric
    from users
    where provider = 'demo' and provider_user_id = 'maker-001'
    union all
    select
        'demo-maker-buy-3418',
        user_id,
        'ETH-USDT',
        'ETH',
        'USDT',
        'BUY',
        'LIMIT',
        'GTC',
        'NEW',
        900003::bigint,
        3418.420000000000000000::numeric,
        1.164500000000000000::numeric,
        0.000000000000000000::numeric,
        1.164500000000000000::numeric,
        'USDT',
        3980.750090000000000000::numeric
    from users
    where provider = 'demo' and provider_user_id = 'maker-001'
    union all
    select
        'demo-maker-buy-3417',
        user_id,
        'ETH-USDT',
        'ETH',
        'USDT',
        'BUY',
        'LIMIT',
        'GTC',
        'NEW',
        900004::bigint,
        3417.900000000000000000::numeric,
        2.087100000000000000::numeric,
        0.000000000000000000::numeric,
        2.087100000000000000::numeric,
        'USDT',
        7133.475090000000000000::numeric
    from users
    where provider = 'demo' and provider_user_id = 'maker-001'
) as seed_orders
on conflict(user_id, client_order_id)
do update set
    status = excluded.status,
    sequence = excluded.sequence,
    price = excluded.price,
    original_quantity = excluded.original_quantity,
    filled_quantity = excluded.filled_quantity,
    remaining_quantity = excluded.remaining_quantity,
    locked_asset = excluded.locked_asset,
    locked_amount = excluded.locked_amount,
    updated_at = now();
