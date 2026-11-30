create table if not exists spot_order_events (
    id bigserial primary key,
    event_id text not null unique,
    order_id bigint not null,
    user_id bigint,
    symbol text not null,
    event_type text not null,
    sequence bigint,
    payload jsonb not null,
    created_at timestamptz not null default now()
);

comment on table spot_order_events is
    'Append-only order event audit table. It is optimized for user order timeline, reconciliation, and teaching event sourcing concepts.';
comment on column spot_order_events.event_id is
    'Global idempotency key for this event. Consumers and retries should use it to avoid duplicate processing.';
comment on column spot_order_events.sequence is
    'Matching-engine command or event sequence when available. It helps verify replay order.';
comment on column spot_order_events.payload is
    'Original event JSON, kept for audit and for rebuilding downstream read models in class demos.';

create index if not exists idx_spot_order_events_order_id
    on spot_order_events(order_id, created_at);

create index if not exists idx_spot_order_events_user_id
    on spot_order_events(user_id, created_at desc);

create index if not exists idx_spot_order_events_sequence
    on spot_order_events(sequence)
    where sequence is not null;

create table if not exists outbox_events (
    id bigserial primary key,
    event_id text not null unique,
    event_type text not null,
    exchange_name text not null,
    routing_key text not null,
    payload jsonb not null,
    status text not null default 'PENDING',
    retry_count integer not null default 0,
    next_retry_at timestamptz,
    last_error text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    check (status in ('PENDING', 'SENT', 'FAILED')),
    check (retry_count >= 0)
);

comment on table outbox_events is
    'Transactional outbox table. Database persistence writes here first; a worker later publishes to RabbitMQ and marks SENT.';
comment on column outbox_events.exchange_name is
    'RabbitMQ topic exchange, e.g. youtiao.cex.matching.';
comment on column outbox_events.routing_key is
    'Business route such as order.filled.BTC-USDT or trade.created.ETH-USDT.';
comment on column outbox_events.status is
    'PENDING waits for delivery, SENT means RabbitMQ confirm succeeded, FAILED means retries are exhausted or manual handling is needed.';
comment on column outbox_events.next_retry_at is
    'Backoff timestamp used by the outbox worker after a temporary RabbitMQ failure.';

create index if not exists idx_outbox_events_dispatch
    on outbox_events(status, next_retry_at, created_at);

create index if not exists idx_outbox_events_type_created
    on outbox_events(event_type, created_at desc);
