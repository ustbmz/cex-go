comment on column public.hot_wallet_addresses.wallet_scheme is
    'Wallet implementation marker. EVM_SECP256K1_CUSTODIAL stores Ethereum-compatible secp256k1 keys, SOLANA_ED25519_CUSTODIAL stores Solana Ed25519 PKCS#8 keys, TRON_SECP256K1_CUSTODIAL stores Tron secp256k1 keys, LEGACY_POOL / GENERATED_CUSTODIAL are historical demo schemes.';
