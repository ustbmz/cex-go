insert into public.bridge_protocol_deployments(
    protocol,
    asset,
    chain,
    network,
    endpoint_id,
    contract_address,
    program_id,
    token_mint,
    oft_store,
    explorer_base_url,
    status,
    deployed_tx_hash
)
values
    (
        'LAYERZERO_V2_OFT',
        'YTUSDT',
        'EVM',
        'SEPOLIA',
        40161,
        '0xb728330d3ca9d7e9B230913455562e7f6f2C1d70',
        null,
        null,
        null,
        'https://sepolia.etherscan.io',
        'ACTIVE',
        '0x2c640bda477e5a3afa026bb7feb9086eee70137f4075541187b418a1c8a60bdb'
    ),
    (
        'LAYERZERO_V2_OFT',
        'YTUSDT',
        'EVM',
        'BASE_SEPOLIA',
        40245,
        '0x82c54449D7DD345EA331E76436Bb5BD6C3Cf7b93',
        null,
        null,
        null,
        'https://sepolia.basescan.org',
        'ACTIVE',
        '0x0f0b2025d0aebe9ff16cf255d023f5bf739812ca7fc5d815d3f2c48e5cf626f3'
    ),
    (
        'LAYERZERO_V2_OFT',
        'YTUSDT',
        'SOLANA',
        'DEVNET',
        40168,
        null,
        'QUWjkncLAzLsgxuTNuC2Z41tqZwGsnEkd3BUUfbhaq3',
        'Gob6WQejvTHg59wEwCxzWQQZZw5Lt2cQdcotsBuZuQD8',
        '8M5B1Zt1o2KoPiXd9c6TMYCk1DXywhKsq2ZUzH1ThEzf',
        'https://solscan.io',
        'ACTIVE',
        null
    ),
    (
        'LAYERZERO_V2_OFT',
        'YTUSDT',
        'TRON',
        'SHASTA',
        40420,
        '0x7dd6600cEB0bd3F6a57885c575bBf74E9d2BaBee',
        null,
        null,
        null,
        'https://shasta.tronscan.org',
        'ACTIVE',
        '32ace806f605cf07eca1510cd5299eacd7f03b073d4c8a0d4e277a3861286e25'
    )
on conflict(protocol, asset, chain, network)
do update set
    endpoint_id = excluded.endpoint_id,
    contract_address = excluded.contract_address,
    program_id = excluded.program_id,
    token_mint = excluded.token_mint,
    oft_store = excluded.oft_store,
    explorer_base_url = excluded.explorer_base_url,
    status = excluded.status,
    deployed_tx_hash = excluded.deployed_tx_hash,
    updated_at = now();

update public.cross_chain_bridge_routes route
set status = 'ACTIVE',
    updated_at = now()
where route.protocol = 'LAYERZERO_V2_OFT'
  and route.asset = 'YTUSDT'
  and exists (
      select 1
      from public.bridge_protocol_deployments source_deployment
      where source_deployment.protocol = route.protocol
        and source_deployment.asset = route.asset
        and source_deployment.endpoint_id = route.source_endpoint_id
        and source_deployment.status = 'ACTIVE'
  )
  and exists (
      select 1
      from public.bridge_protocol_deployments destination_deployment
      where destination_deployment.protocol = route.protocol
        and destination_deployment.asset = route.asset
        and destination_deployment.endpoint_id = route.destination_endpoint_id
        and destination_deployment.status = 'ACTIVE'
  );
