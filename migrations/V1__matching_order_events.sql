create table if not exists matching_order_events (
    event_key text primary key,
    payload jsonb not null,
    created_at timestamptz not null default now()
);
